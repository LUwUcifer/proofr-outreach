// Package models holds plain data types that mirror the SQLite schema.
// JSON columns are ordinary Go fields; see package db (jsoncol.go) for
// converting them to and from their TEXT representation.
package models

import "time"

// Email verification states stored in founders.email_status.
const (
	EmailVerified = "verified"
	EmailRisky    = "risky"
	EmailCatchAll = "catch_all"
	EmailInvalid  = "invalid"
	EmailUnknown  = "unknown"
)

// Outreach states stored in outreach.status.
const (
	StatusDrafted  = "drafted"
	StatusTestSent = "test_sent"
	StatusReplied  = "replied"
	StatusFollowUp = "follow_up"
	StatusClosed   = "closed"
)

// Outcomes of one SMTP probe, stored in email_candidates.smtp_result.
const (
	SMTPNotChecked = "not_checked"
	SMTPAccepted   = "accepted"
	SMTPRejected   = "rejected"
	SMTPBlocked    = "blocked"
	SMTPTimeout    = "timeout"
)

// Validator issue severities.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Draft generators stored in drafts.generator.
const (
	GeneratorTemplate = "template"
	GeneratorLLM      = "llm"
)

// Hook is one shared fact between the user and a founder, e.g. same college.
type Hook struct {
	Kind   string  `json:"kind"`  // college | city | employer | stack | interest | semantic
	Label  string  `json:"label"` // human-readable, shown in the UI
	Weight float64 `json:"weight"`
	// Evidence ties the hook back to stored facts so drafts can be validated.
	UserFact    string `json:"user_fact"`
	FounderFact string `json:"founder_fact"`
}

// ValidatorIssue is one flagged claim in a draft.
type ValidatorIssue struct {
	Severity string `json:"severity"` // error | warning; only errors block test-send
	Claim    string `json:"claim"`
	Message  string `json:"message"`
}

// ValidatorReport is stored in drafts.validator_report.
type ValidatorReport struct {
	OK     bool             `json:"ok"`
	Issues []ValidatorIssue `json:"issues,omitempty"`
}

type Startup struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Domain      string    `json:"domain"`
	Sector      string    `json:"sector"`
	Stage       string    `json:"stage"`
	City        string    `json:"city"`
	OneLiner    string    `json:"one_liner"`
	WhyPicked   string    `json:"why_picked"`
	TechStack   []string  `json:"tech_stack"`
	FoundedYear *int      `json:"founded_year,omitempty"`
	TeamSize    string    `json:"team_size"`
	CareersURL  string    `json:"careers_url"`
	SourceURL   string    `json:"source_url"`
	Embedding   []byte    `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
}

type Founder struct {
	ID              int64             `json:"id"`
	StartupID       int64             `json:"startup_id"`
	Name            string            `json:"name"`
	Role            string            `json:"role"`
	College         string            `json:"college"`
	PastCompanies   []string          `json:"past_companies"`
	Experience      []Experience      `json:"experience"`
	City            string            `json:"city"`
	Interests       []string          `json:"interests"`
	Bio             string            `json:"bio"`
	ProfileURL      string            `json:"profile_url"`
	Email           string            `json:"email"`
	EmailStatus     string            `json:"email_status"`
	EmailConfidence float64           `json:"email_confidence"`
	EmailCheckedAt  *time.Time        `json:"email_checked_at,omitempty"`
	SourceURLs      map[string]string `json:"source_urls"`
	Embedding       []byte            `json:"-"`
	CreatedAt       time.Time         `json:"created_at"`
}

// ProfileFacts is the structured data extracted from a CV or typed in.
type ProfileFacts struct {
	Name         string    `json:"name"`
	College      string    `json:"college"`
	Degree       string    `json:"degree"`
	GradYear     int       `json:"grad_year,omitempty"`
	City         string    `json:"city,omitempty"`
	Skills       []string  `json:"skills"`
	Companies    []string  `json:"companies"`
	Projects     []Project `json:"projects"`
	Positions    []string  `json:"positions"`
	Interests    []string  `json:"interests"`
	Achievements []string  `json:"achievements"`
}

type Project struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Tech         []string `json:"tech,omitempty"`
	Achievements []string `json:"achievements,omitempty"`
}

type Profile struct {
	ID          int64        `json:"-"`
	PublicID    string       `json:"id"`
	RawText     string       `json:"-"`
	Facts       ProfileFacts `json:"facts"`
	Embedding   []byte       `json:"-"`
	ConfirmedAt *time.Time   `json:"confirmed_at,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

type Match struct {
	ID         int64     `json:"-"`
	PublicID   string    `json:"id"`
	ProfileID  int64     `json:"-"`
	FounderID  int64     `json:"founder_id"`
	Rank       int       `json:"rank"`
	Score      float64   `json:"score"`
	RuleScore  float64   `json:"rule_score"`
	EmbedScore float64   `json:"embed_score"`
	Hooks      []Hook    `json:"hooks"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"created_at"`
}

type Draft struct {
	ID                   int64           `json:"-"`
	PublicID             string          `json:"id"`
	MatchID              int64           `json:"-"`
	Subject              string          `json:"subject"`
	Body                 string          `json:"body"`
	EditedBody           string          `json:"edited_body"`
	FallbackReason       *string         `json:"fallback_reason,omitempty"`
	Generator            string          `json:"generator"`
	ValidatorReport      ValidatorReport `json:"validator_report"`
	FeaturedProjectIndex int             `json:"featured_project_index"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

type Outreach struct {
	ID        int64     `json:"-"`
	PublicID  string    `json:"id"`
	DraftID   int64     `json:"-"`
	Status    string    `json:"status"`
	Notes     string    `json:"notes"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Experience is one entry on a founder's profile view.
type Experience struct {
	Company string `json:"company"`
	Role    string `json:"role"`
	Years   string `json:"years"`
}

// OutreachEvent records one status change for the tracker timeline.
type OutreachEvent struct {
	ID         int64     `json:"id"`
	OutreachID int64     `json:"-"`
	Status     string    `json:"status"`
	Note       string    `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

// EmailCandidate is one address tried for a founder, with the evidence.
type EmailCandidate struct {
	ID         int64      `json:"id"`
	FounderID  int64      `json:"founder_id"`
	Address    string     `json:"address"`
	Pattern    string     `json:"pattern"`
	MXOK       bool       `json:"mx_ok"`
	CatchAll   bool       `json:"catch_all"`
	SMTPResult string     `json:"smtp_result"`
	SMTPDetail string     `json:"smtp_detail"`
	Status     string     `json:"status"`
	CheckedAt  *time.Time `json:"checked_at,omitempty"`
}

// Source is one page used to build the database.
type Source struct {
	ID            int64      `json:"id"`
	URL           string     `json:"url"`
	Kind          string     `json:"kind"`
	RobotsAllowed bool       `json:"robots_allowed"`
	FetchedAt     *time.Time `json:"fetched_at,omitempty"`
	Note          string     `json:"note"`
}

// ManualStatuses are the outreach states a user may set through PATCH.
// drafted and test_sent are set by the system only.
var ManualStatuses = map[string]bool{
	StatusReplied:  true,
	StatusFollowUp: true,
	StatusClosed:   true,
}
