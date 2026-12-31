package queryparser

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestRichParserOperatorsAndTerms(t *testing.T) {
	fixedNow := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	parser := &RichParser{Now: func() time.Time { return fixedNow }}

	pq, err := parser.Parse(`ext:go,.ts path:internal/search size:>1MB size:<5MB modified:<7d "hello world" console.log -deprecated -"old api"`)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	if !reflect.DeepEqual(pq.Extensions, []string{".go", ".ts"}) {
		t.Errorf("Extensions = %+v", pq.Extensions)
	}
	if !reflect.DeepEqual(pq.PathFilters, []string{"internal/search"}) {
		t.Errorf("PathFilters = %+v", pq.PathFilters)
	}
	if pq.MinSize == nil || *pq.MinSize != 1<<20 || !pq.MinSizeExclusive {
		t.Errorf("MinSize = %v (exclusive=%v), want %d (exclusive=true)", pq.MinSize, pq.MinSizeExclusive, 1<<20)
	}
	if pq.MaxSize == nil || *pq.MaxSize != 5<<20 || !pq.MaxSizeExclusive {
		t.Errorf("MaxSize = %v (exclusive=%v), want %d (exclusive=true)", pq.MaxSize, pq.MaxSizeExclusive, 5<<20)
	}
	wantAfter := fixedNow.AddDate(0, 0, -7)
	if pq.ModifiedAfter == nil || !pq.ModifiedAfter.Equal(wantAfter) || !pq.ModifiedAfterExclusive {
		t.Errorf("ModifiedAfter = %v (exclusive=%v), want %v (exclusive=true)", pq.ModifiedAfter, pq.ModifiedAfterExclusive, wantAfter)
	}
	wantFTS := `"hello world" AND "console.log" NOT "deprecated" NOT "old api"`
	if pq.FTSQuery != wantFTS {
		t.Errorf("FTSQuery = %q, want %q", pq.FTSQuery, wantFTS)
	}
}

func TestRichParserAbsoluteDateAndErrors(t *testing.T) {
	fixedNow := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	parser := &RichParser{Now: func() time.Time { return fixedNow }}

	pq, err := parser.Parse("modified:>2026-01-15 TODO")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if pq.ModifiedAfter == nil || !pq.ModifiedAfter.Equal(want) {
		t.Errorf("ModifiedAfter = %v, want %v", pq.ModifiedAfter, want)
	}

	// Malformed operators return ErrInvalidOperator
	for _, bad := range []string{
		"ext:",
		"ext:.",
		"ext:go ext:,",
		"-ext:go",
		"size:>abc",
		"size:NaN",
		"size:+Inf",
		"size:>1MB size:>5MB",
		"modified:notadate",
		"modified:>2026-01-01 modified:>2026-02-01",
		"path:",
	} {
		if _, err := parser.Parse(bad); !errors.Is(err, ErrInvalidOperator) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalidOperator", bad, err)
		}
	}

	// RFC3339 timestamps preserve uppercase T/Z and parse correctly.
	pqRFC, err := parser.Parse("modified:>=2026-01-15T14:30:00Z")
	if err != nil {
		t.Fatalf("Parse RFC3339: %v", err)
	}
	wantRFC := time.Date(2026, 1, 15, 14, 30, 0, 0, time.UTC)
	if pqRFC.ModifiedAfter == nil || !pqRFC.ModifiedAfter.Equal(wantRFC) || pqRFC.ModifiedAfterExclusive {
		t.Errorf("RFC3339 ModifiedAfter = %v (exclusive=%v), want %v (exclusive=false)", pqRFC.ModifiedAfter, pqRFC.ModifiedAfterExclusive, wantRFC)
	}

	// Large integer byte sizes preserve exact precision.
	pqExact, err := parser.Parse("size:>=9007199254740993B")
	if err != nil {
		t.Fatalf("Parse exact size: %v", err)
	}
	if pqExact.MinSize == nil || *pqExact.MinSize != 9007199254740993 {
		t.Errorf("exact MinSize = %v, want 9007199254740993", pqExact.MinSize)
	}

	// Empty / punctuation / standalone negation return ErrInvalidQuery
	for _, bad := range []string{"", "   ", "... ---", "-onlyneg"} {
		if _, err := parser.Parse(bad); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalidQuery", bad, err)
		}
	}
}
