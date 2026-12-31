package cmd

import (
	"strings"
	"testing"

	"github.com/rivo/uniseg"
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
		{"multibyte cjk utf8", "/dir/文档_" + strings.Repeat("é", 60) + ".pdf"},
		{"wide cjk and emoji", "/dir/文档_" + strings.Repeat("文", 30) + "🚀.pdf"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatProgressDescription(tt.file, progressDescWidth)
			if w := uniseg.StringWidth(got); w != progressDescWidth {
				t.Errorf("formatProgressDescription(%q) display width = %d, want %d (got %q)", tt.file, w, progressDescWidth, got)
			}
			if !strings.HasPrefix(got, "Indexing: ") {
				t.Errorf("expected prefix 'Indexing: ', got %q", got)
			}
		})
	}
}
