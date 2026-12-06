//go:build !nodriver

package store

import (
	"context"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/luwucifer/proofr-outreach/api-go/internal/db"
	"github.com/luwucifer/proofr-outreach/api-go/internal/models"
)

// These tests need the SQLite driver: run `go get modernc.org/sqlite` first.
// scripts/check_queries.py covers the same SQL without Go.

func newStore(t *testing.T) (*SQL, context.Context) {
	t.Helper()
	ctx := context.Background()
	d, err := db.Open(ctx, db.DriverName, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := db.Migrate(ctx, d); err != nil {
		t.Fatal(err)
	}
	return NewSQL(d), ctx
}

func TestProfileLifecycle(t *testing.T) {
	s, ctx := newStore(t)
	p, err := s.CreateProfile(ctx, models.ProfileFacts{Name: "K", College: "IIIT"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.PublicID) != 32 || p.ConfirmedAt != nil || p.Facts.Skills == nil {
		t.Fatalf("bad profile: %+v", p)
	}
	if p, err = s.ConfirmProfile(ctx, p.PublicID); err != nil || p.ConfirmedAt == nil {
		t.Fatalf("confirm: %v %+v", err, p)
	}
	p, err = s.UpdateProfileFacts(ctx, p.PublicID, models.ProfileFacts{Name: "K2", College: "IIIT"})
	if err != nil || p.ConfirmedAt != nil || p.Facts.Name != "K2" {
		t.Fatalf("update should clear confirmation: %v %+v", err, p)
	}
	if err := s.DeleteProfile(ctx, p.PublicID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetProfile(ctx, p.PublicID); err != ErrNotFound {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := s.DeleteProfile(ctx, p.PublicID); err != ErrNotFound {
		t.Fatalf("second delete: want ErrNotFound, got %v", err)
	}
}

func TestStartupPagingAndStats(t *testing.T) {
	s, ctx := newStore(t)
	for _, n := range []string{"a", "b", "c"} {
		if _, err := s.db.ExecContext(ctx, `INSERT INTO startups(name, domain, sector) VALUES (?1, ?1 || '.com', 'AI')`, n); err != nil {
			t.Fatal(err)
		}
	}
	page1, next, err := s.ListStartups(ctx, StartupFilter{Limit: 2})
	if err != nil || len(page1) != 2 || next == "" {
		t.Fatalf("page1: %v %d %q", err, len(page1), next)
	}
	page2, next, err := s.ListStartups(ctx, StartupFilter{Limit: 2, Cursor: next})
	if err != nil || len(page2) != 1 || next != "" {
		t.Fatalf("page2: %v %d %q", err, len(page2), next)
	}
	if _, _, err := s.ListStartups(ctx, StartupFilter{Limit: 2, Cursor: "!!"}); err != ErrBadCursor {
		t.Fatalf("want ErrBadCursor, got %v", err)
	}
	st, err := s.Stats(ctx)
	if err != nil || st.Startups != 3 || st.StartupsBySector["AI"] != 3 || st.FoundersByEmailStatus["verified"] != 0 {
		t.Fatalf("stats: %v %+v", err, st)
	}
}

func TestOutreachUpdateAppendsEvent(t *testing.T) {
	s, ctx := newStore(t)
	p, _ := s.CreateProfile(ctx, models.ProfileFacts{Name: "K", College: "IIIT"})
	for _, q := range []string{
		`INSERT INTO startups(name, domain) VALUES ('A','a.com')`,
		`INSERT INTO founders(startup_id, name) VALUES (1,'F')`,
		`INSERT INTO matches(profile_id, founder_id, score) VALUES (1,1,1)`,
		`INSERT INTO drafts(match_id, subject) VALUES (1,'hi')`,
		`INSERT INTO outreach(draft_id) VALUES (1)`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	items, _, err := s.ListOutreach(ctx, OutreachFilter{ProfileID: p.PublicID, Limit: 10})
	if err != nil || len(items) != 1 {
		t.Fatalf("list: %v %d", err, len(items))
	}
	status, notes := "replied", "they answered"
	d, err := s.UpdateOutreach(ctx, items[0].ID, &status, &notes)
	if err != nil || d.Status != "replied" || d.Notes != notes || len(d.Events) != 1 {
		t.Fatalf("update: %v %+v", err, d)
	}
	d, err = s.UpdateOutreach(ctx, items[0].ID, nil, &notes)
	if err != nil || len(d.Events) != 1 {
		t.Fatalf("notes-only must not add an event: %v %+v", err, d)
	}
	other, _ := s.CreateProfile(ctx, models.ProfileFacts{Name: "Z", College: "X"})
	items, _, _ = s.ListOutreach(ctx, OutreachFilter{ProfileID: other.PublicID, Limit: 10})
	if len(items) != 0 {
		t.Fatal("another profile's outreach must not be visible")
	}
}
