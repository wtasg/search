package indexer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/scanner"
	"github.com/wtasg/search/internal/search"
)

func TestIndexerScanIndexSearchAndSkipUnchanged(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "idx.db")

	filePath := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(filePath, []byte("initial alpha content"), 0644); err != nil {
		t.Fatal(err)
	}

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer database.Close()

	idx := New(database, scanner.DefaultScanOptions())

	// First index: 1 indexed, 0 skipped
	res, err := idx.Index(root, nil)
	if err != nil {
		t.Fatalf("first Index: %v", err)
	}
	if res.TotalFiles != 1 || res.IndexedFiles != 1 || res.SkippedFiles != 0 {
		t.Fatalf("unexpected first IndexResult: %+v", res)
	}

	// Search finds initial content
	engine := search.New(database)
	hits, err := engine.Query("alpha", search.DefaultOptions())
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected 1 hit for alpha, got (%+v, %v)", hits, err)
	}

	// Second index without changes: 0 indexed, 1 skipped
	res, err = idx.Index(root, nil)
	if err != nil {
		t.Fatalf("second Index: %v", err)
	}
	if res.IndexedFiles != 0 || res.SkippedFiles != 1 {
		t.Fatalf("expected unchanged file skipped, got %+v", res)
	}

	// Modify file and re-index: 1 indexed, 0 skipped, new content searchable
	if err := os.WriteFile(filePath, []byte("updated beta content"), 0644); err != nil {
		t.Fatal(err)
	}
	res, err = idx.Index(root, nil)
	if err != nil {
		t.Fatalf("third Index: %v", err)
	}
	if res.IndexedFiles != 1 || res.SkippedFiles != 0 {
		t.Fatalf("expected modified file re-indexed, got %+v", res)
	}

	hits, err = engine.Query("beta", search.DefaultOptions())
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected 1 hit for beta, got (%+v, %v)", hits, err)
	}
}
