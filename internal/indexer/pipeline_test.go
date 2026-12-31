package indexer

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/scanner"
	"github.com/wtasg/search/internal/search"
)

type countingHasher struct {
	calls atomic.Int64
}

func (h *countingHasher) Hash(path string) (string, error) {
	h.calls.Add(1)
	return scanner.ComputeHash(path)
}

func TestIndexParallelAndMtimeFastPath(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "parallel.db")

	const fileCount = 25
	for i := 0; i < fileCount; i++ {
		p := filepath.Join(root, fmt.Sprintf("file_%02d.txt", i))
		content := fmt.Sprintf("parallel document number %d uniquetoken%d", i, i)
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer database.Close()

	idx := New(database, scanner.DefaultScanOptions())
	hasher := &countingHasher{}
	cfg := DefaultPipelineConfig(database)
	cfg.Workers = 4
	cfg.BatchSize = 8
	cfg.UseMtimeFast = true
	cfg.Hasher = hasher

	// First parallel run hashes and indexes all files in batches.
	res, err := idx.IndexParallel(root, cfg, nil)
	if err != nil {
		t.Fatalf("first IndexParallel: %v", err)
	}
	if res.TotalFiles != fileCount || res.IndexedFiles != fileCount || res.Errors != 0 {
		t.Fatalf("unexpected first result: %+v", res)
	}
	if got := hasher.calls.Load(); got != fileCount {
		t.Fatalf("expected %d hash calls on first run, got %d", fileCount, got)
	}

	// Verify search finds files indexed concurrently.
	engine := search.New(database)
	hits, err := engine.Query("uniquetoken12", search.DefaultOptions())
	if err != nil || len(hits) != 1 {
		t.Fatalf("expected 1 hit for uniquetoken12, got (%+v, %v)", hits, err)
	}

	// Second run with mtime+size fast-path skips hashing entirely.
	hasher.calls.Store(0)
	res, err = idx.IndexParallel(root, cfg, nil)
	if err != nil {
		t.Fatalf("second IndexParallel: %v", err)
	}
	if res.SkippedFiles != fileCount || res.IndexedFiles != 0 {
		t.Fatalf("expected all skipped on second run, got %+v", res)
	}
	if got := hasher.calls.Load(); got != 0 {
		t.Fatalf("expected 0 hash calls with mtime fast-path, got %d", got)
	}

	// ForceHash bypasses mtime fast-path and recomputes hashes.
	cfg.ForceHash = true
	res, err = idx.IndexParallel(root, cfg, nil)
	if err != nil {
		t.Fatalf("third IndexParallel: %v", err)
	}
	if got := hasher.calls.Load(); got != fileCount {
		t.Fatalf("expected %d hash calls with ForceHash, got %d", fileCount, got)
	}
	if res.SkippedFiles != fileCount {
		t.Fatalf("expected unchanged hashes still skipped, got %+v", res)
	}
}

func TestCleanupMissingScopedToRoot(t *testing.T) {
	root1 := t.TempDir()
	root2 := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "cleanup.db")

	f1Keep := filepath.Join(root1, "keep.txt")
	f1Gone := filepath.Join(root1, "gone.txt")
	f2Keep := filepath.Join(root2, "other.txt")
	for p, body := range map[string]string{
		f1Keep: "keep alpha",
		f1Gone: "gone beta",
		f2Keep: "other gamma",
	} {
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	idx := New(database, scanner.DefaultScanOptions())
	if _, err := idx.Index(root1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := idx.Index(root2, nil); err != nil {
		t.Fatal(err)
	}

	// Remove file from root1.
	if err := os.Remove(f1Gone); err != nil {
		t.Fatal(err)
	}

	removed, err := idx.CleanupMissing(root1)
	if err != nil {
		t.Fatalf("CleanupMissing: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}

	engine := search.New(database)
	if hits, err := engine.Query("beta", search.DefaultOptions()); err != nil || len(hits) != 0 {
		t.Fatalf("expected deleted file gone from FTS, got (%+v, %v)", hits, err)
	}
	if hits, err := engine.Query("gamma", search.DefaultOptions()); err != nil || len(hits) != 1 {
		t.Fatalf("expected root2 file untouched, got (%+v, %v)", hits, err)
	}
}

func TestCleanupMissingDanglingSymlinkPruned(t *testing.T) {
	root := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "dangling.db")

	p := filepath.Join(root, "file.txt")
	if err := os.WriteFile(p, []byte("regular content"), 0644); err != nil {
		t.Fatal(err)
	}

	database, err := db.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	idx := New(database, scanner.DefaultScanOptions())
	if _, err := idx.Index(root, nil); err != nil {
		t.Fatal(err)
	}

	// Replace the regular file with a dangling symlink (target removed).
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing-target.txt"), p); err != nil {
		t.Skipf("symlinks not supported on this platform: %v", err)
	}

	// os.Stat follows the link and reports the missing target. The default
	// scanner skips symlinks, so the row could never be refreshed; it must be
	// pruned rather than keep serving stale content.
	removed, err := idx.CleanupMissing(root)
	if err != nil {
		t.Fatalf("CleanupMissing: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1 (dangling symlink has no indexable content)", removed)
	}
	rec, err := database.GetFileByPath(p)
	if err != nil {
		t.Fatal(err)
	}
	if rec != nil {
		t.Fatal("expected dangling-symlink row to be pruned from index")
	}

	// If a real file reappears at the path, it is indexed again.
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("fresh content"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := idx.Index(root, nil); err != nil {
		t.Fatal(err)
	}
	rec, err = database.GetFileByPath(p)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("expected recreated file to be indexed again")
	}
}

func setupBenchDir(b *testing.B, count int) string {
	b.Helper()
	root := b.TempDir()
	for i := 0; i < count; i++ {
		p := filepath.Join(root, fmt.Sprintf("doc_%03d.txt", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("benchmark content line %d", i)), 0644); err != nil {
			b.Fatal(err)
		}
	}
	return root
}

func BenchmarkIndexSequential(b *testing.B) {
	root := setupBenchDir(b, 80)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		database, err := db.New(filepath.Join(b.TempDir(), "seq.db"))
		if err != nil {
			b.Fatal(err)
		}
		idx := New(database, scanner.DefaultScanOptions())
		if _, err := idx.Index(root, nil); err != nil {
			b.Fatal(err)
		}
		database.Close()
	}
}

func BenchmarkIndexParallel(b *testing.B) {
	root := setupBenchDir(b, 80)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		database, err := db.New(filepath.Join(b.TempDir(), "par.db"))
		if err != nil {
			b.Fatal(err)
		}
		idx := New(database, scanner.DefaultScanOptions())
		cfg := DefaultPipelineConfig(database)
		cfg.UseMtimeFast = true
		if _, err := idx.IndexParallel(root, cfg, nil); err != nil {
			b.Fatal(err)
		}
		database.Close()
	}
}

func TestCleanupMissingHandlesLikeWildcardChars(t *testing.T) {
	base := t.TempDir()
	rootA := filepath.Join(base, "my_app")
	rootB := filepath.Join(base, "myXapp")
	for _, r := range []string{rootA, rootB} {
		if err := os.MkdirAll(r, 0755); err != nil {
			t.Fatal(err)
		}
	}

	fA := filepath.Join(rootA, "a.txt")
	fB := filepath.Join(rootB, "b.txt")
	if err := os.WriteFile(fA, []byte("from underscore"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fB, []byte("from X"), 0644); err != nil {
		t.Fatal(err)
	}

	database, err := db.New(filepath.Join(t.TempDir(), "wildcard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	idx := New(database, scanner.DefaultScanOptions())
	if _, err := idx.Index(rootA, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := idx.Index(rootB, nil); err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(fB); err != nil {
		t.Fatal(err)
	}

	// Cleaning rootA ("my_app") MUST NOT match or delete deleted file under rootB ("myXapp").
	removed, err := idx.CleanupMissing(rootA)
	if err != nil {
		t.Fatalf("CleanupMissing(rootA): %v", err)
	}
	if removed != 0 {
		t.Fatalf("expected 0 removed under rootA, got %d", removed)
	}
}
