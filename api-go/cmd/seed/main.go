// api-go/cmd/seed/main.go
package main

import (
	"context"
	"encoding/csv"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
	_ "modernc.org/sqlite"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	dbPath := getenv("DB_PATH", "data/outreach.db")
	seedDir := getenv("SEED_DIR", "data/seed")

	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		log.Error("mkdir failed", "err", err)
		os.Exit(1)
	}

	d, err := db.Open(context.Background(), db.DriverName, dbPath)
	if err != nil {
		log.Error("db open", "err", err)
		os.Exit(1)
	}
	defer d.Close()
	if err := db.Migrate(context.Background(), d); err != nil {
		log.Error("migrate", "err", err)
		os.Exit(1)
	}

	startups := readCSV(filepath.Join(seedDir, "startups.csv"))
	founders := readCSV(filepath.Join(seedDir, "founders.csv"))

	tx, _ := d.BeginTx(context.Background(), nil)
	defer tx.Rollback()

	tx.Exec("DELETE FROM startups") // Cascades to founders, matches, etc.

	startupIDs := make(map[string]int64)
	for _, row := range startups {
		domain := normDomain(row["domain"])
		if domain == "" {
			continue
		}
		tech := row["tech_stack"]
		if tech == "" {
			tech = "[]"
		}

		res, err := tx.Exec(`INSERT INTO startups(name, domain, source_url, tech_stack) VALUES (?,?,?,?)`,
			row["name"], domain, row["source_url"], tech)
		if err != nil {
			log.Warn("startup insert failed", "domain", domain, "err", err)
			continue
		}
		id, _ := res.LastInsertId()
		startupIDs[domain] = id
	}

	count := 0
	for _, row := range founders {
		domain := normDomain(row["startup_domain"])
		sid, ok := startupIDs[domain]
		if !ok {
			continue
		}

		past := row["past_companies"]
		if past == "" {
			past = "[]"
		}
		exp := row["experience"]
		if exp == "" {
			exp = "[]"
		}
		intr := row["interests"]
		if intr == "" {
			intr = "[]"
		}
		srcs := row["source_urls"]
		if srcs == "" {
			srcs = "{}"
		}

		conf := 0.0
		if c := row["email_confidence"]; c != "" {
			conf, _ = strconv.ParseFloat(c, 64)
		}
		status := row["email_status"]
		if status == "" {
			status = models.EmailUnknown
		}

		_, err := tx.Exec(`INSERT INTO founders(startup_id, name, role, college, past_companies, experience, city, interests, bio, profile_url, email, email_status, email_confidence, source_urls) 
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			sid, row["name"], row["role"], row["college"], past, exp, row["city"], intr, row["bio"], row["profile_url"], row["email"], status, conf, srcs)
		if err == nil {
			count++
		}
	}

	tx.Commit()
	log.Info("seeded", "startups", len(startupIDs), "founders", count)
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func normDomain(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "www.")
	return strings.TrimSuffix(s, "/")
}
func readCSV(path string) []map[string]string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	rows, _ := r.ReadAll()
	if len(rows) == 0 {
		return nil
	}
	header := rows[0]
	var out []map[string]string
	for _, row := range rows[1:] {
		m := make(map[string]string)
		for i, h := range header {
			if i < len(row) {
				m[h] = strings.TrimSpace(row[i])
			}
		}
		out = append(out, m)
	}
	return out
}
