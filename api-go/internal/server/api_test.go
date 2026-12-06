package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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

func api(fs fakeStore) http.Handler {
	return New(Deps{
		DB: fakePinger{}, Store: fs, MLURL: "http://127.0.0.1:1", AllowedOrigin: "https://app.example",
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
	wantCode(t, do(h, "POST", "/api/v1/profiles", "multipart/form-data; boundary=x", ""), 501)
	wantCode(t, do(h, "POST", "/api/v1/profiles", "text/plain", "hi"), 415)

	big := `{"facts":{"name":"K","college":"X","skills":["` + strings.Repeat("a", 2<<20) + `"]}}`
	wantCode(t, do(h, "POST", "/api/v1/profiles", "application/json", big), 413)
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
