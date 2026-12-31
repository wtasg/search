package queryparser

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Sentinel errors returned by query parsing.
var (
	ErrInvalidQuery    = errors.New("invalid search query")
	ErrInvalidOperator = errors.New("invalid search operator")
)

// QueryParser parses a raw user search string into a structured ParsedQuery.
type QueryParser interface {
	Parse(input string) (ParsedQuery, error)
}

// ParsedQuery holds a safely quoted FTS5 expression alongside structured SQL filters.
type ParsedQuery struct {
	FTSQuery                string
	Terms                   []string
	ExcludedTerms           []string
	Extensions              []string
	PathFilters             []string
	MinSize                 *int64
	MinSizeExclusive        bool
	MaxSize                 *int64
	MaxSizeExclusive        bool
	ModifiedAfter           *time.Time
	ModifiedAfterExclusive  bool
	ModifiedBefore          *time.Time
	ModifiedBeforeExclusive bool
}

// HasSearchableChar reports whether s contains at least one letter or digit.
func HasSearchableChar(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// QuoteFTS5Term safely wraps a term in double quotes for SQLite FTS5.
// Internal double quotes are escaped by doubling them per FTS5 syntax.
func QuoteFTS5Term(term string) string {
	escaped := strings.ReplaceAll(term, `"`, `""`)
	return `"` + escaped + `"`
}

// RichParser supports inline filter operators (ext:, path:, size:, modified:),
// negation (-term), exact quoted phrases, and AND-joined bare terms.
type RichParser struct {
	Now func() time.Time
}

// NewRichParser creates a RichParser using time.Now for relative dates.
func NewRichParser() *RichParser {
	return &RichParser{Now: time.Now}
}

// Parse converts input into a ParsedQuery with a safe FTS5 expression and typed filters.
func (p *RichParser) Parse(input string) (ParsedQuery, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ParsedQuery{}, ErrInvalidQuery
	}

	now := time.Now
	if p != nil && p.Now != nil {
		now = p.Now
	}

	tokens := tokenize(trimmed)
	var pq ParsedQuery
	var positives []string
	var negatives []string

	for _, tok := range tokens {
		if tok.quoted {
			appendTerm(&pq, tok, &positives, &negatives)
			continue
		}

		// Inline operator key:value
		if op, val, ok := strings.Cut(tok.text, ":"); ok && isKnownOperator(strings.ToLower(op)) {
			lowerOp := strings.ToLower(op)
			if tok.negated {
				return ParsedQuery{}, fmt.Errorf("%w: negated operator -%s: is not supported", ErrInvalidOperator, lowerOp)
			}
			if err := applyOperator(&pq, lowerOp, val, now()); err != nil {
				return ParsedQuery{}, err
			}
			continue
		}

		appendTerm(&pq, tok, &positives, &negatives)
	}

	if len(positives) == 0 && len(negatives) == 0 &&
		len(pq.Extensions) == 0 && len(pq.PathFilters) == 0 &&
		pq.MinSize == nil && pq.MaxSize == nil &&
		pq.ModifiedAfter == nil && pq.ModifiedBefore == nil {
		return ParsedQuery{}, ErrInvalidQuery
	}

	// Build FTS5 query: require at least one positive term if using NOT,
	// because SQLite FTS5 does not support standalone NOT expressions.
	if len(positives) == 0 && len(negatives) > 0 {
		return ParsedQuery{}, fmt.Errorf("%w: negation requires at least one positive search term", ErrInvalidQuery)
	}

	if len(positives) > 0 {
		expr := strings.Join(positives, " AND ")
		for _, neg := range negatives {
			expr += " NOT " + neg
		}
		pq.FTSQuery = expr
	}

	return pq, nil
}

func appendTerm(pq *ParsedQuery, tok rawToken, positives, negatives *[]string) {
	if !HasSearchableChar(tok.text) {
		return
	}
	q := QuoteFTS5Term(tok.text)
	if tok.negated {
		pq.ExcludedTerms = append(pq.ExcludedTerms, tok.text)
		*negatives = append(*negatives, q)
	} else {
		pq.Terms = append(pq.Terms, tok.text)
		*positives = append(*positives, q)
	}
}

// SplitQuotedTerms splits input on whitespace while preserving double-quoted phrases
// and ignoring leading '-' negation markers (used by simple query sanitization).
func SplitQuotedTerms(input string) []string {
	var terms []string
	var cur strings.Builder
	inQuote := false

	flush := func() {
		tok := strings.TrimSpace(cur.String())
		cur.Reset()
		if tok != "" {
			terms = append(terms, tok)
		}
	}

	for _, r := range input {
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
	return terms
}

type rawToken struct {
	text    string
	quoted  bool
	negated bool
}

func tokenize(input string) []rawToken {
	var tokens []rawToken
	var cur strings.Builder
	inQuote := false
	quoted := false
	negated := false

	flush := func() {
		tok := strings.TrimSpace(cur.String())
		cur.Reset()
		if tok != "" {
			tokens = append(tokens, rawToken{
				text:    tok,
				quoted:  quoted,
				negated: negated,
			})
		}
		quoted = false
		negated = false
	}

	runes := []rune(input)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '"':
			if inQuote {
				quoted = true
				flush()
				inQuote = false
			} else {
				if cur.Len() == 1 && cur.String() == "-" {
					cur.Reset()
					negated = true
				} else if cur.Len() > 0 {
					flush()
				}
				inQuote = true
			}
		case !inQuote && unicode.IsSpace(r):
			flush()
		case !inQuote && r == '-' && cur.Len() == 0 && i+1 < len(runes) && !unicode.IsSpace(runes[i+1]):
			negated = true
		default:
			cur.WriteRune(r)
		}
	}
	if inQuote {
		quoted = true
	}
	flush()
	return tokens
}

func isKnownOperator(op string) bool {
	switch op {
	case "ext", "path", "size", "modified":
		return true
	default:
		return false
	}
}

func applyOperator(pq *ParsedQuery, op, val string, now time.Time) error {
	val = strings.TrimSpace(val)
	if val == "" {
		return fmt.Errorf("%w: %s: requires a value", ErrInvalidOperator, op)
	}

	switch op {
	case "ext":
		added := 0
		for _, part := range strings.Split(val, ",") {
			ext := strings.ToLower(strings.TrimSpace(part))
			if ext == "" || ext == "." {
				continue
			}
			if !strings.HasPrefix(ext, ".") {
				ext = "." + ext
			}
			pq.Extensions = append(pq.Extensions, ext)
			added++
		}
		if added == 0 {
			return fmt.Errorf("%w: ext: requires at least one extension", ErrInvalidOperator)
		}

	case "path":
		pq.PathFilters = append(pq.PathFilters, val)

	case "size":
		cmp, rawSize := splitComparator(val)
		bytes, err := parseByteSize(rawSize)
		if err != nil {
			return fmt.Errorf("%w: invalid size %q: %v", ErrInvalidOperator, val, err)
		}
		switch cmp {
		case ">", ">=":
			if pq.MinSize != nil {
				return fmt.Errorf("%w: duplicate lower bound for size:", ErrInvalidOperator)
			}
			pq.MinSize = &bytes
			pq.MinSizeExclusive = cmp == ">"
		case "<", "<=":
			if pq.MaxSize != nil {
				return fmt.Errorf("%w: duplicate upper bound for size:", ErrInvalidOperator)
			}
			pq.MaxSize = &bytes
			pq.MaxSizeExclusive = cmp == "<"
		default:
			if pq.MinSize != nil || pq.MaxSize != nil {
				return fmt.Errorf("%w: duplicate bound for size:", ErrInvalidOperator)
			}
			pq.MinSize = &bytes
			pq.MaxSize = &bytes
		}

	case "modified":
		cmp, rawVal := splitComparator(val)
		t, isRelative, err := parseTimeBound(rawVal, now)
		if err != nil {
			return fmt.Errorf("%w: invalid modified value %q: %v", ErrInvalidOperator, val, err)
		}
		// For relative durations:
		//   modified:<7d => modified within last 7 days  => after (now - 7d)
		//   modified:>7d => modified more than 7 days ago => before (now - 7d)
		if isRelative {
			switch cmp {
			case "<", "<=":
				if pq.ModifiedAfter != nil {
					return fmt.Errorf("%w: duplicate modified bound", ErrInvalidOperator)
				}
				pq.ModifiedAfter = &t
				pq.ModifiedAfterExclusive = cmp == "<"
			case ">", ">=":
				if pq.ModifiedBefore != nil {
					return fmt.Errorf("%w: duplicate modified bound", ErrInvalidOperator)
				}
				pq.ModifiedBefore = &t
				pq.ModifiedBeforeExclusive = cmp == ">"
			default:
				if pq.ModifiedAfter != nil {
					return fmt.Errorf("%w: duplicate modified bound", ErrInvalidOperator)
				}
				pq.ModifiedAfter = &t
			}
		} else {
			switch cmp {
			case ">", ">=":
				if pq.ModifiedAfter != nil {
					return fmt.Errorf("%w: duplicate modified bound", ErrInvalidOperator)
				}
				pq.ModifiedAfter = &t
				pq.ModifiedAfterExclusive = cmp == ">"
			case "<", "<=":
				if pq.ModifiedBefore != nil {
					return fmt.Errorf("%w: duplicate modified bound", ErrInvalidOperator)
				}
				pq.ModifiedBefore = &t
				pq.ModifiedBeforeExclusive = cmp == "<"
			default:
				if pq.ModifiedAfter != nil {
					return fmt.Errorf("%w: duplicate modified bound", ErrInvalidOperator)
				}
				pq.ModifiedAfter = &t
			}
		}
	}

	return nil
}

func splitComparator(s string) (cmp, rest string) {
	for _, c := range []string{">=", "<=", ">", "<"} {
		if strings.HasPrefix(s, c) {
			return c, strings.TrimSpace(strings.TrimPrefix(s, c))
		}
	}
	return "", s
}

func parseByteSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}

	units := []struct {
		suffix string
		mult   int64
	}{
		{"TB", 1 << 40},
		{"GB", 1 << 30},
		{"MB", 1 << 20},
		{"KB", 1 << 10},
		{"T", 1 << 40},
		{"G", 1 << 30},
		{"M", 1 << 20},
		{"K", 1 << 10},
		{"B", 1},
	}

	mult := int64(1)
	numStr := s
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			mult = u.mult
			numStr = strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			break
		}
	}

	if !strings.ContainsAny(numStr, ".eE") {
		n, err := strconv.ParseInt(numStr, 10, 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("expected non-negative number")
		}
		if n > math.MaxInt64/mult {
			return 0, fmt.Errorf("size overflows int64")
		}
		return n * mult, nil
	}

	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, fmt.Errorf("expected non-negative number")
	}
	scaled := n * float64(mult)
	if math.IsInf(scaled, 0) || scaled > float64(math.MaxInt64) {
		return 0, fmt.Errorf("size overflows int64")
	}
	return int64(scaled), nil
}

func parseTimeBound(s string, now time.Time) (t time.Time, isRelative bool, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false, fmt.Errorf("empty date/duration")
	}

	// Absolute ISO date or RFC3339 timestamp (preserve uppercase T/Z for RFC3339).
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, parseErr := time.Parse(layout, s); parseErr == nil {
			return parsed, false, nil
		}
	}

	// Relative duration: 12h, 7d, 2w, 3m (months ~30d), 1y (~365d)
	lower := strings.ToLower(s)
	last := lower[len(lower)-1]
	if last == 'h' || last == 'd' || last == 'w' || last == 'm' || last == 'y' {
		n, parseErr := strconv.Atoi(lower[:len(lower)-1])
		if parseErr == nil && n >= 0 {
			switch last {
			case 'h':
				return now.Add(-time.Duration(n) * time.Hour), true, nil
			case 'd':
				return now.AddDate(0, 0, -n), true, nil
			case 'w':
				return now.AddDate(0, 0, -n*7), true, nil
			case 'm':
				return now.AddDate(0, -n, 0), true, nil
			case 'y':
				return now.AddDate(-n, 0, 0), true, nil
			}
		}
	}

	return time.Time{}, false, fmt.Errorf("expected duration (e.g. 7d) or YYYY-MM-DD date")
}
