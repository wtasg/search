package scanner

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type gitignoreRule struct {
	negated  bool
	dirOnly  bool
	anchored bool
	re       *regexp.Regexp
}

type gitignoreScope struct {
	dir   string
	rules []gitignoreRule
}

type gitignoreMatcher struct {
	scopes []gitignoreScope
}

// pushDir loads a .gitignore file from dir if present and updates the active scope stack.
func (m *gitignoreMatcher) pushDir(dir string) {
	// Pop scopes that are no longer ancestors of dir.
	for len(m.scopes) > 0 {
		top := m.scopes[len(m.scopes)-1].dir
		if dir == top || isSubpath(top, dir) {
			break
		}
		m.scopes = m.scopes[:len(m.scopes)-1]
	}

	path := filepath.Join(dir, ".gitignore")
	rules := parseGitignoreFile(path)
	if len(rules) > 0 {
		m.scopes = append(m.scopes, gitignoreScope{dir: dir, rules: rules})
	}
}

// isIgnored reports whether path (relative to active .gitignore scopes) is ignored.
func (m *gitignoreMatcher) isIgnored(path string, isDir bool) bool {
	if len(m.scopes) == 0 {
		return false
	}

	ignored := false
	for _, scope := range m.scopes {
		if path == scope.dir || !isSubpath(scope.dir, path) {
			continue
		}
		rel, err := filepath.Rel(scope.dir, path)
		if err != nil {
			continue
		}
		rel = filepath.ToSlash(rel)
		base := filepath.Base(path)

		for _, r := range scope.rules {
			if r.dirOnly && !isDir {
				continue
			}
			target := base
			if r.anchored {
				target = rel
			}
			if r.re.MatchString(target) {
				ignored = !r.negated
			}
		}
	}
	return ignored
}

func isSubpath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func parseGitignoreFile(path string) []gitignoreRule {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	var rules []gitignoreRule
	s := bufio.NewScanner(f)
	for s.Scan() {
		if r, ok := parseGitignoreLine(s.Text()); ok {
			rules = append(rules, r)
		}
	}
	return rules
}

func parseGitignoreLine(line string) (gitignoreRule, bool) {
	// Trim trailing unescaped spaces.
	line = trimTrailingUnescapedSpaces(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return gitignoreRule{}, false
	}

	var r gitignoreRule
	if strings.HasPrefix(line, "!") {
		r.negated = true
		line = line[1:]
	} else if strings.HasPrefix(line, `\#`) || strings.HasPrefix(line, `\!`) {
		line = line[1:]
	}

	if line == "" {
		return gitignoreRule{}, false
	}

	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	if line == "" {
		return gitignoreRule{}, false
	}

	if strings.Contains(line, "/") {
		r.anchored = true
		line = strings.TrimPrefix(line, "/")
	}

	re, err := globToRegexp(line)
	if err != nil {
		return gitignoreRule{}, false
	}
	r.re = re
	return r, true
}

func trimTrailingUnescapedSpaces(s string) string {
	end := len(s)
	for end > 0 && (s[end-1] == ' ' || s[end-1] == '\r') {
		if s[end-1] == ' ' && end >= 2 && s[end-2] == '\\' {
			break
		}
		end--
	}
	return s[:end]
}

// globToRegexp converts a gitignore glob pattern into an anchored regexp.
func globToRegexp(pattern string) (*regexp.Regexp, error) {
	runes := []rune(pattern)
	var b strings.Builder
	b.WriteString("^")

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch r {
		case '\\':
			if i+1 < len(runes) {
				i++
				b.WriteString(regexp.QuoteMeta(string(runes[i])))
			} else {
				b.WriteString(`\\`)
			}
		case '*':
			if i+1 < len(runes) && runes[i+1] == '*' {
				prevIsSegmentBoundary := i == 0 || runes[i-1] == '/'
				switch {
				case prevIsSegmentBoundary && i+2 < len(runes) && runes[i+2] == '/':
					// A full "**/" segment matches zero or more directories.
					i += 2
					b.WriteString(`(?:.*/)?`)
				case i > 0 && runes[i-1] == '/' && i+2 == len(runes):
					// A trailing "/**" matches everything inside the directory.
					i++
					b.WriteString(`.*`)
				default:
					// Consecutive asterisks not forming a full "**" path
					// segment behave like regular single asterisks.
					for i+1 < len(runes) && runes[i+1] == '*' {
						i++
					}
					b.WriteString(`[^/]*`)
				}
			} else {
				b.WriteString(`[^/]*`)
			}
		case '?':
			b.WriteString(`[^/]`)
		case '[':
			j := i + 1
			if j < len(runes) && (runes[j] == '!' || runes[j] == '^') {
				j++
			}
			if j < len(runes) && runes[j] == ']' {
				j++
			}
			for j < len(runes) && runes[j] != ']' {
				j++
			}
			if j >= len(runes) {
				b.WriteString(`\[`)
			} else {
				cls := string(runes[i+1 : j])
				if strings.HasPrefix(cls, "!") {
					cls = "^" + cls[1:]
				}
				b.WriteString("[")
				b.WriteString(cls)
				b.WriteString("]")
				i = j
			}
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}

	b.WriteString("$")
	return regexp.Compile(b.String())
}
