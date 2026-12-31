package features

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

// Sentinel errors returned by Registry operations and ParseBool.
var (
	ErrUnknownFlag = errors.New("unknown feature flag")
	ErrInvalidBool = errors.New("invalid boolean value")
)

// Built-in feature flag names.
const (
	FlagReactUI           = "react_ui"
	FlagAPIAuthToken      = "api_auth_token"
	FlagAllowExternalBind = "allow_external_bind"
	FlagSecretRedaction   = "secret_redaction"
	FlagEncryptedDB       = "encrypted_db"
	FlagParallelIndexer   = "parallel_indexer"
	FlagMtimeFastPath     = "mtime_fast_path"
	FlagQuerySyntax       = "query_syntax"
)

// Feature flag resolution sources.
const (
	SourceDefault = "default"
	SourceConfig  = "config"
	SourceEnv     = "env"
	SourceCLI     = "cli"
)

// Flag describes a single feature flag and its safe default.
type Flag struct {
	Name        string
	Description string
	Default     bool
	EnvVar      string
}

// State captures a flag definition along with its resolved value and source.
type State struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Source      string `json:"source"`
}

type entry struct {
	flag    Flag
	enabled bool
	source  string
}

// Registry tracks registered feature flags and resolves overrides with clear
// precedence: defaults < config map < environment variables < explicit CLI overrides.
type Registry struct {
	mu      sync.RWMutex
	entries map[string]*entry
}

// NewRegistry creates an empty feature-flag registry.
func NewRegistry() *Registry {
	return &Registry{
		entries: make(map[string]*entry),
	}
}

// NewDefaultRegistry returns a registry pre-populated with built-in flags.
func NewDefaultRegistry() *Registry {
	reg := NewRegistry()
	reg.Register(Flag{
		Name:        FlagReactUI,
		Description: "Enable the optional React + Vite + @wtasnorg/ui web client",
		Default:     false,
		EnvVar:      "SEARCH_FEATURE_REACT_UI",
	})
	reg.Register(Flag{
		Name:        FlagAPIAuthToken,
		Description: "Require Bearer token authentication on local HTTP API servers",
		Default:     false,
	})
	reg.Register(Flag{
		Name:        FlagAllowExternalBind,
		Description: "Allow binding HTTP servers to non-loopback addresses via --host",
		Default:     false,
	})
	reg.Register(Flag{
		Name:        FlagSecretRedaction,
		Description: "Redact common secret/key patterns from indexed file content",
		Default:     false,
	})
	reg.Register(Flag{
		Name:        FlagEncryptedDB,
		Description: "Require encrypted SQLite database backend (SQLCipher build)",
		Default:     false,
	})
	reg.Register(Flag{
		Name:        FlagParallelIndexer,
		Description: "Use single-pass parallel indexing pipeline with batched SQLite transactions",
		Default:     false,
	})
	reg.Register(Flag{
		Name:        FlagMtimeFastPath,
		Description: "Skip SHA-256 hashing when file size and mtime are unchanged",
		Default:     false,
	})
	reg.Register(Flag{
		Name:        FlagQuerySyntax,
		Description: "Enable rich inline query operators (ext:, path:, size:, modified:, -term)",
		Default:     false,
	})
	return reg
}

// Register adds a flag definition initialized to its default value.
// If Flag.EnvVar is empty, it defaults to SEARCH_FEATURE_<UPPER_NAME>.
func (r *Registry) Register(flag Flag) {
	key := normalize(flag.Name)
	if key == "" {
		return
	}
	flag.Name = key
	if flag.EnvVar == "" {
		flag.EnvVar = defaultEnvVar(key)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries[key] = &entry{
		flag:    flag,
		enabled: flag.Default,
		source:  SourceDefault,
	}
}

// IsEnabled returns whether name is enabled. Unknown flags return false.
func (r *Registry) IsEnabled(name string) bool {
	s, ok := r.StateOf(name)
	return ok && s.Enabled
}

// StateOf returns the resolved State for name and whether it is registered.
func (r *Registry) StateOf(name string) (State, bool) {
	key := normalize(name)
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.entries[key]
	if !ok {
		return State{}, false
	}
	return State{
		Name:        e.flag.Name,
		Description: e.flag.Description,
		Enabled:     e.enabled,
		Source:      e.source,
	}, true
}

// Set explicitly sets a flag's value and records source (e.g., SourceConfig, SourceEnv, SourceCLI).
func (r *Registry) Set(name string, enabled bool, source string) error {
	key := normalize(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.entries[key]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownFlag, name)
	}
	e.enabled = enabled
	e.source = source
	return nil
}

// ApplyMap applies overrides from a config map using the provided source label.
func (r *Registry) ApplyMap(values map[string]bool, source string) error {
	for k, v := range values {
		if err := r.Set(k, v, source); err != nil {
			return err
		}
	}
	return nil
}

// ApplyEnv loads per-flag environment variables and the SEARCH_FEATURES list
// (comma-separated, e.g. "react_ui,-other_flag" or "react_ui=true").
func (r *Registry) ApplyEnv(getenv func(string) string) error {
	if getenv == nil {
		getenv = os.Getenv
	}

	r.mu.RLock()
	flags := make([]Flag, 0, len(r.entries))
	for _, e := range r.entries {
		flags = append(flags, e.flag)
	}
	r.mu.RUnlock()

	for _, f := range flags {
		if f.EnvVar == "" {
			continue
		}
		raw := strings.TrimSpace(getenv(f.EnvVar))
		if raw == "" {
			continue
		}
		val, err := ParseBool(raw)
		if err != nil {
			return fmt.Errorf("invalid value for %s (%q): %w", f.EnvVar, raw, err)
		}
		if err := r.Set(f.Name, val, SourceEnv); err != nil {
			return err
		}
	}

	if list := strings.TrimSpace(getenv("SEARCH_FEATURES")); list != "" {
		if err := r.ApplyCSV(list, SourceEnv); err != nil {
			return err
		}
	}

	return nil
}

// ApplyCSV parses comma-separated feature overrides:
//   - "name" or "+name" enables
//   - "-name" or "!name" disables
//   - "name=true|false|1|0|yes|no|on|off" sets explicitly
func (r *Registry) ApplyCSV(spec, source string) error {
	for _, raw := range strings.Split(spec, ",") {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}

		var name string
		var enabled bool

		if k, valStr, hasEq := strings.Cut(item, "="); hasEq {
			val, err := ParseBool(valStr)
			if err != nil {
				return fmt.Errorf("invalid feature flag value %q: %w", item, err)
			}
			name, enabled = k, val
		} else {
			switch {
			case strings.HasPrefix(item, "-") || strings.HasPrefix(item, "!"):
				name, enabled = item[1:], false
			case strings.HasPrefix(item, "+"):
				name, enabled = item[1:], true
			default:
				name, enabled = item, true
			}
		}

		if err := r.Set(name, enabled, source); err != nil {
			return err
		}
	}
	return nil
}

// Snapshot returns all registered flags sorted by name.
func (r *Registry) Snapshot() []State {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]State, 0, len(r.entries))
	for _, e := range r.entries {
		out = append(out, State{
			Name:        e.flag.Name,
			Description: e.flag.Description,
			Enabled:     e.enabled,
			Source:      e.source,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// ParseBool parses common boolean string representations.
func ParseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("%w: expected true/false/1/0/yes/no/on/off", ErrInvalidBool)
	}
}

func normalize(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func defaultEnvVar(normalizedName string) string {
	replacer := strings.NewReplacer("-", "_", ".", "_")
	return "SEARCH_FEATURE_" + strings.ToUpper(replacer.Replace(normalizedName))
}
