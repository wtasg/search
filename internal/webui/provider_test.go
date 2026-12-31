package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestRegistry(t *testing.T) {
	dir := t.TempDir()
	reg := NewRegistry()
	reg.Register(NewDirProvider("vanilla", dir))

	p, err := reg.Get("")
	if err != nil {
		t.Fatalf("expected default vanilla provider, got err: %v", err)
	}
	if p.Name() != "vanilla" {
		t.Fatalf("expected vanilla, got %q", p.Name())
	}

	if _, err := reg.Get("missing"); err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

func TestDirProviderValidation(t *testing.T) {
	missing := NewDirProvider("custom", filepath.Join(t.TempDir(), "does-not-exist"))
	if _, err := missing.FS(); err == nil {
		t.Fatal("expected error for missing directory")
	}

	f := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(f, []byte("hi"), 0644); err != nil {
		t.Fatal(err)
	}
	notDir := NewDirProvider("custom", f)
	if _, err := notDir.FS(); err == nil {
		t.Fatal("expected error when path is a file")
	}
}

func TestSPAHandler(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":    {Data: []byte("<html>spa</html>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	h := SPAHandler(fsys)

	// Existing static asset
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /assets/app.js status = %d, want 200", rec.Code)
	}

	// SPA fallback route without extension
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /settings status = %d, want 200", rec.Code)
	}

	// Missing asset with extension returns 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /assets/missing.js status = %d, want 404", rec.Code)
	}
}
