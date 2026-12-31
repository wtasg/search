package privacy

import (
	"strings"
	"testing"
)

func TestDefaultSensitivityFilter(t *testing.T) {
	f := NewDefaultFilter()

	sensitive := []struct {
		name  string
		isDir bool
	}{
		{".ssh", true},
		{".aws", true},
		{".env", false},
		{".env.local", false},
		{"id_rsa", false},
		{"id_ed25519", false},
		{"server.pem", false},
		{"private.key", false},
		{"credentials.json", false},
		{"secrets.yaml", false},
		{"vault.kdbx", false},
	}

	for _, tc := range sensitive {
		if !f.IsSensitive(tc.name, tc.isDir) {
			t.Errorf("expected %q to be sensitive", tc.name)
		}
	}

	safe := []string{"main.go", "README.md", "package.json", "app.ts", "env.example"}
	for _, name := range safe {
		if f.IsSensitive(name, false) {
			t.Errorf("expected %q NOT to be sensitive", name)
		}
	}
}

func TestAllowOverride(t *testing.T) {
	f := NewPatternFilter(DefaultDenyPatterns(), []string{".env.example", "public.pem"})
	if f.IsSensitive(".env.example", false) {
		t.Fatal("expected .env.example allowed by override")
	}
	if f.IsSensitive("public.pem", false) {
		t.Fatal("expected public.pem allowed by override")
	}
	if !f.IsSensitive(".env", false) {
		t.Fatal("expected .env still sensitive")
	}
}

func TestRedactSecrets(t *testing.T) {
	input := "aws=AKIAIOSFODNN7EXAMPLE gh=ghp_1234567890abcdefghij12345 ok=hello"
	got := RedactSecrets(input)
	if strings.Contains(got, "AKIAIOSFODNN7EXAMPLE") || strings.Contains(got, "ghp_1234567890abcdefghij12345") {
		t.Fatalf("expected secrets redacted, got %q", got)
	}
	if !strings.Contains(got, "[REDACTED]") || !strings.Contains(got, "ok=hello") {
		t.Fatalf("unexpected redacted output: %q", got)
	}
}
