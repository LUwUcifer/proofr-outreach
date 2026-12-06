// Command seed loads CSVs from SEED_DIR into the SQLite database at DB_PATH.
//
// Inside the container (make seed):
//
//	docker compose exec -T api /app/seed
//
// On the host:
//
//	SEED_DIR=../data/seed go run ./cmd/seed
//
// Startup wipes the startups table (cascades to founders, matches, drafts,
// outreach). Seeding is therefore idempotent: same CSVs, same DB state.
package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	_ "modernc.org/sqlite"
)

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

	startups, err := readCSV(filepath.Join(seedDir, "startups.csv"))
	if err != nil {
		return fmt.Errorf("startups.csv: %w", err)
	}
	founders, err := readCSV(filepath.Join(seedDir, "founders.csv"))
	if err != nil {
		return fmt.Errorf("founders.csv: %w", err)
	}
	sources, err := readCSV(filepath.Join(seedDir, "sources.csv"))
	if err != nil {
		return fmt.Errorf("sources.csv: %w", err)
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Full reset: startups cascades to founders -> matches -> drafts -> outreach.
	if _, err := tx.ExecContext(ctx, `DELETE FROM startups`); err != nil {
		return fmt.Errorf("reset startups: %w", err)
	}

	if err := insertSources(ctx, tx, sources); err != nil {
		return err
	}
	startupIDs, err := insertStartups(ctx, tx, startups)
	if err != nil {
		return err
	}
	if err := insertFounders(ctx, tx, founders, startupIDs); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	log.Info("seeded", "startups", len(startups), "founders", len(founders), "sources", len(sources))
	return nil
}

func getenv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// readCSV returns rows as map[header]value. Fails if the file has no rows.
func readCSV(path string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1 // allow ragged rows; we validate headers manually
	r.LazyQuotes = true

	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("empty file")
	}
	header := rows[0]
	out := make([]map[string]string, 0, len(rows)-1)
	for i, row := range rows[1:] {
		if len(row) != len(header) {
			return nil, fmt.Errorf("row %d: expected %d fields, got %d", i+2, len(header), len(row))
		}
		m := make(map[string]string, len(header))
		for j, h := range header {
			m[strings.TrimSpace(h)] = strings.TrimSpace(row[j])
		}
		out = append(out, m)
	}
	return out, nil
}

func insertSources(ctx context.Context, tx *sql.Tx, rows []map[string]string) error {
	stmt := `INSERT OR REPLACE INTO sources(url, kind, robots_allowed, fetched_at, note)
	         VALUES (?1, ?2, ?3, ?4, ?5)`
	now := time.Now().UTC().Format(time.RFC3339)
	for _, r := range rows {
		allowed := 0
		if r["robots_allowed"] == "1" || strings.EqualFold(r["robots_allowed"], "true") {
			allowed = 1
		}
		if _, err := tx.ExecContext(ctx, stmt, r["url"], r["kind"], allowed, now, r["note"]); err != nil {
			return fmt.Errorf("source %q: %w", r["url"], err)
		}
	}
	return nil
}

func insertStartups(ctx context.Context, tx *sql.Tx, rows []map[string]string) (map[string]int64, error) {
	stmt := `INSERT INTO startups(name, domain, sector, stage, city, one_liner, why_picked,
	         tech_stack, founded_year, team_size, careers_url, source_url)
	         VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,?12)`
	ids := make(map[string]int64, len(rows))
	for _, r := range rows {
		tech := r["tech_stack"]
		if tech == "" {
			tech = "[]"
		} else if !json.Valid([]byte(tech)) {
			return nil, fmt.Errorf("startup %q: tech_stack is not valid JSON: %s", r["domain"], tech)
		}
		var year any
		if r["founded_year"] != "" {
			year = r["founded_year"]
		}
		res, err := tx.ExecContext(ctx, stmt,
			r["name"], r["domain"], r["sector"], r["stage"], r["city"], r["one_liner"],
			r["why_picked"], tech, year, r["team_size"], r["careers_url"], r["source_url"])
		if err != nil {
			return nil, fmt.Errorf("startup %q: %w", r["domain"], err)
		}
		id, _ := res.LastInsertId()
		ids[r["domain"]] = id
	}
	return ids, nil
}

func insertFounders(ctx context.Context, tx *sql.Tx, rows []map[string]string, startups map[string]int64) error {
	stmt := `INSERT INTO founders(startup_id, name, role, college, past_companies, experience,
	         city, interests, bio, profile_url, email, email_status, source_urls)
	         VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,?10,?11,'unknown',?12)`
	for _, r := range rows {
		sid, ok := startups[r["startup_domain"]]
		if !ok {
			return fmt.Errorf("founder %q: unknown startup_domain %q", r["name"], r["startup_domain"])
		}
		past, exp, interests, srcs := r["past_companies"], r["experience"], r["interests"], r["source_urls"]
		if past == "" {
			past = "[]"
		}
		if exp == "" {
			exp = "[]"
		}
		if interests == "" {
			interests = "[]"
		}
		if srcs == "" {
			srcs = "{}"
		}
		for _, j := range []string{past, exp, interests, srcs} {
			if !json.Valid([]byte(j)) {
				return fmt.Errorf("founder %q: invalid JSON column %q", r["name"], j)
			}
		}
		if _, err := tx.ExecContext(ctx, stmt, sid, r["name"], r["role"], r["college"],
			past, exp, r["city"], interests, r["bio"], r["profile_url"], r["email"], srcs); err != nil {
			return fmt.Errorf("founder %q: %w", r["name"], err)
		}
	}
	return nil
}
