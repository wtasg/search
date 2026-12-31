package privacy

import (
	"path/filepath"
	"regexp"
	"strings"
)

// SensitivityFilter identifies credential/secret files and directories that
// should be excluded from indexing by default.
type SensitivityFilter interface {
	IsSensitive(name string, isDir bool) bool
	Patterns() []string
}

// DefaultDenyPatterns returns baseline sensitive directory and file patterns
// distinct from .gitignore and general cache excludes.
func DefaultDenyPatterns() []string {
	return []string{
		// Credential & key directories
		".ssh",
		".gnupg",
		".aws",
		".kube",
		".azure",
		".password-store",
		// Environment & credential files
		".env",
		".env.*",
		".netrc",
		".npmrc",
		".pypirc",
		"credentials",
		"credentials.json",
		"secrets.json",
		"secrets.yaml",
		"secrets.yml",
		// Private keys, certificates & keystores
		"id_rsa",
		"id_dsa",
		"id_ecdsa",
		"id_ed25519",
		"*.pem",
		"*.key",
		"*.p12",
		"*.pfx",
		"*.kdbx",
		"*.keystore",
		"*.jks",
	}
}

// PatternFilter matches basenames against deny patterns, honoring explicit allow overrides.
type PatternFilter struct {
	deny  []string
	allow []string
}

// NewDefaultFilter returns a PatternFilter populated with DefaultDenyPatterns.
func NewDefaultFilter() *PatternFilter {
	return NewPatternFilter(DefaultDenyPatterns(), nil)
}

// NewPatternFilter constructs a PatternFilter with explicit deny and allow lists.
func NewPatternFilter(deny, allow []string) *PatternFilter {
	return &PatternFilter{
		deny:  append([]string{}, deny...),
		allow: append([]string{}, allow...),
	}
}

// IsSensitive reports whether basename name matches a deny pattern and is not allowed.
func (f *PatternFilter) IsSensitive(name string, _ bool) bool {
	if f == nil || name == "" {
		return false
	}
	lower := strings.ToLower(name)
	for _, pattern := range f.allow {
		if matched, _ := filepath.Match(strings.ToLower(pattern), lower); matched {
			return false
		}
	}
	for _, pattern := range f.deny {
		if matched, _ := filepath.Match(strings.ToLower(pattern), lower); matched {
			return true
		}
	}
	return false
}

// Patterns returns a copy of the active deny patterns.
func (f *PatternFilter) Patterns() []string {
	if f == nil {
		return nil
	}
	return append([]string{}, f.deny...)
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{20,}\b`),
}

// RedactSecrets replaces common high-entropy secret/key formats with [REDACTED].
func RedactSecrets(content string) string {
	out := content
	for _, re := range secretPatterns {
		out = re.ReplaceAllString(out, "[REDACTED]")
	}
	return out
}
