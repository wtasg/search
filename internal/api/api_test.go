package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wtasg/search/internal/db"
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

func TestAPIIntegrationEndpoints(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "api.db")
	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer database.Close()

	id, err := database.UpsertFile(&db.FileRecord{
		Path:        "/proj/app.go",
		Name:        "app.go",
		Extension:   ".go",
		Size:        42,
		ContentHash: "h1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.UpdateFTSContent(id, "/proj/app.go", "app.go", "console.log('integration')"); err != nil {
		t.Fatal(err)
	}

	srv := NewServer(database, dbPath)
	mux := http.NewServeMux()
	srv.RegisterAPIRoutes(mux, nil)

	// /api/search empty query -> 200 []
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search", nil))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("/api/search empty = %d %q", rec.Code, rec.Body.String())
	}

	// /api/search valid dotted query -> 200 with result
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q=console.log", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/search console.log status = %d, body=%q", rec.Code, rec.Body.String())
	}
	var searchRes []SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &searchRes); err != nil {
		t.Fatalf("unmarshal /api/search: %v", err)
	}
	if len(searchRes) != 1 || searchRes[0].Extension != ".go" {
		t.Fatalf("unexpected /api/search results: %+v", searchRes)
	}

	// /api/search invalid query -> 400
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search?q=...", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("/api/search invalid status = %d, want 400", rec.Code)
	}

	// /q valid query -> 200 with both extension and legacy ext field
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/q?q=console.log", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/q console.log status = %d, body=%q", rec.Code, rec.Body.String())
	}
	var quickRes []SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &quickRes); err != nil {
		t.Fatalf("unmarshal /q: %v", err)
	}
	if len(quickRes) != 1 || quickRes[0].Extension != ".go" || quickRes[0].Ext != ".go" {
		t.Fatalf("unexpected /q results: %+v", quickRes)
	}

	// /q invalid query -> 400
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/q?q=...", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("/q invalid status = %d, want 400", rec.Code)
	}

	// /api/status -> 200 with stats and indexSize
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/status status = %d", rec.Code)
	}
	var status StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("unmarshal /api/status: %v", err)
	}
	if status.TotalFiles != 1 || status.IndexSize <= 0 {
		t.Fatalf("unexpected status: %+v", status)
	}

	// /api/settings -> 200
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/settings", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/settings status = %d", rec.Code)
	}

	// /api/index GET -> 200
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/index", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/index GET status = %d", rec.Code)
	}

	// /api/index POST invalid body -> 400
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/index", strings.NewReader(`{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("/api/index POST empty path status = %d, want 400", rec.Code)
	}
}

func TestQuerySyntaxAPI(t *testing.T) {
	dir := t.TempDir()
	database, err := db.New(filepath.Join(dir, "qs.db"))
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer database.Close()

	id, err := database.UpsertFile(&db.FileRecord{
		Path:        "/proj/main.go",
		Name:        "main.go",
		Extension:   ".go",
		Size:        2048,
		ContentHash: "h1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.UpdateFTSContent(id, "/proj/main.go", "main.go", "needle in go file"); err != nil {
		t.Fatal(err)
	}

	// Default (query_syntax off) preserves plain-text 400 message.
	defaultSrv := NewServer(database, "")
	rec := httptest.NewRecorder()
	defaultSrv.HandleSearch(rec, httptest.NewRequest(http.MethodGet, "/api/search?q="+url.QueryEscape("..."), nil))
	if rec.Code != http.StatusBadRequest || strings.TrimSpace(rec.Body.String()) != "Invalid search query" {
		t.Fatalf("default 400 = %d %q", rec.Code, rec.Body.String())
	}

	// Enabled (query_syntax on): valid operator query returns match.
	srv := NewServer(database, "", WithQuerySyntax(true))
	rec = httptest.NewRecorder()
	srv.HandleSearch(rec, httptest.NewRequest(http.MethodGet, "/api/search?q="+url.QueryEscape("ext:go size:>1KB needle"), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("valid operator status = %d body=%s", rec.Code, rec.Body.String())
	}
	var results []SearchResult
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(results) != 1 || results[0].Path != "/proj/main.go" {
		t.Fatalf("unexpected results: %+v", results)
	}

	// Invalid operator returns structured JSON 400 with code=invalid_operator.
	rec = httptest.NewRecorder()
	srv.HandleQuickSearch(rec, httptest.NewRequest(http.MethodGet, "/q?q="+url.QueryEscape("size:NaN"), nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid operator status = %d, want 400", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("invalid operator Content-Type = %q, want application/json", ct)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal error payload: %v", err)
	}
	if payload["code"] != "invalid_operator" || payload["error"] == "" {
		t.Fatalf("unexpected error payload: %+v", payload)
	}
}
