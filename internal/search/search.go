package search

import (
	"fmt"
	"strings"

	"github.com/wtasg/search/internal/db"
)

// Options configures search behavior
type Options struct {
	Limit          int
	Extension      string
	PathPrefix     string
	CaseSensitive  bool
	SearchFilename bool
	SearchContent  bool
	SearchPath     bool
}

// DefaultOptions returns sensible search defaults
func DefaultOptions() Options {
	return Options{
		Limit:          20,
		SearchFilename: true,
		SearchContent:  true,
		SearchPath:     true,
	}
}

// Result represents a search result with formatting
type Result struct {
	db.SearchResult
	FormattedSnippet string
}

// Engine provides search functionality
type Engine struct {
	db *db.DB
}

// New creates a new search engine
func New(database *db.DB) *Engine {
	return &Engine{db: database}
}

// Query executes a search query
func (e *Engine) Query(query string, opts Options) ([]Result, error) {
	if opts.Limit <= 0 {
		opts.Limit = 20
	}

	// Default to searching all fields if none specified
	if !opts.SearchFilename && !opts.SearchContent && !opts.SearchPath {
		opts.SearchFilename = true
		opts.SearchContent = true
		opts.SearchPath = true
	}

	// Sanitize query for FTS5
	sanitized := sanitizeQuery(query)
	if sanitized == "" {
		return nil, fmt.Errorf("invalid search query")
	}

	results, err := e.db.SearchAdvanced(sanitized, opts.Limit, opts.Extension, opts.PathPrefix,
		opts.CaseSensitive, opts.SearchFilename, opts.SearchContent, opts.SearchPath)
	if err != nil {
		return nil, err
	}

	// Convert to Result type
	output := make([]Result, len(results))
	for i, r := range results {
		output[i] = Result{
			SearchResult:     r,
			FormattedSnippet: formatSnippet(r.Snippet),
		}
	}

	return output, nil
}

// sanitizeQuery prepares a query string for FTS5
func sanitizeQuery(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return ""
	}

	// FTS5 special characters that need escaping
	specialChars := []string{"\"", "'", "(", ")", ":", "^", "-", "+"}
	
	// Replace special characters with spaces
	for _, char := range specialChars {
		query = strings.ReplaceAll(query, char, " ")
	}
	
	// Clean up whitespace
	query = strings.TrimSpace(query)
	if query == "" {
		return ""
	}

	// Split into words and add prefix matching wildcard
	words := strings.Fields(query)
	var terms []string
	for _, word := range words {
		if word == "" {
			continue
		}
		// Add wildcard for prefix matching
		terms = append(terms, word+"*")
	}

	// Use OR to match any of the terms
	return strings.Join(terms, " OR ")
}


// formatSnippet formats the snippet for terminal display
func formatSnippet(snippet string) string {
	// Replace FTS5 highlight markers with ANSI colors
	snippet = strings.ReplaceAll(snippet, ">>>", "\033[1;33m")
	snippet = strings.ReplaceAll(snippet, "<<<", "\033[0m")
	return snippet
}

// FormatResult formats a search result for display
func FormatResult(r Result, showSnippet bool) string {
	var sb strings.Builder
	
	sb.WriteString(fmt.Sprintf("\033[1;36m%s\033[0m", r.Path))
	sb.WriteString("\n")
	
	if showSnippet && r.FormattedSnippet != "" {
		sb.WriteString("  ")
		sb.WriteString(r.FormattedSnippet)
		sb.WriteString("\n")
	}
	
	return sb.String()
}
