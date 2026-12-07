package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/drafter"
	"github.com/luwucifer/proofr-outreach/api-go/internal/matcher"
	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
	"github.com/luwucifer/proofr-outreach/api-go/internal/sender"
	"github.com/luwucifer/proofr-outreach/api-go/internal/store"
	"github.com/luwucifer/proofr-outreach/api-go/internal/validator"
)

const (
	maxJSONBody  = 1 << 20 // 1 MiB
	defaultLimit = 25
	maxLimit     = 100
	maxListItems = 100
	maxTextLen   = 2000

	maxUpload        = 5 << 20 // CV file, in bytes
	multipartPadding = 1 << 20 // boundaries and headers around the file part
)

var publicIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (d Deps) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/startups", d.listStartups)
	mux.HandleFunc("GET /api/v1/startups/{startupId}", d.getStartup)
	mux.HandleFunc("GET /api/v1/stats", d.getStats)
	mux.HandleFunc("GET /api/v1/founders/{founderId}", d.getFounder)

	mux.HandleFunc("POST /api/v1/profiles", d.createProfile)
	mux.HandleFunc("GET /api/v1/profiles/{profileId}", d.getProfile)
	mux.HandleFunc("PUT /api/v1/profiles/{profileId}", d.updateProfile)
	mux.HandleFunc("DELETE /api/v1/profiles/{profileId}", d.deleteProfile)
	mux.HandleFunc("POST /api/v1/profiles/{profileId}/confirm", d.confirmProfile)

	mux.HandleFunc("GET /api/v1/outreach", d.listOutreach)
	mux.HandleFunc("GET /api/v1/outreach/{outreachId}", d.getOutreach)
	mux.HandleFunc("PATCH /api/v1/outreach/{outreachId}", d.updateOutreach)

	mux.HandleFunc("POST /api/v1/profiles/{profileId}/matches", d.runMatching)
	mux.HandleFunc("GET /api/v1/profiles/{profileId}/matches", d.listMatches)

	mux.HandleFunc("POST /api/v1/matches/{matchId}/draft", d.createDraft)
	mux.HandleFunc("GET /api/v1/matches/{matchId}/draft", d.getDraft)
	mux.HandleFunc("PUT /api/v1/drafts/{draftId}", d.updateDraft)
	mux.HandleFunc("POST /api/v1/drafts/{draftId}/test-send", d.testSend)
}

// ---- helpers ----

func (d Deps) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, store.ErrBadCursor):
		writeError(w, http.StatusBadRequest, "bad_request", "invalid cursor")
	default:
		d.Logger.Error("store error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal server error")
	}
}

// pathID returns a validated opaque id, or writes a 404 and returns false.
// Malformed ids get the same answer as unknown ones.
func pathID(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	id := r.PathValue(name)
	if !publicIDRe.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return "", false
	}
	return id, true
}

func pathInt(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusNotFound, "not_found", "not found")
		return 0, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		}
		return false
	}
	return true
}

// parseLimit reads ?limit=, defaulting to 25 and capping at 100.
func parseLimit(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return defaultLimit, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > maxLimit {
		writeError(w, http.StatusBadRequest, "bad_request", "limit must be between 1 and 100")
		return 0, false
	}
	return n, true
}

// validateFacts is the full check used wherever the user must have supplied
// a complete profile: JSON create, update, and confirm. It trims text and
// requires name and college, then applies the size caps.
func validateFacts(f *models.ProfileFacts) string {
	f.Name, f.College = strings.TrimSpace(f.Name), strings.TrimSpace(f.College)
	if f.Name == "" {
		return "name is required"
	}
	if f.College == "" {
		return "college is required"
	}
	return validateFactLimits(f)
}

// validateFactLimits trims name and college and enforces only the size caps.
// The CV-upload path uses it directly: the extractor may legitimately leave
// name or college empty, and the user completes them in the editable form.
// Confirm still requires both through validateFacts.
func validateFactLimits(f *models.ProfileFacts) string {
	f.Name, f.College = strings.TrimSpace(f.Name), strings.TrimSpace(f.College)
	lists := [][]string{f.Skills, f.Companies, f.Positions, f.Interests, f.Achievements}
	for _, l := range lists {
		if len(l) > maxListItems {
			return "too many items in a list (max 100)"
		}
		for _, s := range l {
			if len(s) > maxTextLen {
				return "an item is too long (max 2000 characters)"
			}
		}
	}
	if len(f.Projects) > maxListItems {
		return "too many projects (max 100)"
	}
	for _, p := range f.Projects {
		if strings.TrimSpace(p.Name) == "" {
			return "every project needs a name"
		}
		if len(p.Description) > maxTextLen*2 {
			return "a project description is too long"
		}
	}
	for _, s := range []string{f.Name, f.College, f.Degree, f.City} {
		if len(s) > maxTextLen {
			return "a field is too long (max 2000 characters)"
		}
	}
	return ""
}

// ---- startups, founders, stats ----

func (d Deps) listStartups(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimit(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	items, next, err := d.Store.ListStartups(r.Context(), store.StartupFilter{
		Q: strings.TrimSpace(q.Get("q")), Sector: q.Get("sector"), City: q.Get("city"),
		Limit: limit, Cursor: q.Get("cursor"),
	})
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pageOf(items, next))
}

// pageOf builds a {items, next_cursor} body; next_cursor is null on the last page.
func pageOf[T any](items []T, next string) map[string]any {
	var c any
	if next != "" {
		c = next
	}
	return map[string]any{"items": items, "next_cursor": c}
}

func (d Deps) getStartup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "startupId")
	if !ok {
		return
	}
	s, err := d.Store.GetStartup(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (d Deps) getFounder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(w, r, "founderId")
	if !ok {
		return
	}
	f, err := d.Store.GetFounder(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (d Deps) getStats(w http.ResponseWriter, r *http.Request) {
	s, err := d.Store.Stats(r.Context())
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// ---- profiles ----

type factsBody struct {
	Facts models.ProfileFacts `json:"facts"`
}

// createProfileResponse embeds Profile so JSON stays flat, and adds the
// parse warnings when the profile was created from an uploaded CV.
type createProfileResponse struct {
	models.Profile
	ParseWarnings []string `json:"parse_warnings,omitempty"`
}

func (d Deps) createProfile(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "application/json"):
		var b factsBody
		if !readJSON(w, r, &b) {
			return
		}
		if msg := validateFacts(&b.Facts); msg != "" {
			writeError(w, http.StatusBadRequest, "bad_request", msg)
			return
		}
		p, err := d.Store.CreateProfile(r.Context(), b.Facts)
		if err != nil {
			d.fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, createProfileResponse{Profile: p})

	case strings.HasPrefix(ct, "multipart/form-data"):
		d.createProfileFromCV(w, r)

	default:
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "use application/json or multipart/form-data")
	}
}

func (d Deps) createProfileFromCV(w http.ResponseWriter, r *http.Request) {
	// ParseMultipartForm's argument only caps memory; bigger parts spill to
	// disk. The body cap is what actually bounds the upload.
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+multipartPadding)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		// The string check covers Go versions where multipart does not wrap
		// the reader's error with %w.
		if errors.As(err, &tooBig) || strings.Contains(err.Error(), "request body too large") {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "file too large (max 5 MB)")
		} else {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid multipart form")
		}
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }() // delete spilled temp files

	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "missing 'file' field")
		return
	}
	defer file.Close()

	// Read one byte past the limit so an oversized file is rejected instead
	// of being silently truncated into a corrupt PDF.
	data, err := io.ReadAll(io.LimitReader(file, maxUpload+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "could not read file")
		return
	}
	if len(data) > maxUpload {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "file too large (max 5 MB)")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "empty file")
		return
	}

	parsed, err := d.parseCV(r.Context(), hdr.Filename, data)
	if err != nil {
		var me *mlError
		if errors.As(err, &me) {
			switch me.Status {
			case http.StatusRequestEntityTooLarge:
				writeError(w, http.StatusRequestEntityTooLarge, "too_large", "file too large (max 5 MB)")
				return
			case http.StatusUnsupportedMediaType:
				writeError(w, http.StatusUnsupportedMediaType, "unsupported_media",
					"unsupported file type; use a PDF, DOCX or TXT file")
				return
			case http.StatusBadRequest, http.StatusUnprocessableEntity:
				// The user's file, not our fault: scanned, encrypted or corrupt.
				d.Logger.Info("cv not readable", "filename", hdr.Filename, "ml_status", me.Status)
				writeError(w, http.StatusUnprocessableEntity, "unprocessable",
					"could not read text from this file; try a text-based PDF or a DOCX")
				return
			}
		}
		d.Logger.Error("ml parse", "filename", hdr.Filename, "err", err)
		writeError(w, http.StatusBadGateway, "upstream_error", "CV parsing failed")
		return
	}

	// Only size caps here. A missing name or college is not an error: the
	// extractor warns about it and the user fills it in on the facts form.
	if msg := validateFactLimits(&parsed.Facts); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, "unprocessable",
			"parsed CV exceeds limits: "+msg)
		return
	}
	p, err := d.Store.CreateProfile(r.Context(), parsed.Facts)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, createProfileResponse{
		Profile:       p,
		ParseWarnings: parsed.Warnings,
	})
}

// mlParseResponse mirrors ml-py's ParseResponse.
type mlParseResponse struct {
	Facts        models.ProfileFacts `json:"facts"`
	Warnings     []string            `json:"warnings"`
	RawTextChars int                 `json:"raw_text_chars"`
}

// mlError is a non-200 answer from the ML service, kept typed so the handler
// can turn the user's own mistakes (415, 422) into the right status.
type mlError struct {
	Status int
	Body   string
}

func (e *mlError) Error() string { return fmt.Sprintf("ml /parse %d: %s", e.Status, e.Body) }

// parseCV posts the upload to the ML service and returns its structured facts.
func (d Deps) parseCV(ctx context.Context, filename string, data []byte) (*mlParseResponse, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return nil, fmt.Errorf("build multipart: %w", err)
	}
	if _, err := fw.Write(data); err != nil {
		return nil, fmt.Errorf("write file part: %w", err)
	}
	if err := mw.Close(); err != nil {
		return nil, fmt.Errorf("close multipart: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.MLURL+"/parse", &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())

	res, err := d.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ml /parse: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, &mlError{Status: res.StatusCode, Body: string(body)}
	}

	var out mlParseResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode /parse: %w", err)
	}
	return &out, nil
}

func (d Deps) getProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "profileId")
	if !ok {
		return
	}
	p, err := d.Store.GetProfile(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (d Deps) updateProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "profileId")
	if !ok {
		return
	}
	var b factsBody
	if !readJSON(w, r, &b) {
		return
	}
	if msg := validateFacts(&b.Facts); msg != "" {
		writeError(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	p, err := d.Store.UpdateProfileFacts(r.Context(), id, b.Facts)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (d Deps) deleteProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "profileId")
	if !ok {
		return
	}
	if err := d.Store.DeleteProfile(r.Context(), id); err != nil {
		d.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) confirmProfile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "profileId")
	if !ok {
		return
	}
	cur, err := d.Store.GetProfile(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	facts := cur.Facts
	if msg := validateFacts(&facts); msg != "" {
		writeError(w, http.StatusUnprocessableEntity, "unprocessable", msg)
		return
	}
	p, err := d.Store.ConfirmProfile(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// ---- outreach ----

func (d Deps) listOutreach(w http.ResponseWriter, r *http.Request) {
	limit, ok := parseLimit(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	profile := q.Get("profile_id")
	if !publicIDRe.MatchString(profile) {
		writeError(w, http.StatusBadRequest, "bad_request", "profile_id is required")
		return
	}
	status := q.Get("status")
	if status != "" && !validStatus(status) {
		writeError(w, http.StatusBadRequest, "bad_request", "invalid status")
		return
	}
	items, next, err := d.Store.ListOutreach(r.Context(), store.OutreachFilter{
		ProfileID: profile, Status: status, Limit: limit, Cursor: q.Get("cursor"),
	})
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pageOf(items, next))
}

func validStatus(s string) bool {
	switch s {
	case models.StatusDrafted, models.StatusTestSent, models.StatusReplied,
		models.StatusFollowUp, models.StatusClosed:
		return true
	}
	return false
}

func (d Deps) getOutreach(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "outreachId")
	if !ok {
		return
	}
	o, err := d.Store.GetOutreach(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

type outreachPatch struct {
	Status *string `json:"status"`
	Notes  *string `json:"notes"`
}

func (d Deps) updateOutreach(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "outreachId")
	if !ok {
		return
	}
	var b outreachPatch
	if !readJSON(w, r, &b) {
		return
	}
	if b.Status == nil && b.Notes == nil {
		writeError(w, http.StatusBadRequest, "bad_request", "provide status and/or notes")
		return
	}
	if b.Status != nil && !models.ManualStatuses[*b.Status] {
		writeError(w, http.StatusBadRequest, "bad_request",
			"status may only be set to replied, follow_up or closed")
		return
	}
	if b.Notes != nil && len(*b.Notes) > maxTextLen {
		writeError(w, http.StatusBadRequest, "bad_request", "notes too long (max 2000 characters)")
		return
	}
	o, err := d.Store.UpdateOutreach(r.Context(), id, b.Status, b.Notes)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// ---- matching ----

type matchesBody struct {
	Limit *int `json:"limit"`
}

func (d Deps) runMatching(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "profileId")
	if !ok {
		return
	}

	var b matchesBody
	if r.ContentLength > 0 {
		if !readJSON(w, r, &b) {
			return
		}
	}
	limit := 10
	if b.Limit != nil {
		if *b.Limit < 1 || *b.Limit > 50 {
			writeError(w, http.StatusBadRequest, "bad_request", "limit must be between 1 and 50")
			return
		}
		limit = *b.Limit
	}

	profile, err := d.Store.GetProfile(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	if profile.ConfirmedAt == nil {
		writeError(w, http.StatusConflict, "conflict", "profile must be confirmed before matching")
		return
	}

	// Profile embedding: compute once, cache in DB.
	profileBlob := profile.Embedding
	if len(profileBlob) == 0 {
		if v, err := d.embed(r.Context(), profileText(profile.Facts)); err == nil {
			profileBlob = matcher.EncodeVec(v)
			if err := d.Store.UpdateProfileEmbedding(r.Context(), profile.PublicID, profileBlob); err != nil {
				d.Logger.Warn("cache profile embedding", "id", profile.PublicID, "err", err)
			}
		} else {
			d.Logger.Warn("embed profile", "id", profile.PublicID, "err", err)
		}
	}
	profileEmbed := matcher.DecodeVec(profileBlob)

	// Founder embeddings: same pattern, one per founder, cached.
	rows, err := d.Store.ListFoundersWithStartup(r.Context())
	if err != nil {
		d.fail(w, err)
		return
	}
	founders := make([]matcher.FounderInput, 0, len(rows))
	for _, row := range rows {
		if len(row.Founder.Embedding) == 0 {
			if v, err := d.embed(r.Context(), founderText(row.Founder, row.Startup)); err == nil {
				row.Founder.Embedding = matcher.EncodeVec(v)
				if err := d.Store.UpdateFounderEmbedding(r.Context(), row.Founder.ID, row.Founder.Embedding); err != nil {
					d.Logger.Warn("cache founder embedding", "id", row.Founder.ID, "err", err)
				}
			} else {
				d.Logger.Warn("embed founder", "id", row.Founder.ID, "err", err)
			}
		}
		founders = append(founders, matcher.FounderInput{Founder: row.Founder, Startup: row.Startup})
	}

	results := matcher.Rank(profile.Facts, profileEmbed, founders, limit)

	inputs := make([]store.MatchInput, 0, len(results))
	for _, res := range results {
		inputs = append(inputs, store.MatchInput{
			FounderID: res.FounderID, Rank: res.Rank,
			Score: res.Score, RuleScore: res.RuleScore, EmbedScore: res.EmbedScore,
			Hooks: res.Hooks, Reason: res.Reason,
		})
	}
	if err := d.Store.ReplaceMatches(r.Context(), id, inputs); err != nil {
		d.fail(w, err)
		return
	}

	items, err := d.Store.ListMatches(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (d Deps) listMatches(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "profileId")
	if !ok {
		return
	}
	items, err := d.Store.ListMatches(r.Context(), id)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// embed calls ML /embed and returns the vector.
func (d Deps) embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.MLURL+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := d.HTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, fmt.Errorf("ml /embed %d: %s", res.StatusCode, b)
	}
	var out struct {
		Embedding []float32 `json:"embedding"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Embedding, nil
}

func profileText(p models.ProfileFacts) string {
	parts := []string{
		p.Name, p.College, p.Degree, p.City,
		strings.Join(p.Skills, ", "),
		strings.Join(p.Companies, ", "),
		strings.Join(p.Interests, ", "),
		strings.Join(p.Positions, ", "),
	}
	for _, pr := range p.Projects {
		parts = append(parts, pr.Name, pr.Description)
		parts = append(parts, pr.Tech...)
		parts = append(parts, pr.Achievements...)
	}
	return strings.Join(parts, " ")
}

func founderText(f models.Founder, s models.Startup) string {
	return strings.Join([]string{
		f.Name, f.Role, f.College, f.Bio,
		strings.Join(f.PastCompanies, ", "),
		strings.Join(f.Interests, ", "),
		s.Name, s.OneLiner, s.Sector,
		strings.Join(s.TechStack, ", "),
	}, " ")
}

// ---- drafts ----

// buildWhitelist returns every string the validator may legitimately match
// against: hooks, profile facts, founder facts, startup facts.
func buildWhitelist(profile models.ProfileFacts, founder models.Founder, startup models.Startup, hooks []models.Hook) []string {
	var w []string
	for _, h := range hooks {
		w = append(w, h.Label, h.UserFact, h.FounderFact)
	}
	w = append(w, profile.Name, profile.College, profile.Degree, profile.City)
	w = append(w, profile.Skills...)
	w = append(w, profile.Companies...)
	w = append(w, profile.Interests...)
	w = append(w, profile.Positions...)
	// Project facts are now part of the template.
	for _, pr := range profile.Projects {
		w = append(w, pr.Name, pr.Description)
		w = append(w, pr.Tech...)
		w = append(w, pr.Achievements...)
	}
	w = append(w, founder.Name, founder.College, founder.City)
	w = append(w, founder.PastCompanies...)
	w = append(w, founder.Interests...)
	w = append(w, startup.Name, startup.City, startup.Sector, startup.OneLiner)
	w = append(w, startup.TechStack...)
	// Add individual name tokens so greetings like "Hi Rohan" validate:
	// the template writes firstWord(founder.Name), not the full name.
	for _, name := range []string{profile.Name, founder.Name} {
		for _, part := range strings.Fields(name) {
			if len(part) >= 3 {
				w = append(w, part)
			}
		}
	}
	return w
}

type createDraftBody struct {
	ProjectIndex *int `json:"project_index"`
}

func (d Deps) createDraft(w http.ResponseWriter, r *http.Request) {
	matchID, ok := pathID(w, r, "matchId")
	if !ok {
		return
	}
	force := r.URL.Query().Get("force") == "true"

	var b createDraftBody
	if r.ContentLength > 0 {
		if !readJSON(w, r, &b) {
			return
		}
	}

	match, err := d.Store.GetMatchByPublicID(r.Context(), matchID)
	if err != nil {
		d.fail(w, err)
		return
	}

	// Refuse to discard user edits unless force=true.
	if match.DraftID != "" && !force {
		if existing, err := d.Store.GetDraftByPublicID(r.Context(), match.DraftID); err == nil {
			if existing.EditedBody != "" {
				writeError(w, http.StatusConflict, "conflict",
					"draft has user edits; pass force=true to regenerate")
				return
			}
		}
	}

	// Determine the project to feature: explicit body wins, otherwise reuse
	// what the existing draft chose, otherwise -1 (auto).
	projectIndex := -1
	if b.ProjectIndex != nil {
		projectIndex = *b.ProjectIndex
	} else if match.DraftID != "" {
		if existing, err := d.Store.GetDraftByPublicID(r.Context(), match.DraftID); err == nil {
			projectIndex = existing.FeaturedProjectIndex
		}
	}

	profileDetail, err := d.Store.GetProfileByMatchPublicID(r.Context(), match.Match.PublicID)
	if err != nil {
		d.fail(w, err)
		return
	}
	if projectIndex < -1 || projectIndex >= len(profileDetail.Facts.Projects) {
		writeError(w, http.StatusBadRequest, "bad_request", "project_index out of range")
		return
	}

	tpl := drafter.Generate(profileDetail.Facts, match.Founder, match.Startup, match.Hooks, projectIndex)

	body := tpl.Body
	generator := models.GeneratorTemplate
	var fallbackReason *string

	if d.EnableOllama {
		if rewritten, err := d.mlDraft(r.Context(), tpl.Subject, tpl.Body,
			match.Hooks, profileDetail.Facts, match.Founder, match.Startup); err == nil {
			body = rewritten
			generator = models.GeneratorLLM
		} else {
			reason := "ollama unavailable: " + err.Error()
			fallbackReason = &reason
			d.Logger.Warn("llm draft fallback", "match", matchID, "err", err)
		}
	} else {
		reason := "ENABLE_OLLAMA is false"
		fallbackReason = &reason
	}

	whitelist := buildWhitelist(profileDetail.Facts, match.Founder, match.Startup, match.Hooks)
	report := validator.Validate(body, whitelist)

	draft, err := d.Store.UpsertDraftForMatch(r.Context(), matchID, tpl.Subject, body, generator,
		fallbackReason, report, projectIndex)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}
func (d Deps) getDraft(w http.ResponseWriter, r *http.Request) {
	matchID, ok := pathID(w, r, "matchId")
	if !ok {
		return
	}
	draft, err := d.Store.GetDraftByMatchPublicID(r.Context(), matchID)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, draft)
}

type draftPutBody struct {
	Subject    *string `json:"subject"`
	EditedBody string  `json:"edited_body"`
}

func (d Deps) updateDraft(w http.ResponseWriter, r *http.Request) {
	draftID, ok := pathID(w, r, "draftId")
	if !ok {
		return
	}
	var b draftPutBody
	if !readJSON(w, r, &b) {
		return
	}
	if len(b.EditedBody) > 5000 {
		writeError(w, http.StatusBadRequest, "bad_request", "edited_body too long (max 5000)")
		return
	}
	if b.Subject != nil && len(*b.Subject) > 200 {
		writeError(w, http.StatusBadRequest, "bad_request", "subject too long (max 200)")
		return
	}

	existing, err := d.Store.GetDraftByPublicID(r.Context(), draftID)
	if err != nil {
		d.fail(w, err)
		return
	}

	// Rebuild the whitelist: draft edits need the same context as generation.
	match, err := d.Store.GetMatchByPublicID(r.Context(), existing.MatchID)
	if err != nil {
		d.fail(w, err)
		return
	}
	profile, err := d.Store.GetProfileByMatchPublicID(r.Context(), match.Match.PublicID)
	if err != nil {
		d.fail(w, err)
		return
	}

	subject := existing.Subject
	if b.Subject != nil {
		subject = *b.Subject
	}
	bodyToCheck := b.EditedBody
	if bodyToCheck == "" {
		bodyToCheck = existing.Body
	}
	whitelist := buildWhitelist(profile.Facts, match.Founder, match.Startup, match.Hooks)
	report := validator.Validate(bodyToCheck, whitelist)

	updated, err := d.Store.UpdateDraftEdits(r.Context(), draftID, subject, b.EditedBody, report)
	if err != nil {
		d.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (d Deps) testSend(w http.ResponseWriter, r *http.Request) {
	draftID, ok := pathID(w, r, "draftId")
	if !ok {
		return
	}
	if d.TestRecipient == "" {
		writeError(w, http.StatusConflict, "conflict", "TEST_RECIPIENT is not configured")
		return
	}

	draft, err := d.Store.GetDraftByPublicID(r.Context(), draftID)
	if err != nil {
		d.fail(w, err)
		return
	}
	if !draft.ValidatorReport.OK {
		writeError(w, http.StatusConflict, "conflict",
			"draft has validator errors; fix them before sending")
		return
	}

	match, err := d.Store.GetMatchByPublicID(r.Context(), draft.MatchID)
	if err != nil {
		d.fail(w, err)
		return
	}
	// Safety check: if the founder's stored email equals the test recipient,
	// refuse. This should never happen with the current config but is a
	// belt-and-suspenders guard against accidental overrides.
	if match.Founder.Email != "" && strings.EqualFold(match.Founder.Email, d.TestRecipient) {
		writeError(w, http.StatusInternalServerError, "internal",
			"safety: test recipient matches founder email; refusing to send")
		return
	}

	body := draft.EditedBody
	if body == "" {
		body = draft.Body
	}
	err = sender.Send(d.SMTPHost, d.SMTPPort, sender.Message{
		To:      d.TestRecipient,
		From:    d.FromAddress,
		Subject: draft.Subject,
		Body:    body,
	})
	if err != nil {
		d.Logger.Error("smtp send", "err", err)
		writeError(w, http.StatusBadGateway, "upstream_error", "could not send via SMTP")
		return
	}

	outreach, err := d.Store.MarkTestSent(r.Context(), draftID)
	if err != nil {
		d.fail(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"sent_to":     d.TestRecipient,
		"mailpit_url": d.MailpitUIURL,
		"outreach":    outreach,
	})
}

// mlDraft posts the template to ML's /draft endpoint for optional rewrite.
func (d Deps) mlDraft(ctx context.Context, subject, body string, hooks []models.Hook,
	profile models.ProfileFacts, founder models.Founder, startup models.Startup) (string, error) {
	payload := map[string]any{
		"template": body,
		"subject":  subject,
		"hooks":    hooks,
		"profile":  profile,
		"founder":  founder,
		"startup":  startup,
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.MLURL+"/draft", bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := d.HTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return "", fmt.Errorf("ml /draft %d: %s", res.StatusCode, b)
	}
	var out struct {
		Body string `json:"body"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.Body) == "" {
		return "", fmt.Errorf("ml /draft returned empty body")
	}
	return out.Body, nil
}
