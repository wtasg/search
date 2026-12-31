package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanExcludesDefaultDevAndCacheDirs(t *testing.T) {
	root := t.TempDir()

	// Files that SHOULD be excluded
	excludedPaths := []string{
		".cache/fontconfig/abc.cache",
		"node_modules/pkg/index.js",
		".npm/_cacache/index.json",
		".pnpm-store/v3/file",
		".cargo/registry/index.txt",
		".gradle/caches/foo",
		"target/debug/app",
		".next/static/chunk.js",
		".pytest_cache/v/cache",
		".mypy_cache/3.12/meta.json",
		".ruff_cache/0.1/data",
		".terraform/providers/lock",
		"coverage/lcov.info",
		"__pycache__/mod.cpython-312.pyc",
		".venv/lib/site.py",
		"data.db",
	}

	// Files that SHOULD be included
	includedPaths := []string{
		"main.go",
		"src/app.js",
		"docs/readme.md",
	}

	for _, rel := range append(excludedPaths, includedPaths...) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", full, err)
		}
		if err := os.WriteFile(full, []byte("test"), 0644); err != nil {
			t.Fatalf("WriteFile(%s): %v", full, err)
		}
	}

	files, errs := Scan(root, DefaultScanOptions())
	found := make(map[string]bool)
	for f := range files {
		rel, err := filepath.Rel(root, f.Path)
		if err != nil {
			t.Fatalf("Rel(%s): %v", f.Path, err)
		}
		found[filepath.ToSlash(rel)] = true
	}
	if err := <-errs; err != nil {
		t.Fatalf("Scan error: %v", err)
	}

	for _, rel := range excludedPaths {
		if found[rel] {
			t.Errorf("expected %q to be excluded, but it was scanned", rel)
		}
	}
	for _, rel := range includedPaths {
		if !found[rel] {
			t.Errorf("expected %q to be included, but it was missing", rel)
		}
	}
}
