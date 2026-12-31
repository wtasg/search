package search

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/wtasg/search/internal/db"
)

// ErrInvalidQuery is returned when a search query has no valid searchable terms.
var ErrInvalidQuery = errors.New("invalid search query")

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
	sanitized := SanitizeQuery(query)
	if sanitized == "" {
		return nil, ErrInvalidQuery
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

// hasSearchableChar reports whether s contains at least one letter or digit.
func hasSearchableChar(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// quoteFTS5Term safely wraps a term in double quotes for FTS5.
// Internal double quotes are escaped by doubling them per FTS5 syntax.
func quoteFTS5Term(term string) string {
	escaped := strings.ReplaceAll(term, `"`, `""`)
	return `"` + escaped + `"`
}

// SanitizeQuery prepares a user query string safely for SQLite FTS5.
// It quotes each term so punctuation (like '.', ':', '-', '(', ')') and
// FTS5 keywords (AND, OR, NOT, NEAR) never cause syntax errors, preserves
// explicit double-quoted phrases, avoids automatic prefix wildcards that break
// words, and joins multiple terms with AND.
func SanitizeQuery(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return ""
	}

	var terms []string
	var cur strings.Builder
	inQuote := false

	flush := func() {
		tok := strings.TrimSpace(cur.String())
		cur.Reset()
		if tok != "" && hasSearchableChar(tok) {
			terms = append(terms, quoteFTS5Term(tok))
		}
	}

	for _, r := range query {
		switch {
		case r == '"':
			if inQuote {
				flush()
				inQuote = false
			} else {
				flush()
				inQuote = true
			}
		case !inQuote && unicode.IsSpace(r):
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()

	if len(terms) == 0 {
		return ""
	}

	return strings.Join(terms, " AND ")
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
