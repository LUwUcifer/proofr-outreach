package main

import (
	"database/sql"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The startups file starts with a UTF-8 BOM, as Excel writes it, and uses a
// messy domain, to cover both normalisations.
const goodStartups = "\ufeffname,domain,sector,city,founded_year,tech_stack\n" +
	"Alpha,HTTPS://www.Alpha.test/about,DevTools,Bengaluru,2021,\"[\"\"go\"\",\"\"react\"\"]\"\n" +
	"Beta,beta.test,Fintech,Mumbai,,\n"

const goodFounders = "name,startup_domain,role,college,email,email_status,email_confidence,email_checked_at\n" +
	"Asha Rao,alpha.test,CEO,IIT Bombay,Asha@Alpha.test,verified,0.9,2026-12-06\n" +
	"Ravi K,BETA.test,CTO,IIIT Hyderabad,,,,\n"

const goodSources = "url,kind,robots_allowed,fetched_at\n" +
	"https://alpha.test/about,company_site,1,2026-12-06\n"

const goodCandidates = "startup_domain,founder_name,address,pattern,mx_ok,catch_all,smtp_result,smtp_detail,status,checked_at\n" +
	"alpha.test,Asha Rao,Asha@alpha.test,first,1,0,accepted,250 OK,verified,2026-12-06T10:00:00Z\n"

func files(over map[string]string) map[string]string {
	m := map[string]string{
		"startups.csv": goodStartups,
		"founders.csv": goodFounders,
		"sources.csv":  goodSources,
	}
	for k, v := range over {
		m[k] = v
	}
	return m
}

func writeSeed(t *testing.T, fs map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range fs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func seed(t *testing.T, dbPath, dir string) error {
	t.Helper()
	t.Setenv("DB_PATH", dbPath)
	t.Setenv("SEED_DIR", dir)
	return run(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// one runs a single-value query against the seeded database file.
func one(t *testing.T, dbPath, q string, args ...any) string {
	t.Helper()
	d, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var s string
	if err := d.QueryRow(q, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return s
}

func TestSeedLoadsAndNormalises(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "outreach.db")
	if err := seed(t, dbPath, writeSeed(t, files(nil))); err != nil {
		t.Fatal(err)
	}
	checks := []struct{ name, query, want string }{
		{"startups", `SELECT COUNT(*) FROM startups`, "2"},
		{"domain normalised", `SELECT domain FROM startups WHERE name='Alpha'`, "alpha.test"},
		{"tech_stack re-encoded", `SELECT tech_stack FROM startups WHERE name='Alpha'`, `["go","react"]`},
		{"year", `SELECT founded_year FROM startups WHERE name='Alpha'`, "2021"},
		{"missing year is NULL", `SELECT COUNT(*) FROM startups WHERE name='Beta' AND founded_year IS NULL`, "1"},
		{"founder linked by normalised domain",
			`SELECT s.domain FROM founders f JOIN startups s ON s.id=f.startup_id WHERE f.name='Ravi K'`, "beta.test"},
		{"email lowercased", `SELECT email FROM founders WHERE name='Asha Rao'`, "asha@alpha.test"},
		{"verification kept", `SELECT email_status FROM founders WHERE name='Asha Rao'`, "verified"},
		{"confidence kept", `SELECT email_confidence FROM founders WHERE name='Asha Rao'`, "0.9"},
		{"checked_at normalised", `SELECT email_checked_at FROM founders WHERE name='Asha Rao'`, "2026-12-06T00:00:00Z"},
		{"default status", `SELECT email_status FROM founders WHERE name='Ravi K'`, "unknown"},
		{"sources", `SELECT COUNT(*) FROM sources WHERE robots_allowed=1`, "1"},
	}
	for _, c := range checks {
		if got := one(t, dbPath, c.query); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "outreach.db")
	dir := writeSeed(t, files(map[string]string{"email_candidates.csv": goodCandidates}))
	for i := 0; i < 2; i++ {
		if err := seed(t, dbPath, dir); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
		for table, want := range map[string]string{
			"startups": "2", "founders": "2", "sources": "1", "email_candidates": "1",
		} {
			if got := one(t, dbPath, `SELECT COUNT(*) FROM `+table); got != want {
				t.Fatalf("run %d: %s = %s, want %s", i+1, table, got, want)
			}
		}
	}
}

func TestSeedLoadsEmailCandidates(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "outreach.db")
	dir := writeSeed(t, files(map[string]string{"email_candidates.csv": goodCandidates}))
	if err := seed(t, dbPath, dir); err != nil {
		t.Fatal(err)
	}
	q := `SELECT smtp_result || '/' || status || '/' || mx_ok || '/' || address FROM email_candidates`
	if got := one(t, dbPath, q); got != "accepted/verified/1/asha@alpha.test" {
		t.Fatalf("candidate = %q", got)
	}
}

func TestSeedWithoutSourcesFileStillWorks(t *testing.T) {
	fs := files(nil)
	delete(fs, "sources.csv")
	dbPath := filepath.Join(t.TempDir(), "outreach.db")
	if err := seed(t, dbPath, writeSeed(t, fs)); err != nil {
		t.Fatal(err)
	}
	if got := one(t, dbPath, `SELECT COUNT(*) FROM sources`); got != "0" {
		t.Fatalf("sources = %s", got)
	}
}

// Each bad input must fail with a pointed message and leave the previously
// seeded data untouched (the whole reload is one transaction).
func TestSeedRejectsBadRowsAndKeepsOldData(t *testing.T) {
	cases := []struct {
		name string
		over map[string]string
		want string
	}{
		{"non-numeric year",
			map[string]string{"startups.csv": "name,domain,founded_year\nA,a.test,20x1\n"}, "founded_year"},
		{"year out of range",
			map[string]string{"startups.csv": "name,domain,founded_year\nA,a.test,1850\n"}, "founded_year"},
		{"tech_stack is an object, not a list",
			map[string]string{"startups.csv": "name,domain,tech_stack\nA,a.test,\"{}\"\n"}, "tech_stack"},
		{"duplicate domain after normalising",
			map[string]string{"startups.csv": "name,domain\nA,a.test\nB,HTTPS://A.test/x\n"}, "duplicate domain"},
		{"bad domain",
			map[string]string{"startups.csv": "name,domain\nA,localhost\n"}, "not a valid domain"},
		{"missing required column",
			map[string]string{"startups.csv": "name,sector\nA,AI\n"}, "missing column"},
		{"founder at unknown startup",
			map[string]string{"founders.csv": "name,startup_domain\nX,nope.test\n"}, "unknown startup_domain"},
		{"duplicate founder",
			map[string]string{"founders.csv": "name,startup_domain\nX,alpha.test\nx,alpha.test\n"}, "duplicate founder"},
		{"verified without an email",
			map[string]string{"founders.csv": "name,startup_domain,email_status\nX,alpha.test,verified\n"}, "needs an email"},
		{"unknown email_status",
			map[string]string{"founders.csv": "name,startup_domain,email,email_status\nX,alpha.test,x@a.test,great\n"}, "email_status"},
		{"confidence above 1",
			map[string]string{"founders.csv": "name,startup_domain,email,email_confidence\nX,alpha.test,x@a.test,1.5\n"}, "email_confidence"},
		{"experience with a typo'd key",
			map[string]string{"founders.csv": "name,startup_domain,experience\nX,alpha.test,\"[{\"\"company\"\":\"\"Z\"\",\"\"year\"\":\"\"1\"\"}]\"\n"}, "experience"},
		{"robots_allowed left blank",
			map[string]string{"sources.csv": "url,kind,robots_allowed\nhttps://a.test,company_site,\n"}, "robots_allowed"},
		{"candidate for an unknown founder",
			map[string]string{"email_candidates.csv": "startup_domain,founder_name,address\nalpha.test,Nobody,n@alpha.test\n"}, "unknown founder"},
		{"candidate with a bad smtp_result",
			map[string]string{"email_candidates.csv": "startup_domain,founder_name,address,smtp_result\nalpha.test,Asha Rao,a@alpha.test,maybe\n"}, "smtp_result"},
		{"ragged row",
			map[string]string{"startups.csv": "name,domain\nA\n"}, "expected 2 fields"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "outreach.db")
			if err := seed(t, dbPath, writeSeed(t, files(nil))); err != nil {
				t.Fatalf("good seed: %v", err)
			}
			err := seed(t, dbPath, writeSeed(t, files(c.over)))
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
			if got := one(t, dbPath, `SELECT COUNT(*) FROM startups`); got != "2" {
				t.Fatalf("old data lost after a failed seed: startups = %s", got)
			}
			if got := one(t, dbPath, `SELECT email_status FROM founders WHERE name='Asha Rao'`); got != "verified" {
				t.Fatalf("old verification lost: %s", got)
			}
		})
	}
}

func TestNormDomain(t *testing.T) {
	for in, want := range map[string]string{
		"Acme.com":                  "acme.com",
		"  HTTPS://www.Acme.com/x ": "acme.com",
		"http://acme.com?ref=1":     "acme.com",
		"acme.com.":                 "acme.com",
		"sub.acme.co.in/path#top":   "sub.acme.co.in",
	} {
		if got := normDomain(in); got != want {
			t.Errorf("normDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJSONColShapes(t *testing.T) {
	if got, err := jsonCol[[]string](`[ "a", "b" ]`, "[]"); err != nil || got != `["a","b"]` {
		t.Fatalf("list: %q %v", got, err)
	}
	if got, err := jsonCol[[]string]("", "[]"); err != nil || got != "[]" {
		t.Fatalf("empty uses default: %q %v", got, err)
	}
	if got, err := jsonCol[[]string]("null", "[]"); err != nil || got != "[]" {
		t.Fatalf("null becomes default: %q %v", got, err)
	}
	for _, bad := range []string{`{}`, `"x"`, `[1]`, `["a"] extra`, `["a"`} {
		if _, err := jsonCol[[]string](bad, "[]"); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
	if _, err := jsonCol[map[string]string](`["a"]`, "{}"); err == nil {
		t.Error("a list must not pass as an object")
	}
}
