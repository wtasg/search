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

func TestScanRespectsGitignore(t *testing.T) {
	root := t.TempDir()

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatalf("WriteFile(%s): %v", full, err)
		}
	}

	writeFile(".gitignore", `# comment
*.log
!important.log
secret/
/root-only.txt
sub/local.tmp
**/generated/*.go
`)
	writeFile("sub/.gitignore", "*.bak\n")

	excludedPaths := []string{
		"debug.log",
		"sub/error.log",
		"secret/key.pem",
		"root-only.txt",
		"sub/local.tmp",
		"pkg/generated/types.go",
		"sub/file.bak",
	}
	includedPaths := []string{
		"main.go",
		"important.log",
		"sub/root-only.txt", // /root-only.txt is anchored to root
		"sub/keep.go",
	}

	for _, rel := range append(excludedPaths, includedPaths...) {
		writeFile(rel, "test")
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
			t.Errorf("expected %q to be excluded by .gitignore, but it was scanned", rel)
		}
	}
	for _, rel := range includedPaths {
		if !found[rel] {
			t.Errorf("expected %q to be included, but it was missing", rel)
		}
	}
}

func TestScanRespectsGitignoreUnicodeAndDoubleStar(t *testing.T) {
	root := t.TempDir()

	writeFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatalf("WriteFile(%s): %v", full, err)
		}
	}

	writeFile(".gitignore", `文档.txt
é.log
*.tmp
!保留.tmp
nested/**/ignored.go
a**/b
`)

	excludedPaths := []string{
		"文档.txt",
		"sub/é.log",
		"sub/drop.tmp",
		"nested/ignored.go",
		"nested/x/y/ignored.go",
		"a/b",
		"ax/b",
	}
	includedPaths := []string{
		"keep.txt",
		"保留.tmp",
		"sub/保留.txt",
		"nested/kept.go",
		"a/x/b",
		"a/x/y/b",
	}

	for _, rel := range append(excludedPaths, includedPaths...) {
		writeFile(rel, "test")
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
			t.Errorf("expected %q to be excluded by .gitignore, but it was scanned", rel)
		}
	}
	for _, rel := range includedPaths {
		if !found[rel] {
			t.Errorf("expected %q to be included, but it was missing", rel)
		}
	}
}

func TestGlobToRegexpCollapsesConsecutiveStars(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{"a**/b", `^a[^/]*/b$`},
		{"a***b", `^a[^/]*b$`},
		{"nested/**/ignored.go", `^nested/(?:.*/)?ignored\.go$`},
		{"dir/**", `^dir/.*$`},
	}

	for _, tt := range tests {
		re, err := globToRegexp(tt.pattern)
		if err != nil {
			t.Fatalf("globToRegexp(%q) error: %v", tt.pattern, err)
		}
		if re.String() != tt.want {
			t.Errorf("globToRegexp(%q) = %q, want %q", tt.pattern, re.String(), tt.want)
		}
	}
}

func TestScanExcludesSensitiveFilesByDefault(t *testing.T) {
	root := t.TempDir()
	sensitive := []string{
		".env",
		".env.local",
		".ssh/id_rsa",
		"certs/server.pem",
		"keys/private.key",
		"secrets.yaml",
	}
	safe := []string{"main.go", "README.md"}

	for _, rel := range append(sensitive, safe...) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("secret"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	// Default options skip sensitive files
	files, errs := Scan(root, DefaultScanOptions())
	found := map[string]bool{}
	for f := range files {
		rel, _ := filepath.Rel(root, f.Path)
		found[filepath.ToSlash(rel)] = true
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	for _, rel := range sensitive {
		if found[rel] {
			t.Errorf("expected sensitive file %q excluded by default", rel)
		}
	}
	for _, rel := range safe {
		if !found[rel] {
			t.Errorf("expected safe file %q included", rel)
		}
	}

	// Opt-out (SensitivityFilter: nil) includes them
	opts := DefaultScanOptions()
	opts.SensitivityFilter = nil
	files, errs = Scan(root, opts)
	found = map[string]bool{}
	for f := range files {
		rel, _ := filepath.Rel(root, f.Path)
		found[filepath.ToSlash(rel)] = true
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	if !found[".env"] || !found[".ssh/id_rsa"] {
		t.Errorf("expected sensitive files included when filter is nil, got %+v", found)
	}
}
