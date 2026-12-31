package cmd

import (
	"strings"
	"testing"

	"github.com/wtasg/search/internal/features"
)

func TestResolveFeaturesPrecedence(t *testing.T) {
	// Default
	reg, err := resolveFeatures(func(string) string { return "" }, "")
	if err != nil {
		t.Fatalf("resolveFeatures default: %v", err)
	}
	if reg.IsEnabled("react_ui") {
		t.Fatal("expected react_ui off by default")
	}

	// Per-flag env var
	env := map[string]string{"SEARCH_FEATURE_REACT_UI": "true"}
	reg, err = resolveFeatures(func(k string) string { return env[k] }, "")
	if err != nil {
		t.Fatalf("resolveFeatures env: %v", err)
	}
	if !reg.IsEnabled("react_ui") {
		t.Fatal("expected react_ui on from SEARCH_FEATURE_REACT_UI")
	}

	// SEARCH_FEATURES overrides per-flag env var
	env["SEARCH_FEATURES"] = "-react_ui"
	reg, err = resolveFeatures(func(k string) string { return env[k] }, "")
	if err != nil {
		t.Fatalf("resolveFeatures SEARCH_FEATURES: %v", err)
	}
	if reg.IsEnabled("react_ui") {
		t.Fatal("expected react_ui off from SEARCH_FEATURES")
	}

	// CLI --features overrides env
	reg, err = resolveFeatures(func(k string) string { return env[k] }, "react_ui=true")
	if err != nil {
		t.Fatalf("resolveFeatures cli: %v", err)
	}
	if !reg.IsEnabled("react_ui") {
		t.Fatal("expected react_ui on from CLI --features")
	}
}

func TestResolveUIMode(t *testing.T) {
	reg := features.NewDefaultRegistry()
	if got := resolveUIMode("", "", reg); got != "" {
		t.Errorf("got %q, want empty", got)
	}

	if err := reg.Set(features.FlagReactUI, true, features.SourceEnv); err != nil {
		t.Fatalf("Set env: %v", err)
	}
	if got := resolveUIMode("", "", reg); got != "react" {
		t.Errorf("got %q, want react when env feature flag enabled", got)
	}
	if got := resolveUIMode("", "vanilla", reg); got != "vanilla" {
		t.Errorf("got %q, want SEARCH_UI=vanilla override over env feature flag", got)
	}

	// Explicit CLI --features overrides SEARCH_UI env var.
	if err := reg.Set(features.FlagReactUI, true, features.SourceCLI); err != nil {
		t.Fatalf("Set cli: %v", err)
	}
	if got := resolveUIMode("", "vanilla", reg); got != "react" {
		t.Errorf("got %q, want react when CLI --features react_ui overrides SEARCH_UI", got)
	}
	if got := resolveUIMode("vanilla", "react", reg); got != "vanilla" {
		t.Errorf("got %q, want --ui vanilla override", got)
	}
}

func TestFormatFeatureFlags(t *testing.T) {
	reg := features.NewDefaultRegistry()
	out := formatFeatureFlags(reg)
	if !strings.Contains(out, "Feature flags:") || !strings.Contains(out, "react_ui") || !strings.Contains(out, "off") || !strings.Contains(out, "(default)") {
		t.Errorf("unexpected formatFeatureFlags output:\n%s", out)
	}
}

func TestResolveFeaturesWithConfigPrecedence(t *testing.T) {
	cfg := map[string]bool{features.FlagReactUI: true}
	reg, err := resolveFeaturesWithConfig(cfg, func(string) string { return "" }, "")
	if err != nil {
		t.Fatalf("resolveFeaturesWithConfig: %v", err)
	}
	st, ok := reg.StateOf(features.FlagReactUI)
	if !ok || !st.Enabled || st.Source != features.SourceConfig {
		t.Fatalf("expected config-enabled react_ui, got %+v", st)
	}

	// Env overrides config
	env := map[string]string{"SEARCH_FEATURE_REACT_UI": "false"}
	reg, err = resolveFeaturesWithConfig(cfg, func(k string) string { return env[k] }, "")
	if err != nil {
		t.Fatalf("resolveFeaturesWithConfig env override: %v", err)
	}
	if reg.IsEnabled(features.FlagReactUI) {
		t.Fatal("expected env to override config")
	}

	// CLI overrides env and config
	reg, err = resolveFeaturesWithConfig(cfg, func(k string) string { return env[k] }, "react_ui=true")
	if err != nil {
		t.Fatalf("resolveFeaturesWithConfig cli override: %v", err)
	}
	if st, _ := reg.StateOf(features.FlagReactUI); !st.Enabled || st.Source != features.SourceCLI {
		t.Fatalf("expected cli to override env and config, got %+v", st)
	}
}
