package db

import (
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsOrderedAndEmbedded(t *testing.T) {
	migs, err := loadMigrations(migrationFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	if len(migs) == 0 || migs[0].version != 1 {
		t.Fatalf("expected 001 first, got %+v", migs)
	}
}

func TestLoadMigrationsSortsNumerically(t *testing.T) {
	fsys := fstest.MapFS{
		"m/010_b.sql": {Data: []byte("SELECT 1;")},
		"m/002_a.sql": {Data: []byte("SELECT 1;")},
	}
	migs, err := loadMigrations(fsys, "m")
	if err != nil {
		t.Fatal(err)
	}
	if migs[0].version != 2 || migs[1].version != 10 {
		t.Fatalf("bad order: %+v", migs)
	}
}

func TestLoadMigrationsRejectsBadNames(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"no prefix":  {"m/init.sql": {Data: []byte("x")}},
		"non-number": {"m/abc_init.sql": {Data: []byte("x")}},
		"duplicate":  {"m/001_a.sql": {Data: []byte("x")}, "m/001_b.sql": {Data: []byte("x")}},
	} {
		if _, err := loadMigrations(files, "m"); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestJSONColRoundTrip(t *testing.T) {
	in := map[string]string{"college": "https://example.com"}
	s, err := MarshalJSONCol(in)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := ScanJSONCol(s, &out); err != nil || out["college"] != in["college"] {
		t.Fatalf("round trip: %v %v", out, err)
	}
	// []byte input, as some drivers return
	var list []string
	if err := ScanJSONCol([]byte(`["a","b"]`), &list); err != nil || len(list) != 2 {
		t.Fatalf("bytes: %v %v", list, err)
	}
	// NULL leaves zero value; bad type errors
	var z []string
	if err := ScanJSONCol(nil, &z); err != nil || z != nil {
		t.Fatalf("nil: %v %v", z, err)
	}
	if err := ScanJSONCol(42, &z); err == nil {
		t.Fatal("expected error for int")
	}
}

func TestMarshalJSONColNilValues(t *testing.T) {
	// A nil slice must be stored as [] so it scans back into a slice.
	s, err := MarshalJSONCol([]string(nil))
	if err != nil || s != "[]" {
		t.Fatalf("nil slice: %q %v", s, err)
	}
	var list []string
	if err := ScanJSONCol(s, &list); err != nil {
		t.Fatalf("nil slice must scan back into a slice: %v", err)
	}
	// A nil map must be stored as {}.
	s, err = MarshalJSONCol(map[string]string(nil))
	if err != nil || s != "{}" {
		t.Fatalf("nil map: %q %v", s, err)
	}
	var m map[string]string
	if err := ScanJSONCol(s, &m); err != nil {
		t.Fatalf("nil map must scan back into a map: %v", err)
	}
}
