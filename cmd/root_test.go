package cmd

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFormatProgressDescription(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{"empty", ""},
		{"short", "/a/b/main.go"},
		{"exact fit", "/dir/" + strings.Repeat("a", progressDescWidth-len("Indexing: "))},
		{"long filename", "/dir/" + strings.Repeat("x", 100) + ".txt"},
		{"multibyte utf8", "/dir/文档_" + strings.Repeat("é", 60) + ".pdf"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatProgressDescription(tt.file, progressDescWidth)
			if n := utf8.RuneCountInString(got); n != progressDescWidth {
				t.Errorf("formatProgressDescription(%q) rune width = %d, want %d (got %q)", tt.file, n, progressDescWidth, got)
			}
			if !strings.HasPrefix(got, "Indexing: ") {
				t.Errorf("expected prefix 'Indexing: ', got %q", got)
			}
		})
	}
}
