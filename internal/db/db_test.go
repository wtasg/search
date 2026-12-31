package db

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDBLifecycleAndSearch(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "search.db")
	database, err := New(dbPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer database.Close()

	now := time.Now().Truncate(time.Second)
	id1, err := database.UpsertFile(&FileRecord{
		Path:        "/repo/main.go",
		Name:        "main.go",
		Extension:   ".go",
		Size:        120,
		ModifiedAt:  now,
		ContentHash: "hash1",
	})
	if err != nil {
		t.Fatalf("UpsertFile 1: %v", err)
	}
	if err := database.UpdateFTSContent(id1, "/repo/main.go", "main.go", "hello world from go"); err != nil {
		t.Fatalf("UpdateFTSContent 1: %v", err)
	}

	id2, err := database.UpsertFile(&FileRecord{
		Path:        "/repo/notes.md",
		Name:        "notes.md",
		Extension:   ".md",
		Size:        80,
		ModifiedAt:  now,
		ContentHash: "hash2",
	})
	if err != nil {
		t.Fatalf("UpsertFile 2: %v", err)
	}
	if err := database.UpdateFTSContent(id2, "/repo/notes.md", "notes.md", "world peace"); err != nil {
		t.Fatalf("UpdateFTSContent 2: %v", err)
	}

	// Lookup by path
	rec, err := database.GetFileByPath("/repo/main.go")
	if err != nil || rec == nil || rec.ContentHash != "hash1" {
		t.Fatalf("GetFileByPath got (%+v, %v)", rec, err)
	}

	// Search with extension filter
	results, err := database.Search(`"world"`, 10, ".go", "")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 || results[0].Path != "/repo/main.go" {
		t.Fatalf("Search filtered got %+v", results)
	}

	// SearchAdvanced column filtering binds to all AND terms
	adv, err := database.SearchAdvanced(`"main" AND "hello"`, 10, "", "", false, true, false, false)
	if err != nil {
		t.Fatalf("SearchAdvanced: %v", err)
	}
	if len(adv) != 0 {
		t.Fatalf("expected 0 results with content disabled, got %+v", adv)
	}

	// Stats
	stats, err := database.GetStats()
	if err != nil {
		t.Fatalf("GetStats: %v", err)
	}
	if stats.TotalFiles != 2 || stats.TotalSize != 200 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	// DeleteMissingFiles
	if err := database.DeleteMissingFiles([]string{"/repo/notes.md"}); err != nil {
		t.Fatalf("DeleteMissingFiles: %v", err)
	}
	stats, err = database.GetStats()
	if err != nil {
		t.Fatalf("GetStats after delete: %v", err)
	}
	if stats.TotalFiles != 1 {
		t.Fatalf("expected 1 file after delete, got %d", stats.TotalFiles)
	}
}

func TestDBRestrictivePermissions(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "secure-data")
	dbPath := filepath.Join(dataDir, "search.db")

	database, err := New(dbPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer database.Close()

	dirInfo, err := os.Stat(dataDir)
	if err != nil {
		t.Fatalf("Stat dir: %v", err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0700 {
		t.Errorf("data dir perm = %o, want 0700", perm)
	}

	fileInfo, err := os.Stat(dbPath)
	if err != nil {
		t.Fatalf("Stat db: %v", err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0600 {
		t.Errorf("db file perm = %o, want 0600", perm)
	}

	// Verify restrictDBFilePermissions tightens sidecar WAL/SHM files too.
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.WriteFile(dbPath+suffix, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := restrictDBFilePermissions(dbPath); err != nil {
		t.Fatalf("restrictDBFilePermissions: %v", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		info, err := os.Stat(dbPath + suffix)
		if err != nil {
			t.Fatalf("Stat %s: %v", dbPath+suffix, err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Errorf("%s perm = %o, want 0600", dbPath+suffix, perm)
		}
	}
}

func TestSearchFilteredMetadataAndTimezones(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "filtered.db")
	database, err := New(dbPath)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer database.Close()

	ist := time.FixedZone("IST", 5*3600+30*60)
	// Same instant: 2026-06-15 10:00:00 UTC == 2026-06-15 15:30:00+05:30
	tMid := time.Date(2026, 6, 15, 15, 30, 0, 0, ist)
	tOld := time.Date(2026, 1, 10, 8, 0, 0, 0, ist)

	files := []struct {
		rec     FileRecord
		content string
	}{
		{
			rec:     FileRecord{Path: "/repo/cmd/a.go", Name: "a.go", Extension: ".go", Size: 100, ModifiedAt: tMid, ContentHash: "h1"},
			content: "alpha",
		},
		{
			rec:     FileRecord{Path: "/repo/internal/b.ts", Name: "b.ts", Extension: ".ts", Size: 200, ModifiedAt: tOld, ContentHash: "h2"},
			content: "beta",
		},
	}
	for _, f := range files {
		id, err := database.UpsertFile(&f.rec)
		if err != nil {
			t.Fatalf("UpsertFile %s: %v", f.rec.Path, err)
		}
		if err := database.UpdateFTSContent(id, f.rec.Path, f.rec.Name, f.content); err != nil {
			t.Fatalf("UpdateFTSContent %s: %v", f.rec.Path, err)
		}
	}

	// Metadata-only query with multiple extensions
	res, err := database.SearchFiltered("", 10, SearchFilter{Extensions: []string{".go", ".ts"}}, true, true, true)
	if err != nil || len(res) != 2 {
		t.Fatalf("metadata-only got (%d, %v), want 2", len(res), err)
	}

	// Strict > size excludes exact boundary 100
	minSize := int64(100)
	res, err = database.SearchFiltered("", 10, SearchFilter{MinSize: &minSize, MinSizeExclusive: true}, true, true, true)
	if err != nil || len(res) != 1 || res[0].Path != "/repo/internal/b.ts" {
		t.Fatalf("strict MinSize got (%+v, %v), want only b.ts", res, err)
	}

	// Inclusive >= size includes boundary 100
	res, err = database.SearchFiltered("", 10, SearchFilter{MinSize: &minSize, MinSizeExclusive: false}, true, true, true)
	if err != nil || len(res) != 2 {
		t.Fatalf("inclusive MinSize got (%d, %v), want 2", len(res), err)
	}

	// Cross-timezone comparison: 2026-06-15 11:00:00Z is AFTER 15:30:00+05:30 (10:00:00Z),
	// even though string-wise "11:00:00Z" < "15:30:00+05:30"!
	after := time.Date(2026, 6, 15, 11, 0, 0, 0, time.UTC)
	res, err = database.SearchFiltered("", 10, SearchFilter{ModifiedAfter: &after}, true, true, true)
	if err != nil || len(res) != 0 {
		t.Fatalf("timezone ModifiedAfter got (%+v, %v), want 0", res, err)
	}

	before := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	res, err = database.SearchFiltered("", 10, SearchFilter{ModifiedAfter: &before}, true, true, true)
	if err != nil || len(res) != 1 || res[0].Path != "/repo/cmd/a.go" {
		t.Fatalf("timezone exact ModifiedAfter got (%+v, %v), want only a.go", res, err)
	}
}
