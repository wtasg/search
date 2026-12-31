package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wtasg/search/internal/security"
)

type stubAuthorizer struct {
	allow map[string]bool
}

func (s stubAuthorizer) Authorize(rawPath string) (string, error) {
	resolved, err := filepath.EvalSymlinks(rawPath)
	if err != nil {
		return "", err
	}
	if !s.allow[resolved] {
		return "", security.ErrPathNotAllowed
	}
	return resolved, nil
}

func TestHandleFileAuthorizationAndBinaryRejection(t *testing.T) {
	dir := t.TempDir()
	textFile := filepath.Join(dir, "note.txt")
	binFile := filepath.Join(dir, "data.bin")
	bigFile := filepath.Join(dir, "big.txt")
	unindexed := filepath.Join(dir, "private.txt")

	if err := os.WriteFile(textFile, []byte("hello world"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binFile, []byte{0x00, 0x01, 0x02, 0x03}, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bigFile, make([]byte, (1<<20)+1), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unindexed, []byte("secret"), 0644); err != nil {
		t.Fatal(err)
	}

	resolvedText, _ := filepath.EvalSymlinks(textFile)
	resolvedBin, _ := filepath.EvalSymlinks(binFile)
	resolvedBig, _ := filepath.EvalSymlinks(bigFile)

	srv := NewServer(nil, "", WithPathAuthorizer(stubAuthorizer{allow: map[string]bool{
		resolvedText: true,
		resolvedBin:  true,
		resolvedBig:  true,
	}}))

	// Allowed text file -> 200 + nosniff
	rec := httptest.NewRecorder()
	srv.HandleFile(rec, httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(textFile), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("allowed text status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing X-Content-Type-Options: nosniff")
	}
	if rec.Body.String() != "hello world" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "hello world")
	}

	// Unindexed file -> 403
	rec = httptest.NewRecorder()
	srv.HandleFile(rec, httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(unindexed), nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unindexed file status = %d, want 403", rec.Code)
	}

	// Missing file -> 404
	rec = httptest.NewRecorder()
	srv.HandleFile(rec, httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(filepath.Join(dir, "nope.txt")), nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing file status = %d, want 404", rec.Code)
	}

	// Binary file -> 200 placeholder message
	rec = httptest.NewRecorder()
	srv.HandleFile(rec, httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(binFile), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Binary file") {
		t.Fatalf("binary preview = %d %q", rec.Code, rec.Body.String())
	}

	// Oversized file -> 200 placeholder message
	rec = httptest.NewRecorder()
	srv.HandleFile(rec, httptest.NewRequest(http.MethodGet, "/api/file?path="+url.QueryEscape(bigFile), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "too large") {
		t.Fatalf("oversized preview = %d %q", rec.Code, rec.Body.String())
	}
}
