package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/output"
)

// indexFlagState snapshots the package-level flag variables that indexCmd
// mutates so tests can restore them afterwards.
type indexFlagState struct {
	dbPath           string
	configPath       string
	featuresFlag     string
	silent           bool
	jsonOutput       bool
	pruneMissing     bool
	includeSensitive bool
	forceHash        bool
	maxFileSize      int64
	excludes         []string
	allowSensitive   []string
}

func captureIndexFlags() indexFlagState {
	return indexFlagState{
		dbPath:           dbPath,
		configPath:       configPath,
		featuresFlag:     featuresFlag,
		silent:           silent,
		jsonOutput:       jsonOutput,
		pruneMissing:     pruneMissing,
		includeSensitive: includeSensitive,
		forceHash:        forceHash,
		maxFileSize:      maxFileSize,
		excludes:         excludes,
		allowSensitive:   allowSensitive,
	}
}

func restoreIndexFlags(s indexFlagState) {
	dbPath = s.dbPath
	configPath = s.configPath
	featuresFlag = s.featuresFlag
	silent = s.silent
	jsonOutput = s.jsonOutput
	pruneMissing = s.pruneMissing
	includeSensitive = s.includeSensitive
	forceHash = s.forceHash
	maxFileSize = s.maxFileSize
	excludes = s.excludes
	allowSensitive = s.allowSensitive

	for _, name := range []string{"db", "config", "features", "silent", "json", "prune",
		"include-sensitive", "force-hash", "max-size", "exclude", "allow-sensitive"} {
		// db, config and features are persistent flags owned by rootCmd;
		// the rest are local to indexCmd.
		var f *pflag.Flag
		if pf := rootCmd.PersistentFlags().Lookup(name); pf != nil {
			f = pf
		} else {
			f = indexCmd.Flags().Lookup(name)
		}
		if f != nil {
			f.Changed = false
		}
	}
}

// runIndexCmdWithJSON executes `search index` against a temporary database
// and returns the decoded JSON payload.
func runIndexCmdWithJSON(t *testing.T, root, dbFile string, prune bool) output.IndexPayload {
	t.Helper()

	saved := captureIndexFlags()
	t.Cleanup(func() { restoreIndexFlags(saved) })

	// Neutralize user environment so config/env overlays cannot interfere.
	t.Setenv("SEARCH_DB_PATH", "")
	t.Setenv("SEARCH_FEATURES", "")

	args := []string{"index", root, "--db", dbFile, "--config", filepath.Join(t.TempDir(), "none.toml"), "--json", "--silent"}
	if prune {
		args = append(args, "--prune")
	}

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	os.Stdout = w

	rootCmd.SetArgs(args)
	execErr := rootCmd.Execute()

	w.Close()
	os.Stdout = origStdout
	if execErr != nil {
		t.Fatalf("index command failed: %v", execErr)
	}

	var payload output.IndexPayload
	if err := json.NewDecoder(r).Decode(&payload); err != nil {
		t.Fatalf("decoding JSON output: %v", err)
	}
	return payload
}

// runIndexCmdWithOutput executes `search index` against a temporary database
// and returns everything written to stdout.
func runIndexCmdWithOutput(t *testing.T, root, dbFile string, prune bool) string {
	t.Helper()

	saved := captureIndexFlags()
	t.Cleanup(func() { restoreIndexFlags(saved) })

	// Neutralize user environment so config/env overlays cannot interfere.
	t.Setenv("SEARCH_DB_PATH", "")
	t.Setenv("SEARCH_FEATURES", "")

	args := []string{"index", root, "--db", dbFile, "--config", filepath.Join(t.TempDir(), "none.toml")}
	if prune {
		args = append(args, "--prune")
	}

	origStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	os.Stdout = w

	rootCmd.SetArgs(args)
	execErr := rootCmd.Execute()

	w.Close()
	os.Stdout = origStdout
	if execErr != nil {
		t.Fatalf("index command failed: %v", execErr)
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatalf("reading command output: %v", err)
	}
	return buf.String()
}

func TestIndexPruneRemovesMissingFiles(t *testing.T) {
	base := t.TempDir()
	dbFile := filepath.Join(base, "prune.db")
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}

	keep := filepath.Join(root, "keep.txt")
	gone := filepath.Join(root, "gone.txt")
	for p, body := range map[string]string{
		keep: "keep this content",
		gone: "this file will be deleted",
	} {
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Index both files.
	first := runIndexCmdWithJSON(t, root, dbFile, false)
	if first.IndexedFiles != 2 {
		t.Fatalf("first index IndexedFiles = %d, want 2", first.IndexedFiles)
	}
	if first.PrunedFiles != 0 {
		t.Fatalf("first index PrunedFiles = %d, want 0", first.PrunedFiles)
	}

	// Delete one file; without --prune the stale entry must survive.
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	second := runIndexCmdWithJSON(t, root, dbFile, false)
	if second.PrunedFiles != 0 {
		t.Fatalf("index without --prune PrunedFiles = %d, want 0", second.PrunedFiles)
	}
	database, err := db.New(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := database.GetFileByPath(gone)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("stale entry was removed without --prune")
	}
	database.Close()

	// With --prune the stale entry is removed and the count is reported.
	third := runIndexCmdWithJSON(t, root, dbFile, true)
	if third.PrunedFiles != 1 {
		t.Fatalf("index --prune PrunedFiles = %d, want 1", third.PrunedFiles)
	}

	database, err = db.New(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	rec, err = database.GetFileByPath(gone)
	if err != nil {
		t.Fatal(err)
	}
	if rec != nil {
		t.Fatal("expected pruned entry to be gone from index")
	}
	rec, err = database.GetFileByPath(keep)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("expected surviving file to remain indexed")
	}
}

func TestIndexPruneScopedToIndexedPath(t *testing.T) {
	base := t.TempDir()
	dbFile := filepath.Join(base, "scope.db")
	rootA := filepath.Join(base, "a")
	rootB := filepath.Join(base, "b")
	for _, r := range []string{rootA, rootB} {
		if err := os.MkdirAll(r, 0755); err != nil {
			t.Fatal(err)
		}
	}

	fileB := filepath.Join(rootB, "b.txt")
	if err := os.WriteFile(filepath.Join(rootA, "a.txt"), []byte("alpha"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileB, []byte("beta"), 0644); err != nil {
		t.Fatal(err)
	}

	if payload := runIndexCmdWithJSON(t, rootA, dbFile, false); payload.IndexedFiles != 1 {
		t.Fatalf("index rootA IndexedFiles = %d, want 1", payload.IndexedFiles)
	}
	if payload := runIndexCmdWithJSON(t, rootB, dbFile, false); payload.IndexedFiles != 1 {
		t.Fatalf("index rootB IndexedFiles = %d, want 1", payload.IndexedFiles)
	}

	// Delete rootB's file, then prune only rootA: rootB's entry must survive.
	if err := os.Remove(fileB); err != nil {
		t.Fatal(err)
	}
	payload := runIndexCmdWithJSON(t, rootA, dbFile, true)
	if payload.PrunedFiles != 0 {
		t.Fatalf("prune rootA PrunedFiles = %d, want 0", payload.PrunedFiles)
	}

	database, err := db.New(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	rec, err := database.GetFileByPath(fileB)
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil {
		t.Fatal("pruning rootA must not touch entries under rootB")
	}
}

func TestIndexPruneHumanSummary(t *testing.T) {
	base := t.TempDir()
	dbFile := filepath.Join(base, "summary.db")
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}

	keep := filepath.Join(root, "keep.txt")
	gone := filepath.Join(root, "gone.txt")
	for p, body := range map[string]string{
		keep: "keep this content",
		gone: "this file will be deleted",
	} {
		if err := os.WriteFile(p, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// First run: human summary must not mention pruning.
	out := runIndexCmdWithOutput(t, root, dbFile, false)
	if strings.Contains(out, "Pruned:") {
		t.Fatalf("summary without --prune must not mention pruning:\n%s", out)
	}

	// Delete a file; --prune must report it in the human summary.
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	out = runIndexCmdWithOutput(t, root, dbFile, true)
	if !strings.Contains(out, "Pruned:        1 (missing files)") {
		t.Fatalf("expected pruned line in summary, got:\n%s", out)
	}
}

func TestIndexPruneTrailingSlashRoot(t *testing.T) {
	base := t.TempDir()
	dbFile := filepath.Join(base, "slash.db")
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}

	gone := filepath.Join(root, "gone.txt")
	if err := os.WriteFile(gone, []byte("doomed content"), 0644); err != nil {
		t.Fatal(err)
	}

	if payload := runIndexCmdWithJSON(t, root, dbFile, false); payload.IndexedFiles != 1 {
		t.Fatalf("index IndexedFiles = %d, want 1", payload.IndexedFiles)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	// A trailing slash on the root must not break root scoping.
	payload := runIndexCmdWithJSON(t, root+string(filepath.Separator), dbFile, true)
	if payload.PrunedFiles != 1 {
		t.Fatalf("prune with trailing slash PrunedFiles = %d, want 1", payload.PrunedFiles)
	}

	database, err := db.New(dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	rec, err := database.GetFileByPath(gone)
	if err != nil {
		t.Fatal(err)
	}
	if rec != nil {
		t.Fatal("expected pruned entry to be gone from index")
	}
}
