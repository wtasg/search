package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/indexer"
	"github.com/wtasg/search/internal/queryparser"
	"github.com/wtasg/search/internal/scanner"
	"github.com/wtasg/search/internal/search"
	"github.com/wtasg/search/internal/security"
)

// Server holds the API server state
type Server struct {
	db             *db.DB
	dbPath         string
	authorizer     security.PathAuthorizer
	useQuerySyntax bool
	mu             sync.RWMutex
	indexing       bool
	indexPath      string
	indexError     string // last indexing failure message; cleared when a new run starts
	indexProgress  struct {
		Current     int64  `json:"current"`
		Total       int64  `json:"total"`
		CurrentFile string `json:"currentFile"`
	}

	// indexFn performs an indexing run. Defaults to a real indexer in
	// NewServer; tests may swap it to exercise failure paths.
	indexFn func(root string, progress indexer.ProgressCallback) error
}

type dbFileLookup struct {
	db *db.DB
}

func (l dbFileLookup) Exists(path string) (bool, error) {
	rec, err := l.db.GetFileByPath(path)
	if err != nil {
		return false, err
	}
	return rec != nil, nil
}

// ServerOption configures optional dependencies on Server.
type ServerOption func(*Server)

// WithPathAuthorizer injects a custom PathAuthorizer for /api/file.
func WithPathAuthorizer(authorizer security.PathAuthorizer) ServerOption {
	return func(s *Server) {
		s.authorizer = authorizer
	}
}

// WithQuerySyntax enables or disables inline query operator parsing (query_syntax flag).
func WithQuerySyntax(enabled bool) ServerOption {
	return func(s *Server) {
		s.useQuerySyntax = enabled
	}
}

// NewServer creates a new API server.
func NewServer(database *db.DB, dbPath string, opts ...ServerOption) *Server {
	s := &Server{
		db:     database,
		dbPath: dbPath,
	}
	if database != nil {
		s.authorizer = security.NewIndexPathAuthorizer(dbFileLookup{db: database})
	}
	s.indexFn = func(root string, progress indexer.ProgressCallback) error {
		opts := scanner.DefaultScanOptions()
		idx := indexer.New(database, opts)
		_, err := idx.Index(root, progress)
		return err
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s
}

// RegisterAPIRoutes registers all REST API routes on mux with optional auth middleware.
func (s *Server) RegisterAPIRoutes(mux *http.ServeMux, auth security.Middleware) {
	wrap := func(h http.HandlerFunc) http.Handler {
		if auth != nil {
			return auth(h)
		}
		return h
	}
	mux.Handle("/api/search", wrap(s.HandleSearch))
	mux.Handle("/q", wrap(s.HandleQuickSearch))
	mux.Handle("/api/status", wrap(s.HandleStatus))
	mux.Handle("/api/file", wrap(s.HandleFile))
	mux.Handle("/api/index", wrap(s.HandleIndex))
	mux.Handle("/api/settings", wrap(s.HandleSettings))
}

// RegisterQuickRoutes registers only the lightweight /q endpoint on mux.
func (s *Server) RegisterQuickRoutes(mux *http.ServeMux, auth security.Middleware) {
	if auth != nil {
		mux.Handle("/q", auth(http.HandlerFunc(s.HandleQuickSearch)))
		return
	}
	mux.HandleFunc("/q", s.HandleQuickSearch)
}

// SearchResult for JSON response.
// Ext is populated only by /q for backward compatibility with legacy consumers.
type SearchResult struct {
	Path      string  `json:"path"`
	Name      string  `json:"name"`
	Extension string  `json:"extension"`
	Ext       string  `json:"ext,omitempty"`
	Size      int64   `json:"size"`
	Snippet   string  `json:"snippet"`
	Rank      float64 `json:"rank"`
}

// StatusResponse for JSON response
type StatusResponse struct {
	TotalFiles     int64            `json:"totalFiles"`
	TotalSize      int64            `json:"totalSize"`
	TotalSizeHuman string           `json:"totalSizeHuman"`
	IndexSize      int64            `json:"indexSize"`
	IndexSizeHuman string           `json:"indexSizeHuman"`
	IndexedAt      string           `json:"indexedAt"`
	Extensions     map[string]int64 `json:"extensions"`
	DatabasePath   string           `json:"databasePath"`
}

// IndexRequest for triggering index
type IndexRequest struct {
	Path string `json:"path"`
}

// IndexStatus for progress. LastError reports the most recent indexing
// run failure (empty when the last run succeeded or none has run); it is
// cleared when a new indexing run starts.
type IndexStatus struct {
	Indexing    bool   `json:"indexing"`
	IndexPath   string `json:"indexPath"`
	Current     int64  `json:"current"`
	Total       int64  `json:"total"`
	CurrentFile string `json:"currentFile"`
	LastError   string `json:"lastError,omitempty"`
}

// HandleSearch handles search requests
func (s *Server) HandleSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	query := r.URL.Query().Get("q")
	if query == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]SearchResult{})
		return
	}

	limit := parseLimitParam(r.URL.Query().Get("limit"))

	ext := r.URL.Query().Get("ext")
	pathPrefix := r.URL.Query().Get("path")

	// Search mode options
	caseSensitive := r.URL.Query().Get("caseSensitive") == "true"
	searchFilename := r.URL.Query().Get("searchFilename") != "false"
	searchContent := r.URL.Query().Get("searchContent") != "false"
	searchPath := r.URL.Query().Get("searchPath") != "false"

	engine := search.New(s.db)
	opts := search.Options{
		Limit:          limit,
		Extension:      ext,
		PathPrefix:     pathPrefix,
		CaseSensitive:  caseSensitive,
		SearchFilename: searchFilename,
		SearchContent:  searchContent,
		SearchPath:     searchPath,
		UseQuerySyntax: s.useQuerySyntax,
	}

	results, err := engine.Query(query, opts)
	if err != nil {
		if errors.Is(err, search.ErrInvalidQuery) {
			s.writeInvalidQueryError(w, err)
			return
		}
		http.Error(w, fmt.Sprintf("Search error: %v", err), http.StatusInternalServerError)
		return
	}

	// Convert to JSON-friendly format
	jsonResults := make([]SearchResult, len(results))
	for i, r := range results {
		jsonResults[i] = SearchResult{
			Path:      r.Path,
			Name:      r.Name,
			Extension: r.Extension,
			Size:      r.Size,
			Snippet:   formatHTMLSnippet(r.Snippet),
			Rank:      r.Rank,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(jsonResults)
}

// HandleQuickSearch is a simplified search endpoint: GET /q?q=term&limit=20
func (s *Server) HandleQuickSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	query := r.URL.Query().Get("q")
	if query == "" {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]SearchResult{})
		return
	}

	limit := parseLimitParam(r.URL.Query().Get("limit"))
	ext := r.URL.Query().Get("ext")
	pathPrefix := r.URL.Query().Get("path")

	engine := search.New(s.db)
	opts := search.Options{
		Limit:          limit,
		Extension:      ext,
		PathPrefix:     pathPrefix,
		SearchFilename: true,
		SearchContent:  true,
		SearchPath:     true,
		UseQuerySyntax: s.useQuerySyntax,
	}

	results, err := engine.Query(query, opts)
	if err != nil {
		if errors.Is(err, search.ErrInvalidQuery) {
			s.writeInvalidQueryError(w, err)
			return
		}
		http.Error(w, fmt.Sprintf("Search error: %v", err), http.StatusInternalServerError)
		return
	}

	jsonResults := make([]SearchResult, len(results))
	for i, r := range results {
		jsonResults[i] = SearchResult{
			Path:      r.Path,
			Name:      r.Name,
			Extension: r.Extension,
			Ext:       r.Extension,
			Size:      r.Size,
			Snippet:   formatHTMLSnippet(r.Snippet),
			Rank:      r.Rank,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(jsonResults)
}

func (s *Server) writeInvalidQueryError(w http.ResponseWriter, err error) {
	if !s.useQuerySyntax {
		http.Error(w, "Invalid search query", http.StatusBadRequest)
		return
	}
	code := "invalid_query"
	if errors.Is(err, queryparser.ErrInvalidOperator) {
		code = "invalid_operator"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{
		"error": err.Error(),
		"code":  code,
	})
}

func parseLimitParam(limitStr string) int {
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			return l
		}
	}
	return 20
}

func formatHTMLSnippet(snippet string) string {
	snippet = strings.ReplaceAll(snippet, ">>>", "<mark>")
	snippet = strings.ReplaceAll(snippet, "<<<", "</mark>")
	return snippet
}

// HandleStatus handles status requests
func (s *Server) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	stats, err := s.db.GetStats()
	if err != nil {
		http.Error(w, fmt.Sprintf("Status error: %v", err), http.StatusInternalServerError)
		return
	}

	indexedAt := ""
	if !stats.IndexedAt.IsZero() {
		indexedAt = stats.IndexedAt.Format(time.RFC3339)
	}

	var indexSize int64
	if info, err := os.Stat(s.dbPath); err == nil {
		indexSize = info.Size()
	}

	response := StatusResponse{
		TotalFiles:     stats.TotalFiles,
		TotalSize:      stats.TotalSize,
		TotalSizeHuman: indexer.FormatBytes(stats.TotalSize),
		IndexSize:      indexSize,
		IndexSizeHuman: indexer.FormatBytes(indexSize),
		IndexedAt:      indexedAt,
		Extensions:     stats.ExtensionCount,
		DatabasePath:   s.dbPath,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HandleFile handles file preview requests
func (s *Server) HandleFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	filePath := r.URL.Query().Get("path")
	if filePath == "" {
		http.Error(w, "Path required", http.StatusBadRequest)
		return
	}

	// Authorize path via injected PathAuthorizer (checks symlink resolution + index membership).
	if s.authorizer == nil {
		http.Error(w, "File preview disabled", http.StatusForbidden)
		return
	}
	absPath, err := s.authorizer.Authorize(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			http.Error(w, "File not found", http.StatusNotFound)
			return
		}
		if errors.Is(err, security.ErrPathNotAllowed) {
			http.Error(w, "File not allowed", http.StatusForbidden)
			return
		}
		http.Error(w, "Failed to authorize file", http.StatusInternalServerError)
		return
	}

	info, err := os.Stat(absPath)
	if err != nil {
		http.Error(w, "File not found", http.StatusNotFound)
		return
	}

	if info.IsDir() {
		http.Error(w, "Cannot preview directory", http.StatusBadRequest)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")

	// Limit file size for preview
	maxSize := int64(1 << 20) // 1MB
	if info.Size() > maxSize {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(fmt.Sprintf("[File too large for preview: %s]", indexer.FormatBytes(info.Size()))))
		return
	}

	file, err := os.Open(absPath)
	if err != nil {
		http.Error(w, "Cannot read file", http.StatusInternalServerError)
		return
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxSize))
	if err != nil {
		http.Error(w, "Cannot read file", http.StatusInternalServerError)
		return
	}

	if security.IsBinaryContent(content) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("[Binary file preview not supported]"))
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(content)
}

// HandleIndex handles index trigger requests
func (s *Server) HandleIndex(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		// Return current indexing status
		s.mu.RLock()
		status := IndexStatus{
			Indexing:    s.indexing,
			IndexPath:   s.indexPath,
			Current:     s.indexProgress.Current,
			Total:       s.indexProgress.Total,
			CurrentFile: s.indexProgress.CurrentFile,
			LastError:   s.indexError,
		}
		s.mu.RUnlock()

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(status)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req IndexRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Path == "" {
		http.Error(w, "Path required", http.StatusBadRequest)
		return
	}

	// Validate path
	if err := indexer.ValidatePath(req.Path); err != nil {
		http.Error(w, fmt.Sprintf("Invalid path: %v", err), http.StatusBadRequest)
		return
	}

	// Check if already indexing
	s.mu.Lock()
	if s.indexing {
		s.mu.Unlock()
		http.Error(w, "Indexing already in progress", http.StatusConflict)
		return
	}
	s.indexing = true
	s.indexPath = req.Path
	s.indexError = ""
	s.indexProgress.Current = 0
	s.indexProgress.Total = 0
	s.indexProgress.CurrentFile = ""
	s.mu.Unlock()

	// Start indexing in background
	go s.runIndex(req.Path)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "started"})
}

// runIndex drives one background indexing run through s.indexFn, reporting
// progress and recording (plus logging, with the root path) any failure so
// the next /api/index GET can surface it via lastError.
func (s *Server) runIndex(root string) {
	defer func() {
		s.mu.Lock()
		s.indexing = false
		s.mu.Unlock()
	}()

	err := s.indexFn(root, func(current, total int64, currentFile string) {
		s.mu.Lock()
		s.indexProgress.Current = current
		s.indexProgress.Total = total
		s.indexProgress.CurrentFile = filepath.Base(currentFile)
		s.mu.Unlock()
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "index: failed to index %s: %v\n", root, err)
		s.mu.Lock()
		s.indexError = err.Error()
		s.mu.Unlock()
	}
}

// HandleSettings handles settings requests
func (s *Server) HandleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	settings := map[string]interface{}{
		"databasePath": s.dbPath,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(settings)
}
