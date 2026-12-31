package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/indexer"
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

// TestHandleIndexSurfacesIndexError covers issue #42: a failed background
// index run must be observable via /api/index GET (lastError) and logged
// with the root path, instead of looking identical to a successful run.
func TestHandleIndexSurfacesIndexError(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "index-error.db")
	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("db.New: %v", err)
	}
	defer database.Close()

	root := filepath.Join(dir, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}

	srv := NewServer(database, dbPath)
	started := make(chan string, 1)
	// stderrReady is closed once the test has installed its stderr capture,
	// so the failure log is guaranteed to land in the pipe.
	stderrReady := make(chan struct{})
	srv.indexFn = func(runRoot string, _ indexer.ProgressCallback) error {
		started <- runRoot
		<-stderrReady
		return errors.New("simulated index failure")
	}

	mux := http.NewServeMux()
	srv.RegisterAPIRoutes(mux, nil)

	// Trigger an index run that will fail.
	body := `{"path":"` + root + `"}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/index", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/index status = %d, want 200", rec.Code)
	}

	select {
	case got := <-started:
		if got != root {
			t.Fatalf("indexFn root = %q, want %q", got, root)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for index run to start")
	}

	// The failure must be logged with the root path. The handler logs to
	// os.Stderr, so capture it while the run finishes.
	rad, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	oldStderr := os.Stderr
	os.Stderr = w
	close(stderrReady)
	var logErr error
	logDone := make(chan struct{})
	go func() {
		defer close(logDone)
		buf, readErr := io.ReadAll(io.LimitReader(rad, 4096))
		rad.Close()
		if readErr != nil {
			logErr = readErr
			return
		}
		if !strings.Contains(string(buf), root) || !strings.Contains(string(buf), "simulated index failure") {
			logErr = fmt.Errorf("stderr log missing context, got: %q", string(buf))
		}
	}()

	// Wait for the run to finish: runIndex logs the failure, records it, and
	// only then clears the indexing flag, so !indexing implies the log line
	// was already written to the (swapped) stderr.
	deadline := time.Now().Add(5 * time.Second)
	var status IndexStatus
	for {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/index", nil))
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("unmarshal /api/index: %v", err)
		}
		if !status.Indexing {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for indexing flag to clear")
		}
		time.Sleep(10 * time.Millisecond)
	}

	w.Close()
	<-logDone
	os.Stderr = oldStderr
	if logErr != nil {
		t.Fatal(logErr)
	}

	// The failure must be observable via the status endpoint.
	if status.LastError != "simulated index failure" {
		t.Fatalf("lastError = %q, want %q", status.LastError, "simulated index failure")
	}
	if status.IndexPath != root {
		t.Fatalf("indexPath = %q, want %q", status.IndexPath, root)
	}

	// A new run must clear the previous error while it is still in flight.
	// The injected indexFn blocks on <-secondGate, so the run stays active
	// and we can observe the reset state deterministically.
	secondGate := make(chan struct{})
	srv.indexFn = func(runRoot string, _ indexer.ProgressCallback) error {
		started <- runRoot
		<-secondGate
		return errors.New("simulated index failure (second run)")
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/index", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("second POST /api/index status = %d, want 200", rec.Code)
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for second index run to start")
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/index", nil))
	// Reset before unmarshal: lastError is omitempty, and json.Unmarshal
	// leaves absent fields at their previous value.
	status = IndexStatus{}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatalf("unmarshal /api/index: %v", err)
	}
	if !status.Indexing {
		t.Fatal("indexing = false during second run, want true")
	}
	if status.LastError != "" {
		t.Fatalf("lastError = %q after new run start, want empty", status.LastError)
	}

	// Release the second run and let it finish so no goroutine is left mid-flight.
	close(secondGate)
	deadline = time.Now().Add(5 * time.Second)
	for {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/index", nil))
		status = IndexStatus{}
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("unmarshal /api/index: %v", err)
		}
		if !status.Indexing {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for second run to finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.LastError != "simulated index failure (second run)" {
		t.Fatalf("lastError = %q after second run, want its failure", status.LastError)
	}
}
