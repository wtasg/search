package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseTOMLAndFileProvider(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")

	// Missing file returns defaults without error
	cfg, err := NewFileProvider(cfgPath).Load()
	if err != nil {
		t.Fatalf("missing config should return defaults: %v", err)
	}
	if cfg.ServeHost != "127.0.0.1" || cfg.ServePort != 7979 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	content := `# Search config
db_path = "/tmp/custom.db"
roots = ["/home/user/code", "/home/user/docs"]
excludes = [".cache", "node_modules"] # inline comment
max_file_size = 2097152

[server]
host = "127.0.0.1"
port = 8080

[api]
host = "127.0.0.1"
port = 9090

[features]
react_ui = true
api_auth_token = false
`
	if err := os.WriteFile(cfgPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err = NewFileProvider(cfgPath).Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DBPath != "/tmp/custom.db" {
		t.Errorf("DBPath = %q", cfg.DBPath)
	}
	if !reflect.DeepEqual(cfg.Roots, []string{"/home/user/code", "/home/user/docs"}) {
		t.Errorf("Roots = %+v", cfg.Roots)
	}
	if !reflect.DeepEqual(cfg.Excludes, []string{".cache", "node_modules"}) {
		t.Errorf("Excludes = %+v", cfg.Excludes)
	}
	if cfg.MaxFileSize != 2097152 {
		t.Errorf("MaxFileSize = %d", cfg.MaxFileSize)
	}
	if cfg.ServePort != 8080 || cfg.APIPort != 9090 {
		t.Errorf("ports = (%d, %d)", cfg.ServePort, cfg.APIPort)
	}
	if !cfg.Features["react_ui"] || cfg.Features["api_auth_token"] {
		t.Errorf("Features = %+v", cfg.Features)
	}
}

func TestParseTOMLRejectsInvalidInput(t *testing.T) {
	if _, err := ParseTOML([]byte(`unknown_key = "x"`)); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown key, got %v", err)
	}
	if _, err := ParseTOML([]byte("[bad_section]\na = 1")); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown section, got %v", err)
	}
	if _, err := ParseTOML([]byte("[features]\nreact_ui = maybe")); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for invalid bool, got %v", err)
	}
}

func TestParseStringArrayHandlesQuotedCommas(t *testing.T) {
	cfg, err := ParseTOML([]byte(`excludes = ["a,b", 'c,d', "plain"]`))
	if err != nil {
		t.Fatalf("ParseTOML: %v", err)
	}
	want := []string{"a,b", "c,d", "plain"}
	if !reflect.DeepEqual(cfg.Excludes, want) {
		t.Fatalf("Excludes = %+v, want %+v", cfg.Excludes, want)
	}
}

func TestApplyEnvPrecedence(t *testing.T) {
	cfg, err := ParseTOML([]byte(`
db_path = "/from/file.db"
max_file_size = 1024
[server]
port = 8080
`))
	if err != nil {
		t.Fatalf("ParseTOML: %v", err)
	}
	env := map[string]string{
		"SEARCH_DB_PATH":    "/from/env.db",
		"SEARCH_SERVE_PORT": "8888",
		"SEARCH_EXCLUDES":   ".cache, dist",
	}
	if err := cfg.ApplyEnv(func(k string) string { return env[k] }); err != nil {
		t.Fatalf("ApplyEnv: %v", err)
	}
	if cfg.DBPath != "/from/env.db" || cfg.ServePort != 8888 || cfg.MaxFileSize != 1024 {
		t.Fatalf("unexpected cfg after env: %+v", cfg)
	}
	if !reflect.DeepEqual(cfg.Excludes, []string{".cache", "dist"}) {
		t.Fatalf("unexpected Excludes: %+v", cfg.Excludes)
	}

	if err := cfg.ApplyEnv(func(k string) string {
		if k == "SEARCH_API_PORT" {
			return "nope"
		}
		return ""
	}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for bad port, got %v", err)
	}
}

func TestDefaultPathUsesXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/custom/xdg")
	want := filepath.Join("/custom/xdg", "search", "config.toml")
	if got := DefaultPath(); got != want {
		t.Errorf("DefaultPath() = %q, want %q", got, want)
	}
}
