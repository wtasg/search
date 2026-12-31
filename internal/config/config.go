package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrInvalidConfig is returned when a configuration file or env var fails validation.
var ErrInvalidConfig = errors.New("invalid configuration")

// Config holds user-configurable defaults loaded from config.toml and env vars.
type Config struct {
	DBPath      string
	Roots       []string
	Excludes    []string
	MaxFileSize int64
	ServeHost   string
	ServePort   int
	APIHost     string
	APIPort     int
	Features    map[string]bool
}

// ConfigProvider abstracts configuration loading for testability and decoupling.
type ConfigProvider interface {
	Load() (Config, error)
}

// DefaultConfig returns safe baseline defaults.
func DefaultConfig() Config {
	return Config{
		MaxFileSize: 1 << 20, // 1 MiB
		ServeHost:   "127.0.0.1",
		ServePort:   7979,
		APIHost:     "127.0.0.1",
		APIPort:     7997,
		Features:    make(map[string]bool),
	}
}

// DefaultPath returns the XDG config file path ($XDG_CONFIG_HOME/search/config.toml
// or ~/.config/search/config.toml).
func DefaultPath() string {
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(xdg, "search", "config.toml")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "search", "config.toml")
	}
	return filepath.Join(home, ".config", "search", "config.toml")
}

// FileProvider loads configuration from a TOML file on disk.
// If the file does not exist, DefaultConfig is returned without error.
type FileProvider struct {
	Path string
}

// NewFileProvider returns a ConfigProvider reading from path.
func NewFileProvider(path string) *FileProvider {
	return &FileProvider{Path: path}
}

// Load reads and parses the TOML configuration file, merging it onto DefaultConfig.
func (p *FileProvider) Load() (Config, error) {
	cfg := DefaultConfig()
	if p == nil || strings.TrimSpace(p.Path) == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(p.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %q: %w", p.Path, err)
	}
	return ParseTOML(data)
}

// ApplyEnv overlays environment variable settings onto c.
// Supported variables: SEARCH_DB_PATH, SEARCH_MAX_FILE_SIZE, SEARCH_EXCLUDES,
// SEARCH_SERVE_HOST, SEARCH_SERVE_PORT, SEARCH_API_HOST, SEARCH_API_PORT.
func (c *Config) ApplyEnv(getenv func(string) string) error {
	if getenv == nil {
		getenv = os.Getenv
	}
	if v := strings.TrimSpace(getenv("SEARCH_DB_PATH")); v != "" {
		c.DBPath = v
	}
	if v := strings.TrimSpace(getenv("SEARCH_EXCLUDES")); v != "" {
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		c.Excludes = out
	}
	if v := strings.TrimSpace(getenv("SEARCH_MAX_FILE_SIZE")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return fmt.Errorf("%w: SEARCH_MAX_FILE_SIZE=%q", ErrInvalidConfig, v)
		}
		c.MaxFileSize = n
	}
	if v := strings.TrimSpace(getenv("SEARCH_SERVE_HOST")); v != "" {
		c.ServeHost = v
	}
	if v := strings.TrimSpace(getenv("SEARCH_SERVE_PORT")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("%w: SEARCH_SERVE_PORT=%q", ErrInvalidConfig, v)
		}
		c.ServePort = n
	}
	if v := strings.TrimSpace(getenv("SEARCH_API_HOST")); v != "" {
		c.APIHost = v
	}
	if v := strings.TrimSpace(getenv("SEARCH_API_PORT")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("%w: SEARCH_API_PORT=%q", ErrInvalidConfig, v)
		}
		c.APIPort = n
	}
	return nil
}

// ParseTOML parses a minimal TOML subset (comments, sections, strings, ints,
// bools, and string arrays) merged onto DefaultConfig.
func ParseTOML(data []byte) (Config, error) {
	cfg := DefaultConfig()
	section := ""

	lines := strings.Split(string(data), "\n")
	for idx, rawLine := range lines {
		lineNum := idx + 1
		line := strings.TrimSpace(stripComment(rawLine))
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return cfg, fmt.Errorf("%w: line %d: expected key = value", ErrInvalidConfig, lineNum)
		}
		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.TrimSpace(val)

		if err := applyEntry(&cfg, section, key, val, lineNum); err != nil {
			return cfg, err
		}
	}

	return cfg, nil
}

func applyEntry(cfg *Config, section, key, val string, lineNum int) error {
	switch section {
	case "":
		switch key {
		case "db_path", "db":
			s, err := parseString(val)
			if err != nil {
				return fmt.Errorf("%w: line %d (%s): %v", ErrInvalidConfig, lineNum, key, err)
			}
			cfg.DBPath = s
		case "roots":
			arr, err := parseStringArray(val)
			if err != nil {
				return fmt.Errorf("%w: line %d (%s): %v", ErrInvalidConfig, lineNum, key, err)
			}
			cfg.Roots = arr
		case "excludes":
			arr, err := parseStringArray(val)
			if err != nil {
				return fmt.Errorf("%w: line %d (%s): %v", ErrInvalidConfig, lineNum, key, err)
			}
			cfg.Excludes = arr
		case "max_file_size", "max_size":
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				return fmt.Errorf("%w: line %d (%s): invalid integer %q", ErrInvalidConfig, lineNum, key, val)
			}
			cfg.MaxFileSize = n
		default:
			return fmt.Errorf("%w: line %d: unknown key %q", ErrInvalidConfig, lineNum, key)
		}

	case "server", "serve":
		return applyHostPort(section, key, val, lineNum, &cfg.ServeHost, &cfg.ServePort)

	case "api":
		return applyHostPort(section, key, val, lineNum, &cfg.APIHost, &cfg.APIPort)

	case "features":
		b, err := strconv.ParseBool(strings.ToLower(val))
		if err != nil {
			return fmt.Errorf("%w: line %d (features.%s): invalid bool %q", ErrInvalidConfig, lineNum, key, val)
		}
		cfg.Features[key] = b

	default:
		return fmt.Errorf("%w: line %d: unknown section [%s]", ErrInvalidConfig, lineNum, section)
	}
	return nil
}

func applyHostPort(section, key, val string, lineNum int, host *string, port *int) error {
	switch key {
	case "host":
		s, err := parseString(val)
		if err != nil {
			return fmt.Errorf("%w: line %d (%s.host): %v", ErrInvalidConfig, lineNum, section, err)
		}
		*host = s
	case "port":
		n, err := strconv.Atoi(val)
		if err != nil {
			return fmt.Errorf("%w: line %d (%s.port): invalid integer %q", ErrInvalidConfig, lineNum, section, val)
		}
		*port = n
	default:
		return fmt.Errorf("%w: line %d: unknown key %q in [%s]", ErrInvalidConfig, lineNum, key, section)
	}
	return nil
}

func stripComment(line string) string {
	inQuotes := false
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuotes {
			if c == '\\' && i+1 < len(line) {
				i++
				continue
			}
			if c == quote {
				inQuotes = false
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuotes = true
			quote = c
			continue
		}
		if c == '#' {
			return line[:i]
		}
	}
	return line
}

func parseString(val string) (string, error) {
	if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
		return strconv.Unquote(val)
	}
	if len(val) >= 2 && val[0] == '\'' && val[len(val)-1] == '\'' {
		return val[1 : len(val)-1], nil
	}
	return "", fmt.Errorf("expected quoted string, got %q", val)
}

func parseStringArray(val string) ([]string, error) {
	val = strings.TrimSpace(val)
	if !strings.HasPrefix(val, "[") || !strings.HasSuffix(val, "]") {
		return nil, fmt.Errorf("expected string array, got %q", val)
	}
	inner := strings.TrimSpace(val[1 : len(val)-1])
	if inner == "" {
		return nil, nil
	}

	var out []string
	var cur strings.Builder
	inQuotes := false
	var quote byte

	flush := func() error {
		tok := strings.TrimSpace(cur.String())
		cur.Reset()
		if tok == "" {
			return nil
		}
		s, err := parseString(tok)
		if err != nil {
			return err
		}
		out = append(out, s)
		return nil
	}

	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if inQuotes {
			cur.WriteByte(c)
			if c == '\\' && i+1 < len(inner) {
				i++
				cur.WriteByte(inner[i])
				continue
			}
			if c == quote {
				inQuotes = false
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuotes = true
			quote = c
			cur.WriteByte(c)
			continue
		}
		if c == ',' {
			if err := flush(); err != nil {
				return nil, err
			}
			continue
		}
		cur.WriteByte(c)
	}
	if inQuotes {
		return nil, fmt.Errorf("unterminated string in array")
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return out, nil
}
