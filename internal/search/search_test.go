package search

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wtasg/search/internal/db"
)

func TestSanitizeQuery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty string",
			input: "",
			want:  "",
		},
		{
			name:  "whitespace only",
			input: "   \t  ",
			want:  "",
		},
		{
			name:  "punctuation only",
			input: "... () --- :::",
			want:  "",
		},
		{
			name:  "dotted identifier",
			input: "console.log",
			want:  `"console.log"`,
		},
		{
			name:  "single word has no prefix wildcard",
			input: "log",
			want:  `"log"`,
		},
		{
			name:  "multiple words joined with AND",
			input: "hello world",
			want:  `"hello" AND "world"`,
		},
		{
			name:  "explicit quoted phrase preserved",
			input: `"hello world"`,
			want:  `"hello world"`,
		},
		{
			name:  "FTS5 keywords quoted safely",
			input: "foo AND OR NOT NEAR bar",
			want:  `"foo" AND "AND" AND "OR" AND "NOT" AND "NEAR" AND "bar"`,
		},
		{
			name:  "mixed special chars",
			input: "func(a: b) + c-d * e^f",
			want:  `"func(a:" AND "b)" AND "c-d" AND "e^f"`,
		},
		{
			name:  "dotted identifier with keyword",
			input: "console.log error",
			want:  `"console.log" AND "error"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SanitizeQuery(tt.input)
			if got != tt.want {
				t.Errorf("SanitizeQuery(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestEngineQueryBehavior(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")
	database, err := db.New(dbPath)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer database.Close()

	docs := []struct {
		path    string
		name    string
		content string
	}{
		{"/a.js", "a.js", "console.log('hello world');"},
		{"/b.txt", "b.txt", "only hello here"},
		{"/c.txt", "c.txt", "only world here"},
		{"/d.txt", "d.txt", "user login and logout page"},
		{"/e.txt", "e.txt", "write a log entry"},
	}

	for _, d := range docs {
		id, err := database.UpsertFile(&db.FileRecord{
			Path:        d.path,
			Name:        d.name,
			Extension:   filepath.Ext(d.name),
			Size:        int64(len(d.content)),
			ModifiedAt:  time.Now(),
			ContentHash: d.path,
		})
		if err != nil {
			t.Fatalf("UpsertFile(%s): %v", d.path, err)
		}
		if err := database.UpdateFTSContent(id, d.path, d.name, d.content); err != nil {
			t.Fatalf("UpdateFTSContent(%s): %v", d.path, err)
		}
	}

	engine := New(database)
	opts := DefaultOptions()

	t.Run("console.log does not fail and matches", func(t *testing.T) {
		results, err := engine.Query("console.log", opts)
		if err != nil {
			t.Fatalf("unexpected error for console.log: %v", err)
		}
		if len(results) != 1 || results[0].Path != "/a.js" {
			t.Errorf("got %+v, want only /a.js", results)
		}
	})

	t.Run("multi-word query requires all words", func(t *testing.T) {
		results, err := engine.Query("hello world", opts)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 1 || results[0].Path != "/a.js" {
			t.Errorf("got %+v, want only /a.js", results)
		}
	})

	t.Run("single word does not match prefix variants like login/logout", func(t *testing.T) {
		results, err := engine.Query("log", opts)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got := map[string]bool{}
		for _, r := range results {
			got[r.Path] = true
		}
		if !got["/a.js"] || !got["/e.txt"] {
			t.Errorf("expected /a.js and /e.txt, got %+v", got)
		}
		if got["/d.txt"] {
			t.Errorf("should not match /d.txt (login/logout) for query 'log', got %+v", got)
		}
	})

	t.Run("punctuation only returns ErrInvalidQuery", func(t *testing.T) {
		_, err := engine.Query("... ---", opts)
		if !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("got error %v, want ErrInvalidQuery", err)
		}
	})

	t.Run("column filter applies to all AND terms", func(t *testing.T) {
		filenameOnly := Options{
			Limit:          20,
			SearchFilename: true,
			SearchContent:  false,
			SearchPath:     false,
		}
		// /a.js has name "a.js" and content "console.log('hello world');".
		// With only filename enabled, "a hello" must NOT match because "hello" is only in content.
		results, err := engine.Query("a hello", filenameOnly)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 0 {
			t.Errorf("expected 0 results when content search is disabled, got %+v", results)
		}
	})
}

func TestEngineQuerySyntaxIntegration(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.New(filepath.Join(tmpDir, "syntax.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	docs := []struct {
		path    string
		name    string
		ext     string
		size    int64
		content string
	}{
		{"/proj/cmd/main.go", "main.go", ".go", 500, "hello world handler"},
		{"/proj/cmd/old.go", "old.go", ".go", 500, "hello world deprecated"},
		{"/proj/web/app.ts", "app.ts", ".ts", 500, "hello world frontend"},
		{"/proj/cmd/tiny.go", "tiny.go", ".go", 10, "hello world small"},
	}

	for _, d := range docs {
		id, err := database.UpsertFile(&db.FileRecord{
			Path:        d.path,
			Name:        d.name,
			Extension:   d.ext,
			Size:        d.size,
			ModifiedAt:  time.Now(),
			ContentHash: d.path,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := database.UpdateFTSContent(id, d.path, d.name, d.content); err != nil {
			t.Fatal(err)
		}
	}

	engine := New(database)
	opts := DefaultOptions()
	opts.UseQuerySyntax = true

	hits, err := engine.Query("ext:go path:cmd/ size:>100 hello -deprecated", opts)
	if err != nil {
		t.Fatalf("Query with syntax: %v", err)
	}
	if len(hits) != 1 || hits[0].Path != "/proj/cmd/main.go" {
		t.Fatalf("expected only /proj/cmd/main.go, got %+v", hits)
	}

	if _, err := engine.Query("size:>notanumber", opts); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("expected ErrInvalidQuery for bad size operator, got %v", err)
	}
}
