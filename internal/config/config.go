package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds user-configurable defaults loaded from config.toml.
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
			return cfg, fmt.Errorf("config line %d: expected key = value", lineNum)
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
				return fmt.Errorf("config line %d (%s): %w", lineNum, key, err)
			}
			cfg.DBPath = s
		case "roots":
			arr, err := parseStringArray(val)
			if err != nil {
				return fmt.Errorf("config line %d (%s): %w", lineNum, key, err)
			}
			cfg.Roots = arr
		case "excludes":
			arr, err := parseStringArray(val)
			if err != nil {
				return fmt.Errorf("config line %d (%s): %w", lineNum, key, err)
			}
			cfg.Excludes = arr
		case "max_file_size", "max_size":
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil {
				return fmt.Errorf("config line %d (%s): invalid integer %q", lineNum, key, val)
			}
			cfg.MaxFileSize = n
		default:
			return fmt.Errorf("config line %d: unknown key %q", lineNum, key)
		}

	case "server", "serve":
		switch key {
		case "host":
			s, err := parseString(val)
			if err != nil {
				return fmt.Errorf("config line %d (server.host): %w", lineNum, err)
			}
			cfg.ServeHost = s
		case "port":
			n, err := strconv.Atoi(val)
			if err != nil {
				return fmt.Errorf("config line %d (server.port): invalid integer %q", lineNum, val)
			}
			cfg.ServePort = n
		default:
			return fmt.Errorf("config line %d: unknown key %q in [%s]", lineNum, key, section)
		}

	case "api":
		switch key {
		case "host":
			s, err := parseString(val)
			if err != nil {
				return fmt.Errorf("config line %d (api.host): %w", lineNum, err)
			}
			cfg.APIHost = s
		case "port":
			n, err := strconv.Atoi(val)
			if err != nil {
				return fmt.Errorf("config line %d (api.port): invalid integer %q", lineNum, val)
			}
			cfg.APIPort = n
		default:
			return fmt.Errorf("config line %d: unknown key %q in [%s]", lineNum, key, section)
		}

	case "features":
		b, err := strconv.ParseBool(strings.ToLower(val))
		if err != nil {
			return fmt.Errorf("config line %d (features.%s): invalid bool %q", lineNum, key, val)
		}
		cfg.Features[key] = b

	default:
		return fmt.Errorf("config line %d: unknown section [%s]", lineNum, section)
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

	parts := strings.Split(inner, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s, err := parseString(strings.TrimSpace(p))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
