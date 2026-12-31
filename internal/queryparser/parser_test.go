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
	if pq.MinSize == nil || *pq.MinSize != 1<<20 {
		t.Errorf("MinSize = %v, want %d", pq.MinSize, 1<<20)
	}
	if pq.MaxSize == nil || *pq.MaxSize != 5<<20 {
		t.Errorf("MaxSize = %v, want %d", pq.MaxSize, 5<<20)
	}
	wantAfter := fixedNow.AddDate(0, 0, -7)
	if pq.ModifiedAfter == nil || !pq.ModifiedAfter.Equal(wantAfter) {
		t.Errorf("ModifiedAfter = %v, want %v", pq.ModifiedAfter, wantAfter)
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
	for _, bad := range []string{"ext:", "size:>abc", "modified:notadate", "path:"} {
		if _, err := parser.Parse(bad); !errors.Is(err, ErrInvalidOperator) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalidOperator", bad, err)
		}
	}

	// Empty / punctuation / standalone negation return ErrInvalidQuery
	for _, bad := range []string{"", "   ", "... ---", "-onlyneg"} {
		if _, err := parser.Parse(bad); !errors.Is(err, ErrInvalidQuery) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalidQuery", bad, err)
		}
	}
}
