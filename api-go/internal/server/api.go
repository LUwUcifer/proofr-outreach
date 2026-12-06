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

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
	"github.com/luwucifer/proofr-outreach/api-go/internal/store"
)

const (
	maxJSONBody  = 1 << 20 // 1 MiB
	defaultLimit = 25
	maxLimit     = 100
	maxListItems = 100
	maxTextLen   = 2000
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

// validateFacts trims text and enforces the required fields and size caps.
func validateFacts(f *models.ProfileFacts) string {
	f.Name, f.College = strings.TrimSpace(f.Name), strings.TrimSpace(f.College)
	if f.Name == "" {
		return "name is required"
	}
	if f.College == "" {
		return "college is required"
	}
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
		if err := r.ParseMultipartForm(5 << 20); err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "invalid multipart form")
			return
		}
		file, hdr, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "missing 'file' field")
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, 5<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "could not read file")
			return
		}
		if len(data) == 0 {
			writeError(w, http.StatusBadRequest, "bad_request", "empty file")
			return
		}

		parsed, err := d.parseCV(r.Context(), hdr.Filename, data)
		if err != nil {
			d.Logger.Error("ml parse", "filename", hdr.Filename, "err", err)
			writeError(w, http.StatusBadGateway, "upstream_error", "CV parsing failed")
			return
		}
		if msg := validateFacts(&parsed.Facts); msg != "" {
			writeError(w, http.StatusUnprocessableEntity, "unprocessable",
				"parsed CV is missing required facts: "+msg)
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

	default:
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media", "use application/json or multipart/form-data")
	}
}

// mlParseResponse mirrors ml-py's ParseResponse.
type mlParseResponse struct {
	Facts        models.ProfileFacts `json:"facts"`
	Warnings     []string            `json:"warnings"`
	RawTextChars int                 `json:"raw_text_chars"`
}

// parseCV posts the upload to the ML service and returns its structured facts.
// Errors are wrapped so the caller can log the upstream status and body.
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
		return nil, fmt.Errorf("ml /parse %d: %s", res.StatusCode, body)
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
