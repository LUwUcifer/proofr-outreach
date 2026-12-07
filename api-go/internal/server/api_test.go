package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luwucifer/proofr-outreach/api-go/internal/drafter"
	"github.com/luwucifer/proofr-outreach/api-go/internal/validator"
	_ "modernc.org/sqlite"

	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
	"github.com/luwucifer/proofr-outreach/api-go/internal/store"
)

const pid = "0123456789abcdef0123456789abcdef"

// fakeStore embeds the interface so tests override only what they need. Any
// other method call panics on the nil interface, which the recoverer turns
// into a 500, so an unexpected store call fails the test.
type fakeStore struct {
	store.Store
	listStartups  func(store.StartupFilter) ([]models.Startup, string, error)
	createProfile func(models.ProfileFacts) (models.Profile, error)
	getProfile    func(string) (models.Profile, error)
	deleteProfile func(string) error
	listOutreach  func(store.OutreachFilter) ([]store.OutreachItem, string, error)
	updateOut     func(id string, status, notes *string) (store.OutreachDetail, error)
}

func (f fakeStore) ListStartups(_ context.Context, x store.StartupFilter) ([]models.Startup, string, error) {
	return f.listStartups(x)
}
func (f fakeStore) CreateProfile(_ context.Context, x models.ProfileFacts) (models.Profile, error) {
	return f.createProfile(x)
}
func (f fakeStore) GetProfile(_ context.Context, id string) (models.Profile, error) {
	return f.getProfile(id)
}
func (f fakeStore) DeleteProfile(_ context.Context, id string) error { return f.deleteProfile(id) }
func (f fakeStore) ListOutreach(_ context.Context, x store.OutreachFilter) ([]store.OutreachItem, string, error) {
	return f.listOutreach(x)
}
func (f fakeStore) UpdateOutreach(_ context.Context, id string, s, n *string) (store.OutreachDetail, error) {
	return f.updateOut(id, s, n)
}

func api(fs fakeStore) http.Handler { return apiWithML(fs, "http://127.0.0.1:1") }

func apiWithML(fs fakeStore, mlURL string) http.Handler {
	return New(Deps{
		DB: fakePinger{}, Store: fs, MLURL: mlURL, AllowedOrigin: "https://app.example",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func do(h http.Handler, method, path, ct, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func wantCode(t *testing.T, rec *httptest.ResponseRecorder, code int) {
	t.Helper()
	if rec.Code != code {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, code, rec.Body)
	}
}

func TestGeneratedTemplateIsClean(t *testing.T) {
	// The template generator and the validator must stay in sync: any new
	// sentence the generator emits must not trip the validator on ordinary
	// prose. This test builds the actual template from realistic inputs and
	// requires a clean validator report.
	profile := models.ProfileFacts{
		Name: "Aditi Rao", College: "IIT Bombay", City: "Bengaluru",
		Companies: []string{"Stripe"}, Skills: []string{"Go", "Python"},
		Interests: []string{"distributed systems"},
	}
	founder := models.Founder{
		Name: "Rohan Mehta", College: "IIT Bombay", City: "Bengaluru",
		PastCompanies: []string{"Stripe"}, Interests: []string{"Go"},
	}
	startup := models.Startup{Name: "Northlight AI"}
	hooks := []models.Hook{
		{Kind: "college", FounderFact: "IIT Bombay", Label: "Both studied at IIT Bombay"},
		{Kind: "employer", FounderFact: "Stripe", Label: "Both worked at Stripe"},
		{Kind: "skills", FounderFact: "Go, Python", Label: "Both know Go, Python"},
		{Kind: "city", FounderFact: "Bengaluru", Label: "Both based in Bengaluru"},
	}

	d := drafter.Generate(profile, founder, startup, hooks)
	whitelist := buildWhitelist(profile, founder, startup, hooks)
	report := validator.Validate(d.Body, whitelist)
	if !report.OK {
		t.Fatalf("generated template has unverified claims: %+v\n\nbody:\n%s", report.Issues, d.Body)
	}
}

func TestDraftLifecycle(t *testing.T) {
	mlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/draft" {
			http.Error(w, "disabled", http.StatusServiceUnavailable)
			return
		}
		vec := make([]float32, 384)
		vec[0] = 1
		_ = json.NewEncoder(w).Encode(map[string]any{"embedding": vec, "dim": 384, "backend": "fallback"})
	}))
	defer mlSrv.Close()

	ctx := context.Background()
	database, err := db.Open(ctx, db.DriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_ = db.Migrate(ctx, database)
	st := store.NewSQL(database)

	_, _ = database.Exec(`INSERT INTO startups(id, name, domain, one_liner) VALUES (1,'Acme','acme.com','Builds tools')`)
	_, _ = database.Exec(`INSERT INTO founders(id, startup_id, name, college, city, past_companies, interests)
		VALUES (1,1,'Ravi','IIT Bombay','Bengaluru','["Stripe"]','["Go","Python"]')`)

	p, _ := st.CreateProfile(ctx, models.ProfileFacts{
		Name: "Aditi", College: "IIT Bombay", City: "Bengaluru",
		Companies: []string{"Stripe"}, Skills: []string{"Go", "Python"},
	})
	_, _ = st.ConfirmProfile(ctx, p.PublicID)

	api := New(Deps{
		DB: database, Store: st, MLURL: mlSrv.URL,
		AllowedOrigin: "http://localhost:3000",
		SMTPHost:      "127.0.0.1", SMTPPort: "1",
		FromAddress: "demo@proofr.local", TestRecipient: "you@example.com",
		MailpitUIURL: "http://localhost:8025",
		EnableOllama: false,
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ts := httptest.NewServer(api)
	defer ts.Close()

	// Match.
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/profiles/"+p.PublicID+"/matches", nil)
	res, _ := http.DefaultClient.Do(req)
	defer res.Body.Close()
	var matched struct {
		Items []store.MatchDetail `json:"items"`
	}
	_ = json.NewDecoder(res.Body).Decode(&matched)
	if len(matched.Items) == 0 {
		t.Fatal("no matches")
	}
	matchID := matched.Items[0].PublicID // was .ID (int64)

	// Draft.
	req, _ = http.NewRequest("POST", ts.URL+"/api/v1/matches/"+matchID+"/draft", nil)
	res, _ = http.DefaultClient.Do(req)
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("draft status %d: %s", res.StatusCode, body)
	}
	var draft store.DraftDetail
	_ = json.NewDecoder(res.Body).Decode(&draft)

	if draft.Generator != "template" {
		t.Fatalf("generator: %q", draft.Generator)
	}
	if draft.FallbackReason == nil {
		t.Fatalf("expected fallback_reason for disabled Ollama")
	}
	if !draft.ValidatorReport.OK {
		t.Fatalf("template should be clean: %+v", draft.ValidatorReport.Issues)
	}

	// User adds a hallucinated company.
	req, _ = http.NewRequest("PUT", ts.URL+"/api/v1/drafts/"+draft.PublicID, // was .ID
		strings.NewReader(`{"edited_body":"We both worked at Google."}`))
	req.Header.Set("Content-Type", "application/json")
	res, _ = http.DefaultClient.Do(req)
	defer res.Body.Close()
	var edited store.DraftDetail
	_ = json.NewDecoder(res.Body).Decode(&edited)
	if edited.ValidatorReport.OK {
		t.Fatalf("expected validator error for Google, got clean report")
	}

	// Test-send with errors → 409.
	req, _ = http.NewRequest("POST", ts.URL+"/api/v1/drafts/"+draft.PublicID+"/test-send", nil) // was .ID
	res, _ = http.DefaultClient.Do(req)
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("want 409 for validator errors, got %d", res.StatusCode)
	}
}

func TestStartupsList(t *testing.T) {
	var got store.StartupFilter
	h := api(fakeStore{listStartups: func(f store.StartupFilter) ([]models.Startup, string, error) {
		got = f
		return []models.Startup{{ID: 1, Name: "A"}}, "abc", nil
	}})
	rec := do(h, "GET", "/api/v1/startups?q=%20go%20&sector=AI&limit=2", "", "")
	wantCode(t, rec, 200)
	if got.Q != "go" || got.Sector != "AI" || got.Limit != 2 {
		t.Fatalf("filter = %+v", got)
	}
	var body struct {
		Items      []models.Startup `json:"items"`
		NextCursor *string          `json:"next_cursor"`
	}
	json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Items) != 1 || body.NextCursor == nil || *body.NextCursor != "abc" {
		t.Fatalf("body = %s", rec.Body)
	}
	wantCode(t, do(h, "GET", "/api/v1/startups?limit=0", "", ""), 400)
	wantCode(t, do(h, "GET", "/api/v1/startups?limit=101", "", ""), 400)
	wantCode(t, do(h, "GET", "/api/v1/startups?limit=x", "", ""), 400)
}

func TestLastPageHasNullCursor(t *testing.T) {
	h := api(fakeStore{listStartups: func(store.StartupFilter) ([]models.Startup, string, error) {
		return nil, "", nil
	}})
	rec := do(h, "GET", "/api/v1/startups", "", "")
	if !strings.Contains(rec.Body.String(), `"next_cursor":null`) {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestBadCursorAndStoreErrors(t *testing.T) {
	h := api(fakeStore{listStartups: func(store.StartupFilter) ([]models.Startup, string, error) {
		return nil, "", store.ErrBadCursor
	}})
	wantCode(t, do(h, "GET", "/api/v1/startups?cursor=zzz", "", ""), 400)

	h = api(fakeStore{listStartups: func(store.StartupFilter) ([]models.Startup, string, error) {
		return nil, "", errors.New("disk on fire")
	}})
	rec := do(h, "GET", "/api/v1/startups", "", "")
	wantCode(t, rec, 500)
	if strings.Contains(rec.Body.String(), "disk") {
		t.Fatal("internal error text must not leak to the client")
	}
}

func TestMalformedIDsNeverReachTheStore(t *testing.T) {
	h := api(fakeStore{}) // any store call would panic -> 500
	for _, p := range []string{
		"/api/v1/profiles/1", "/api/v1/profiles/" + strings.ToUpper(pid), "/api/v1/profiles/zzz",
		"/api/v1/outreach/12345", "/api/v1/startups/abc", "/api/v1/startups/0", "/api/v1/founders/-1",
	} {
		wantCode(t, do(h, "GET", p, "", ""), 404)
	}
}

func TestCreateProfile(t *testing.T) {
	var got models.ProfileFacts
	h := api(fakeStore{createProfile: func(f models.ProfileFacts) (models.Profile, error) {
		got = f
		return models.Profile{PublicID: pid, Facts: f}, nil
	}})
	rec := do(h, "POST", "/api/v1/profiles", "application/json", `{"facts":{"name":" K ","college":"IIIT"}}`)
	wantCode(t, rec, 201)
	if got.Name != "K" {
		t.Fatalf("name not trimmed: %q", got.Name)
	}
	if !strings.Contains(rec.Body.String(), `"id":"`+pid+`"`) || strings.Contains(rec.Body.String(), `"ID"`) {
		t.Fatalf("response must expose only the opaque id: %s", rec.Body)
	}

	wantCode(t, do(h, "POST", "/api/v1/profiles", "application/json", `{"facts":{"college":"IIIT"}}`), 400)
	wantCode(t, do(h, "POST", "/api/v1/profiles", "application/json", `{"facts":{"name":"K"}}`), 400)
	wantCode(t, do(h, "POST", "/api/v1/profiles", "application/json", `{"facts":{"name":"K","college":"X"},"extra":1}`), 400)
	wantCode(t, do(h, "POST", "/api/v1/profiles", "application/json", `not json`), 400)
	// An empty multipart body is a malformed form, not "not implemented".
	wantCode(t, do(h, "POST", "/api/v1/profiles", "multipart/form-data; boundary=x", ""), 400)
	wantCode(t, do(h, "POST", "/api/v1/profiles", "text/plain", "hi"), 415)

	big := `{"facts":{"name":"K","college":"X","skills":["` + strings.Repeat("a", 2<<20) + `"]}}`
	wantCode(t, do(h, "POST", "/api/v1/profiles", "application/json", big), 413)
}

// ---- CV upload ----

// multipartBody builds a multipart/form-data body with one file part.
func multipartBody(t *testing.T, field, filename string, data []byte) (contentType, body string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return mw.FormDataContentType(), buf.String()
}

// fakeML answers every request with the given status and JSON body.
func fakeML(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func echoStore(got *models.ProfileFacts) fakeStore {
	return fakeStore{createProfile: func(f models.ProfileFacts) (models.Profile, error) {
		*got = f
		return models.Profile{PublicID: pid, Facts: f}, nil
	}}
}

func TestCreateProfileFromCV(t *testing.T) {
	var got models.ProfileFacts
	ml := fakeML(t, 200, `{"facts":{"name":" Aditi Rao ","college":"IIT Bombay","skills":["Go"]},`+
		`"warnings":["no college keyword found"],"raw_text_chars":42}`)
	h := apiWithML(echoStore(&got), ml)

	ct, body := multipartBody(t, "file", "cv.pdf", []byte("%PDF-fake"))
	rec := do(h, "POST", "/api/v1/profiles", ct, body)
	wantCode(t, rec, 201)
	if got.Name != "Aditi Rao" || got.College != "IIT Bombay" {
		t.Fatalf("facts not stored/trimmed: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), `"parse_warnings":["no college keyword found"]`) ||
		!strings.Contains(rec.Body.String(), `"id":"`+pid+`"`) {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestCreateProfileFromCVKeepsIncompleteFacts(t *testing.T) {
	// The extractor warns "user must fill it", so the profile must still be
	// created; otherwise the user never reaches the editable facts form.
	var got models.ProfileFacts
	ml := fakeML(t, 200, `{"facts":{"name":"Aditi Rao","college":""},`+
		`"warnings":["no college keyword found; user must fill it"],"raw_text_chars":42}`)
	h := apiWithML(echoStore(&got), ml)

	ct, body := multipartBody(t, "file", "cv.docx", []byte("PK-fake"))
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 201)
	if got.Name != "Aditi Rao" || got.College != "" {
		t.Fatalf("facts = %+v", got)
	}
}

func TestCreateProfileFromCVMapsMLErrors(t *testing.T) {
	cases := []struct {
		name     string
		mlStatus int
		want     int
	}{
		{"unsupported type", 415, 415},
		{"no text (scanned)", 422, 422},
		{"ml says bad request", 400, 422},
		{"ml says too large", 413, 413},
		{"ml crashed", 500, 502},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ml := fakeML(t, c.mlStatus, `{"detail":"internal detail that must not leak"}`)
			h := apiWithML(fakeStore{}, ml) // a store call would panic -> 500
			ct, body := multipartBody(t, "file", "cv.pdf", []byte("x"))
			rec := do(h, "POST", "/api/v1/profiles", ct, body)
			wantCode(t, rec, c.want)
			if strings.Contains(rec.Body.String(), "internal detail") {
				t.Fatal("ML error text must not leak to the client")
			}
		})
	}
}

func TestCreateProfileFromCVMLUnreachable(t *testing.T) {
	h := api(fakeStore{}) // MLURL points at a closed port
	ct, body := multipartBody(t, "file", "cv.pdf", []byte("x"))
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 502)
}

func TestCreateProfileFromCVRejectsBadUploads(t *testing.T) {
	h := apiWithML(fakeStore{}, fakeML(t, 200, `{}`))

	ct, body := multipartBody(t, "wrong", "cv.pdf", []byte("x"))
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 400) // no 'file' field

	ct, body = multipartBody(t, "file", "cv.pdf", nil)
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 400) // empty file

	// One byte over the cap: rejected, not truncated into a corrupt PDF.
	ct, body = multipartBody(t, "file", "cv.pdf", bytes.Repeat([]byte("a"), maxUpload+1))
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 413)

	// Far over the cap: the body limit stops it before it spills to disk.
	ct, body = multipartBody(t, "file", "cv.pdf", bytes.Repeat([]byte("a"), maxUpload+multipartPadding+1))
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 413)
}

func TestCreateProfileFromCVRejectsOversizedFacts(t *testing.T) {
	long := strings.Repeat("a", maxTextLen+1)
	ml := fakeML(t, 200, `{"facts":{"name":"A","college":"B","skills":["`+long+`"]},"warnings":[],"raw_text_chars":1}`)
	h := apiWithML(fakeStore{}, ml)
	ct, body := multipartBody(t, "file", "cv.pdf", []byte("x"))
	wantCode(t, do(h, "POST", "/api/v1/profiles", ct, body), 422)
}

func TestConfirmRejectsIncompleteProfile(t *testing.T) {
	h := api(fakeStore{getProfile: func(string) (models.Profile, error) {
		return models.Profile{PublicID: pid, Facts: models.ProfileFacts{Name: "K"}}, nil // no college
	}})
	wantCode(t, do(h, "POST", "/api/v1/profiles/"+pid+"/confirm", "", ""), 422)
}

func TestDeleteProfile(t *testing.T) {
	h := api(fakeStore{deleteProfile: func(id string) error {
		if id != pid {
			return store.ErrNotFound
		}
		return nil
	}})
	wantCode(t, do(h, "DELETE", "/api/v1/profiles/"+pid, "", ""), 204)
	wantCode(t, do(h, "DELETE", "/api/v1/profiles/"+strings.Repeat("a", 32), "", ""), 404)
}

func TestListOutreachRequiresProfile(t *testing.T) {
	var got store.OutreachFilter
	h := api(fakeStore{listOutreach: func(f store.OutreachFilter) ([]store.OutreachItem, string, error) {
		got = f
		return []store.OutreachItem{}, "", nil
	}})
	wantCode(t, do(h, "GET", "/api/v1/outreach", "", ""), 400)
	wantCode(t, do(h, "GET", "/api/v1/outreach?profile_id=1", "", ""), 400)
	wantCode(t, do(h, "GET", "/api/v1/outreach?profile_id="+pid+"&status=sent", "", ""), 400)
	wantCode(t, do(h, "GET", "/api/v1/outreach?profile_id="+pid+"&status=replied", "", ""), 200)
	if got.ProfileID != pid || got.Status != "replied" || got.Limit != 25 {
		t.Fatalf("filter = %+v", got)
	}
}

func TestPatchOutreach(t *testing.T) {
	var gotS, gotN *string
	called := 0
	h := api(fakeStore{updateOut: func(_ string, s, n *string) (store.OutreachDetail, error) {
		called++
		gotS, gotN = s, n
		return store.OutreachDetail{}, nil
	}})
	path := "/api/v1/outreach/" + pid
	for _, body := range []string{
		`{"status":"test_sent"}`, `{"status":"drafted"}`, `{"status":"bogus"}`, `{}`, `{"notes":null}`,
		`{"status":"closed","bad":1}`, `{"notes":"` + strings.Repeat("a", 2001) + `"}`,
	} {
		wantCode(t, do(h, "PATCH", path, "application/json", body), 400)
	}
	if called != 0 {
		t.Fatal("rejected requests must not reach the store")
	}

	wantCode(t, do(h, "PATCH", path, "application/json", `{"status":"replied","notes":"hi"}`), 200)
	if gotS == nil || *gotS != "replied" || gotN == nil || *gotN != "hi" {
		t.Fatal("status and notes should be passed through")
	}
	wantCode(t, do(h, "PATCH", path, "application/json", `{"notes":"only"}`), 200)
	if gotS != nil || gotN == nil {
		t.Fatal("notes-only patch must leave status nil")
	}
	wantCode(t, do(h, "PATCH", path, "application/json", `{"notes":""}`), 200) // clearing notes is allowed
}

func TestRunMatchingHappyPath(t *testing.T) {
	mlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embed" {
			http.NotFound(w, r)
			return
		}
		vec := make([]float32, 384)
		vec[0] = 1
		_ = json.NewEncoder(w).Encode(map[string]any{
			"embedding": vec, "dim": 384, "backend": "fallback",
		})
	}))
	defer mlSrv.Close()

	ctx := context.Background()
	database, err := db.Open(ctx, db.DriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := db.Migrate(ctx, database); err != nil {
		t.Fatal(err)
	}
	st := store.NewSQL(database)

	for _, q := range []string{
		`INSERT INTO startups(id, name, domain) VALUES (1,'Acme','acme.com')`,
		`INSERT INTO founders(id, startup_id, name, college, city, past_companies, interests)
		 VALUES (1,1,'Ravi','IIT Bombay','Bengaluru','["Stripe"]','["Go"]')`,
		`INSERT INTO founders(id, startup_id, name, college, city, past_companies, interests)
		 VALUES (2,1,'Sita','IIT Delhi','Mumbai','[]','[]')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatal(err)
		}
	}

	p, err := st.CreateProfile(ctx, models.ProfileFacts{
		Name: "Aditi", College: "IIT Bombay", City: "Bengaluru",
		Companies: []string{"Stripe"}, Skills: []string{"Go"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConfirmProfile(ctx, p.PublicID); err != nil {
		t.Fatal(err)
	}

	api := New(Deps{
		DB: database, Store: st, MLURL: mlSrv.URL,
		AllowedOrigin: "http://localhost:3000",
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ts := httptest.NewServer(api)
	defer ts.Close()

	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/profiles/"+p.PublicID+"/matches", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("status %d: %s", res.StatusCode, body)
	}
	var out struct {
		Items []store.MatchDetail `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("got %d items, want 2", len(out.Items))
	}
	if out.Items[0].Founder.Name != "Ravi" {
		t.Fatalf("want Ravi first, got %s", out.Items[0].Founder.Name)
	}
	if out.Items[0].Rank != 1 || out.Items[1].Rank != 2 {
		t.Fatalf("ranks: %d %d", out.Items[0].Rank, out.Items[1].Rank)
	}
}

func TestRunMatchingRejectsUnconfirmed(t *testing.T) {
	ctx := context.Background()
	database, err := db.Open(ctx, db.DriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	_ = db.Migrate(ctx, database)
	st := store.NewSQL(database)

	p, _ := st.CreateProfile(ctx, models.ProfileFacts{Name: "Aditi", College: "IIT Bombay"})

	api := New(Deps{DB: database, Store: st, MLURL: "http://127.0.0.1:1",
		AllowedOrigin: "http://localhost:3000",
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil))})
	ts := httptest.NewServer(api)
	defer ts.Close()

	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/profiles/"+p.PublicID+"/matches", nil)
	res, _ := http.DefaultClient.Do(req)
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		t.Fatalf("want 409, got %d", res.StatusCode)
	}
}
