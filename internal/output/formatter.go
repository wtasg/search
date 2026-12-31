package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// SearchResultItem is a presentation-neutral search hit.
type SearchResultItem struct {
	Path      string  `json:"path"`
	Name      string  `json:"name"`
	Extension string  `json:"extension"`
	Size      int64   `json:"size"`
	Snippet   string  `json:"snippet"`
	Rank      float64 `json:"rank"`
}

// StatusPayload holds structured status output for CLI formatting.
type StatusPayload struct {
	DatabasePath   string           `json:"databasePath"`
	TotalFiles     int64            `json:"totalFiles"`
	FilesSize      int64            `json:"filesSize"`
	FilesSizeHuman string           `json:"filesSizeHuman"`
	IndexSize      int64            `json:"indexSize"`
	IndexSizeHuman string           `json:"indexSizeHuman"`
	LastIndexed    string           `json:"lastIndexed,omitempty"`
	Extensions     map[string]int64 `json:"extensions,omitempty"`
	Features       []FeatureState   `json:"features,omitempty"`
}

// FeatureState mirrors a feature flag's resolved state for JSON output.
type FeatureState struct {
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
}

// IndexPayload holds structured indexing summary output.
type IndexPayload struct {
	Path           string           `json:"path"`
	TotalFiles     int64            `json:"totalFiles"`
	IndexedFiles   int64            `json:"indexedFiles"`
	SkippedFiles   int64            `json:"skippedFiles"`
	Errors         int64            `json:"errors"`
	ErrorCounts    map[string]int64 `json:"errorCounts,omitempty"`
	FilesSize      int64            `json:"filesSize"`
	FilesSizeHuman string           `json:"filesSizeHuman"`
	IndexSize      int64            `json:"indexSize"`
	IndexSizeHuman string           `json:"indexSizeHuman"`
	PrunedFiles    int64            `json:"prunedFiles"`
}

// OutputFormatter renders CLI payloads to a writer.
type OutputFormatter interface {
	WriteJSON(w io.Writer, value any) error
}

// JSONFormatter writes clean indented JSON with no ANSI escapes.
type JSONFormatter struct{}

// WriteJSON encodes value as indented JSON terminated by a newline.
func (JSONFormatter) WriteJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

// FormatFeatureFlagsText formats feature flags for terminal status output.
func FormatFeatureFlagsText(flags []FeatureState) string {
	if len(flags) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\033[1mFeature flags:\033[0m\n")
	for _, f := range flags {
		state := "off"
		if f.Enabled {
			state = "on"
		}
		fmt.Fprintf(&b, "  %-15s %-4s (%s)\n", f.Name, state, f.Source)
	}
	return b.String()
}
