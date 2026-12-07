// Command seed loads CSVs from SEED_DIR into the SQLite database at DB_PATH.
//
// Inside the container (make seed):
//
//	docker compose exec -T api /app/seed
//
// On the host (from api-go/):
//
//	SEED_DIR=../data/seed go run ./cmd/seed
//
// The CSVs are the source of truth. Each run deletes every startup, founder
// and source row (cascading to email candidates, matches, drafts and outreach
// for those founders) and reloads them in one transaction, so the same CSVs
// always give the same database, and a bad row leaves the old data untouched.
//
// Files in SEED_DIR (columns marked * are required):
//
//	startups.csv         *name *domain sector stage city one_liner why_picked
//	                     tech_stack(JSON list) founded_year team_size careers_url source_url
//	founders.csv         *name *startup_domain role college past_companies(JSON list)
//	                     experience(JSON list of {company,role,years}) city interests(JSON list)
//	                     bio profile_url email email_status email_confidence email_checked_at
//	                     source_urls(JSON object field->url)
//	sources.csv          (optional) *url *kind *robots_allowed(0/1) fetched_at note
//	email_candidates.csv (optional) *startup_domain *founder_name *address pattern mx_ok
//	                     catch_all smtp_result smtp_detail status checked_at
//
// Export the email prober's results to founders.csv (email_status,
// email_confidence, email_checked_at) and email_candidates.csv, and a re-seed
// keeps them instead of resetting every founder to "unknown".
package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

var emailStatuses = map[string]bool{
	models.EmailVerified: true, models.EmailRisky: true, models.EmailCatchAll: true,
	models.EmailInvalid: true, models.EmailUnknown: true,
}

var smtpResults = map[string]bool{
	models.SMTPNotChecked: true, models.SMTPAccepted: true, models.SMTPRejected: true,
	models.SMTPBlocked: true, models.SMTPTimeout: true,
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("seed failed", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	dbPath := getenv("DB_PATH", "data/outreach.db")
	seedDir := getenv("SEED_DIR", "data/seed")

	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	d, err := db.Open(ctx, db.DriverName, dbPath)
	if err != nil {
		return err
	}
	defer d.Close()
	if err := db.Migrate(ctx, d); err != nil {
		return err
	}

	startups, err := readTable(seedDir, "startups.csv")
	if err != nil {
		return err
	}
	if len(startups.rows) == 0 {
		return errors.New("startups.csv has no data rows")
	}
	founders, err := readTable(seedDir, "founders.csv")
	if err != nil {
		return err
	}
	sources, haveSources, err := readOptional(seedDir, "sources.csv")
	if err != nil {
		return err
	}
	if !haveSources {
		log.Warn("sources.csv not found; the sources audit log will be empty")
	}
	candidates, haveCandidates, err := readOptional(seedDir, "email_candidates.csv")
	if err != nil {
		return err
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Seeding replaces the dataset, so matches against the old founders go too.
	var lostMatches int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM matches`).Scan(&lostMatches); err != nil {
		return err
	}
	for _, q := range []string{`DELETE FROM startups`, `DELETE FROM sources`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("reset: %w", err)
		}
	}

	if haveSources {
		if err := insertSources(ctx, tx, sources); err != nil {
			return err
		}
	}
	startupIDs, err := insertStartups(ctx, tx, startups)
	if err != nil {
		return err
	}
	founderIDs, err := insertFounders(ctx, tx, founders, startupIDs)
	if err != nil {
		return err
	}
	if haveCandidates {
		if err := insertCandidates(ctx, tx, candidates, founderIDs); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	log.Info("seeded",
		"startups", len(startups.rows), "founders", len(founders.rows),
		"sources", len(sources.rows), "email_candidates", len(candidates.rows),
		"matches_removed", lostMatches)
	return nil
}

func getenv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// ---- CSV reading ----

type row struct {
	num int // 1-based row number in the file; the header is row 1
	m   map[string]string
}

func (r row) get(col string) string { return r.m[col] }

type table struct {
	name   string
	header map[string]bool
	rows   []row
}

// need fails when a required column is absent from the header.
func (t table) need(cols ...string) error {
	var missing []string
	for _, c := range cols {
		if !t.header[c] {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s: missing column(s): %s", t.name, strings.Join(missing, ", "))
	}
	return nil
}

func (t table) errf(r row, format string, a ...any) error {
	return fmt.Errorf("%s row %d: %s", t.name, r.num, fmt.Sprintf(format, a...))
}

// readTable reads dir/name. The error wraps fs.ErrNotExist when the file is absent.
func readTable(dir, name string) (table, error) {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return table{}, err
	}
	defer f.Close()

	cr := csv.NewReader(f)
	cr.FieldsPerRecord = -1 // ragged rows are reported below with their row number
	cr.LazyQuotes = true
	recs, err := cr.ReadAll()
	if err != nil {
		return table{}, fmt.Errorf("%s: %w", name, err)
	}
	if len(recs) == 0 {
		return table{}, fmt.Errorf("%s: empty file", name)
	}

	header := recs[0]
	header[0] = strings.TrimPrefix(header[0], "\ufeff") // Excel writes a UTF-8 BOM
	t := table{name: name, header: make(map[string]bool, len(header))}
	for i := range header {
		header[i] = strings.TrimSpace(header[i])
		t.header[header[i]] = true
	}
	for i, rec := range recs[1:] {
		if len(rec) != len(header) {
			return table{}, fmt.Errorf("%s row %d: expected %d fields, got %d",
				name, i+2, len(header), len(rec))
		}
		m := make(map[string]string, len(header))
		for j, h := range header {
			m[h] = strings.TrimSpace(rec[j])
		}
		t.rows = append(t.rows, row{num: i + 2, m: m})
	}
	return t, nil
}

func readOptional(dir, name string) (table, bool, error) {
	t, err := readTable(dir, name)
	if errors.Is(err, fs.ErrNotExist) {
		return table{}, false, nil
	}
	if err != nil {
		return table{}, false, err
	}
	return t, true, nil
}

// ---- value helpers ----

// normDomain lowercases and strips scheme, www, path and trailing dot, so
// "HTTPS://www.Acme.com/about" and "acme.com" are the same startup.
func normDomain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "www.")
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(s, ".")
}

func validDomain(d string) bool {
	return strings.Contains(d, ".") && !strings.ContainsAny(d, " \t\r\n@")
}

// jsonCol checks that raw (empty means def) decodes into T, the Go type the
// API scans the column into, and returns its compact re-encoding. json.Valid
// alone would accept an object where a list is expected, and the API would
// then fail on every read of that row.
func jsonCol[T any](raw, def string) (string, error) {
	if raw == "" {
		raw = def
	}
	var v T
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return "", err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "", errors.New("unexpected data after the JSON value")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if string(b) == "null" {
		return def, nil
	}
	return string(b), nil
}

// normTime accepts RFC 3339 or YYYY-MM-DD and returns UTC RFC 3339, the
// format the store parses.
func normTime(s string) (string, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC().Format(time.RFC3339), nil
		}
	}
	return "", fmt.Errorf("%q is not RFC 3339 or YYYY-MM-DD", s)
}

func bit(t table, r row, col string) (int, error) {
	switch strings.ToLower(r.get(col)) {
	case "", "0", "false":
		return 0, nil
	case "1", "true":
		return 1, nil
	}
	return 0, t.errf(r, "%s must be 0, 1, true or false", col)
}

func founderKey(domain, name string) string {
	return domain + "\x00" + strings.ToLower(strings.TrimSpace(name))
}

// ---- inserts ----

func insertSources(ctx context.Context, tx *sql.Tx, t table) error {
	if err := t.need("url", "kind", "robots_allowed"); err != nil {
		return err
	}
	const q = `INSERT INTO sources(url, kind, robots_allowed, fetched_at, note)
	           VALUES (?1, ?2, ?3, ?4, ?5)`
	now := time.Now().UTC().Format(time.RFC3339)
	for _, r := range t.rows {
		if r.get("url") == "" {
			return t.errf(r, "url is required")
		}
		// Explicit on purpose: an empty value would hide that robots.txt was never checked.
		var allowed int
		switch strings.ToLower(r.get("robots_allowed")) {
		case "1", "true":
			allowed = 1
		case "0", "false":
			allowed = 0
		default:
			return t.errf(r, "robots_allowed must be 0, 1, true or false")
		}
		fetched := now
		if s := r.get("fetched_at"); s != "" {
			var err error
			if fetched, err = normTime(s); err != nil {
				return t.errf(r, "fetched_at: %v", err)
			}
		}
		if _, err := tx.ExecContext(ctx, q, r.get("url"), r.get("kind"), allowed, fetched, r.get("note")); err != nil {
			return t.errf(r, "insert: %v", err)
		}
	}
	return nil
}

func insertStartups(ctx context.Context, tx *sql.Tx, t table) (map[string]int64, error) {
	if err := t.need("name", "domain"); err != nil {
		return nil, err
	}
	const q = `INSERT INTO startups(name, domain, sector, stage, city, one_liner, why_picked,
	           tech_stack, founded_year, team_size, careers_url, source_url)
	           VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12)`
	ids := make(map[string]int64, len(t.rows))
	firstSeen := map[string]int{}
	maxYear := time.Now().Year() + 1
	for _, r := range t.rows {
		if r.get("name") == "" {
			return nil, t.errf(r, "name is required")
		}
		domain := normDomain(r.get("domain"))
		if !validDomain(domain) {
			return nil, t.errf(r, "domain %q is not a valid domain", r.get("domain"))
		}
		if prev, dup := firstSeen[domain]; dup {
			return nil, t.errf(r, "duplicate domain %q (first on row %d)", domain, prev)
		}
		firstSeen[domain] = r.num

		tech, err := jsonCol[[]string](r.get("tech_stack"), "[]")
		if err != nil {
			return nil, t.errf(r, "tech_stack: %v", err)
		}
		var year any
		if y := r.get("founded_year"); y != "" {
			n, err := strconv.Atoi(y)
			if err != nil || n < 1900 || n > maxYear {
				return nil, t.errf(r, "founded_year %q must be a year between 1900 and %d", y, maxYear)
			}
			year = n
		}
		res, err := tx.ExecContext(ctx, q,
			r.get("name"), domain, r.get("sector"), r.get("stage"), r.get("city"),
			r.get("one_liner"), r.get("why_picked"), tech, year, r.get("team_size"),
			r.get("careers_url"), r.get("source_url"))
		if err != nil {
			return nil, t.errf(r, "insert: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		ids[domain] = id
	}
	return ids, nil
}

func insertFounders(ctx context.Context, tx *sql.Tx, t table, startups map[string]int64) (map[string]int64, error) {
	if err := t.need("name", "startup_domain"); err != nil {
		return nil, err
	}
	const q = `INSERT INTO founders(startup_id, name, role, college, past_companies, experience,
	           city, interests, bio, profile_url, email, email_status, email_confidence,
	           email_checked_at, source_urls)
	           VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12,?13,?14,?15)`
	ids := make(map[string]int64, len(t.rows))
	firstSeen := map[string]int{}
	for _, r := range t.rows {
		if r.get("name") == "" {
			return nil, t.errf(r, "name is required")
		}
		domain := normDomain(r.get("startup_domain"))
		sid, ok := startups[domain]
		if !ok {
			return nil, t.errf(r, "unknown startup_domain %q (not in startups.csv)", r.get("startup_domain"))
		}
		key := founderKey(domain, r.get("name"))
		if prev, dup := firstSeen[key]; dup {
			return nil, t.errf(r, "duplicate founder %q at %q (first on row %d)", r.get("name"), domain, prev)
		}
		firstSeen[key] = r.num

		past, err := jsonCol[[]string](r.get("past_companies"), "[]")
		if err != nil {
			return nil, t.errf(r, "past_companies: %v", err)
		}
		exp, err := jsonCol[[]models.Experience](r.get("experience"), "[]")
		if err != nil {
			return nil, t.errf(r, "experience: %v", err)
		}
		interests, err := jsonCol[[]string](r.get("interests"), "[]")
		if err != nil {
			return nil, t.errf(r, "interests: %v", err)
		}
		srcs, err := jsonCol[map[string]string](r.get("source_urls"), "{}")
		if err != nil {
			return nil, t.errf(r, "source_urls: %v", err)
		}

		email := strings.ToLower(r.get("email"))
		if email != "" && (strings.Count(email, "@") != 1 || strings.ContainsAny(email, " \t")) {
			return nil, t.errf(r, "email %q is not an address", r.get("email"))
		}
		status := r.get("email_status")
		if status == "" {
			status = models.EmailUnknown
		}
		if !emailStatuses[status] {
			return nil, t.errf(r, "email_status %q is not one of verified, risky, catch_all, invalid, unknown", status)
		}
		if status != models.EmailUnknown && email == "" {
			return nil, t.errf(r, "email_status %s needs an email", status)
		}
		conf := 0.0
		if c := r.get("email_confidence"); c != "" {
			var err error
			if conf, err = strconv.ParseFloat(c, 64); err != nil || conf < 0 || conf > 1 {
				return nil, t.errf(r, "email_confidence must be between 0 and 1, got %q", c)
			}
		}
		var checked any
		if s := r.get("email_checked_at"); s != "" {
			ts, err := normTime(s)
			if err != nil {
				return nil, t.errf(r, "email_checked_at: %v", err)
			}
			checked = ts
		}

		res, err := tx.ExecContext(ctx, q, sid, r.get("name"), r.get("role"), r.get("college"),
			past, exp, r.get("city"), interests, r.get("bio"), r.get("profile_url"),
			email, status, conf, checked, srcs)
		if err != nil {
			return nil, t.errf(r, "insert: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		ids[key] = id
	}
	return ids, nil
}

func insertCandidates(ctx context.Context, tx *sql.Tx, t table, founders map[string]int64) error {
	if err := t.need("startup_domain", "founder_name", "address"); err != nil {
		return err
	}
	const q = `INSERT INTO email_candidates(founder_id, address, pattern, mx_ok, catch_all,
	           smtp_result, smtp_detail, status, checked_at)
	           VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9)`
	for _, r := range t.rows {
		fid, ok := founders[founderKey(normDomain(r.get("startup_domain")), r.get("founder_name"))]
		if !ok {
			return t.errf(r, "unknown founder %q at %q (not in founders.csv)",
				r.get("founder_name"), r.get("startup_domain"))
		}
		addr := strings.ToLower(r.get("address"))
		if strings.Count(addr, "@") != 1 {
			return t.errf(r, "address %q is not an address", r.get("address"))
		}
		mx, err := bit(t, r, "mx_ok")
		if err != nil {
			return err
		}
		catchAll, err := bit(t, r, "catch_all")
		if err != nil {
			return err
		}
		smtp := r.get("smtp_result")
		if smtp == "" {
			smtp = models.SMTPNotChecked
		}
		if !smtpResults[smtp] {
			return t.errf(r, "smtp_result %q is not one of not_checked, accepted, rejected, blocked, timeout", smtp)
		}
		status := r.get("status")
		if status == "" {
			status = models.EmailUnknown
		}
		if !emailStatuses[status] {
			return t.errf(r, "status %q is not one of verified, risky, catch_all, invalid, unknown", status)
		}
		var checked any
		if s := r.get("checked_at"); s != "" {
			ts, err := normTime(s)
			if err != nil {
				return t.errf(r, "checked_at: %v", err)
			}
			checked = ts
		}
		if _, err := tx.ExecContext(ctx, q, fid, addr, r.get("pattern"), mx, catchAll,
			smtp, r.get("smtp_detail"), status, checked); err != nil {
			return t.errf(r, "insert: %v", err)
		}
	}
	return nil
}
