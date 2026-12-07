// Package store is the data-access layer. Handlers depend on the Store
// interface; SQL is the SQLite implementation.
package store

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

var (
	// ErrNotFound is returned when a row does not exist.
	ErrNotFound = errors.New("store: not found")
	// ErrBadCursor is returned for a malformed pagination cursor.
	ErrBadCursor = errors.New("store: bad cursor")
)

type DraftDetail struct {
	models.Draft
	OutreachID string `json:"outreach_id,omitempty"`
	MatchID    string `json:"match_id"`
	ProfileID  string `json:"profile_id"`
}

type Store interface {
	ListStartups(ctx context.Context, f StartupFilter) (items []models.Startup, nextCursor string, err error)
	GetStartup(ctx context.Context, id int64) (StartupDetail, error)
	GetFounder(ctx context.Context, id int64) (FounderDetail, error)
	Stats(ctx context.Context) (Stats, error)

	CreateProfile(ctx context.Context, facts models.ProfileFacts) (models.Profile, error)
	GetProfile(ctx context.Context, publicID string) (models.Profile, error)
	UpdateProfileFacts(ctx context.Context, publicID string, facts models.ProfileFacts) (models.Profile, error)
	ConfirmProfile(ctx context.Context, publicID string) (models.Profile, error)
	DeleteProfile(ctx context.Context, publicID string) error

	ListOutreach(ctx context.Context, f OutreachFilter) (items []OutreachItem, nextCursor string, err error)
	GetOutreach(ctx context.Context, publicID string) (OutreachDetail, error)
	// UpdateOutreach applies a manual status and/or notes change. A status
	// change appends an event; a notes-only change does not.
	UpdateOutreach(ctx context.Context, publicID string, status *string, notes *string) (OutreachDetail, error)
	ListFoundersWithStartup(ctx context.Context) ([]FounderWithStartup, error)
	UpdateFounderEmbedding(ctx context.Context, founderID int64, blob []byte) error
	UpdateProfileEmbedding(ctx context.Context, profilePublicID string, blob []byte) error
	ReplaceMatches(ctx context.Context, profilePublicID string, matches []MatchInput) error
	ListMatches(ctx context.Context, profilePublicID string) ([]MatchDetail, error)

	GetMatchByPublicID(ctx context.Context, publicID string) (MatchDetail, error)
	GetDraftByMatchPublicID(ctx context.Context, matchPublicID string) (DraftDetail, error)
	GetDraftByPublicID(ctx context.Context, draftPublicID string) (DraftDetail, error)
	UpsertDraftForMatch(ctx context.Context, matchPublicID, subject, body string,
		generator string, fallbackReason *string, report models.ValidatorReport,
		featuredProjectIndex int) (DraftDetail, error)
	UpdateDraftEdits(ctx context.Context, draftPublicID, subject, editedBody string, report models.ValidatorReport) (DraftDetail, error)
	MarkTestSent(ctx context.Context, draftPublicID string) (OutreachDetail, error)
	GetProfileByMatchPublicID(ctx context.Context, matchPublicID string) (models.Profile, error)
}

type StartupFilter struct {
	Q, Sector, City string
	Limit           int
	Cursor          string
}

type StartupDetail struct {
	models.Startup
	Founders []models.Founder `json:"founders"`
}

// FounderDetail embeds Founder so its fields are flattened in JSON.
type FounderDetail struct {
	models.Founder
	Startup models.Startup `json:"startup"`
}

type Stats struct {
	Startups              int            `json:"startups"`
	Founders              int            `json:"founders"`
	Sources               int            `json:"sources"`
	FoundersByEmailStatus map[string]int `json:"founders_by_email_status"`
	StartupsBySector      map[string]int `json:"startups_by_sector"`
	StartupsByCity        map[string]int `json:"startups_by_city"`
}

type FounderWithStartup struct {
	Founder models.Founder
	Startup models.Startup
}

type MatchInput struct {
	FounderID  int64
	Rank       int
	Score      float64
	RuleScore  float64
	EmbedScore float64
	Hooks      []models.Hook
	Reason     string
}

type MatchDetail struct {
	models.Match
	Founder models.Founder `json:"founder"`
	Startup models.Startup `json:"startup"`
	DraftID string         `json:"draft_id,omitempty"`
}

type OutreachFilter struct {
	ProfileID string // required: public id of the owning profile
	Status    string // optional
	Limit     int
	Cursor    string
}

type OutreachItem struct {
	ID          string    `json:"id"`
	DraftID     string    `json:"draft_id"`
	MatchID     string    `json:"match_id"`
	Status      string    `json:"status"`
	Notes       string    `json:"notes"`
	FounderName string    `json:"founder_name"`
	StartupName string    `json:"startup_name"`
	Subject     string    `json:"subject"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type OutreachDetail struct {
	OutreachItem
	Events []models.OutreachEvent `json:"events"`
}

// ---- cursors ----

func encodeCursor(parts ...string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, "|")))
}

func decodeCursor(c string, n int) ([]string, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return nil, ErrBadCursor
	}
	parts := strings.Split(string(b), "|")
	if len(parts) != n {
		return nil, ErrBadCursor
	}
	return parts, nil
}

func idCursor(id int64) string { return encodeCursor(strconv.FormatInt(id, 10)) }

func parseIDCursor(c string) (int64, error) {
	if c == "" {
		return 0, nil
	}
	p, err := decodeCursor(c, 1)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(p[0], 10, 64)
	if err != nil || id < 0 {
		return 0, fmt.Errorf("%w: id", ErrBadCursor)
	}
	return id, nil
}

// escapeLike escapes %, _ and \ for use with LIKE ... ESCAPE '\'.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}
