package features

import (
	"errors"
	"testing"
)

func TestRegistryPrecedenceAndSnapshot(t *testing.T) {
	reg := NewRegistry()
	reg.Register(Flag{
		Name:        "alpha",
		Description: "Alpha feature",
		Default:     false,
		EnvVar:      "SEARCH_FEATURE_ALPHA",
	})
	reg.Register(Flag{
		Name:        "beta",
		Description: "Beta feature",
		Default:     true,
		EnvVar:      "SEARCH_FEATURE_BETA",
	})

	if reg.IsEnabled("alpha") {
		t.Fatal("expected alpha default false")
	}
	if !reg.IsEnabled("beta") {
		t.Fatal("expected beta default true")
	}
	if reg.IsEnabled("unknown") {
		t.Fatal("expected unknown flag false")
	}

	if err := reg.ApplyMap(map[string]bool{"alpha": true}, "config"); err != nil {
		t.Fatalf("ApplyMap: %v", err)
	}
	if !reg.IsEnabled("alpha") {
		t.Fatal("expected alpha enabled after config")
	}

	env := map[string]string{
		"SEARCH_FEATURE_BETA": "false",
		"SEARCH_FEATURES":     "-alpha",
	}
	if err := reg.ApplyEnv(func(k string) string { return env[k] }); err != nil {
		t.Fatalf("ApplyEnv: %v", err)
	}
	if reg.IsEnabled("alpha") {
		t.Fatal("expected alpha disabled by SEARCH_FEATURES")
	}
	if reg.IsEnabled("beta") {
		t.Fatal("expected beta disabled by SEARCH_FEATURE_BETA")
	}

	if err := reg.ApplyCSV("alpha=on,+beta", "cli"); err != nil {
		t.Fatalf("ApplyCSV: %v", err)
	}
	snap := reg.Snapshot()
	if len(snap) != 2 {
		t.Fatalf("expected 2 flags, got %d", len(snap))
	}
	if snap[0].Name != "alpha" || !snap[0].Enabled || snap[0].Source != "cli" {
		t.Errorf("unexpected alpha state: %+v", snap[0])
	}
	if snap[1].Name != "beta" || !snap[1].Enabled || snap[1].Source != "cli" {
		t.Errorf("unexpected beta state: %+v", snap[1])
	}
}

func TestRegistryRejectsUnknownAndInvalidValues(t *testing.T) {
	reg := NewDefaultRegistry()
	if err := reg.Set("does_not_exist", true, SourceCLI); !errors.Is(err, ErrUnknownFlag) {
		t.Fatalf("expected ErrUnknownFlag, got %v", err)
	}
	if err := reg.ApplyCSV("react_ui=maybe", SourceCLI); !errors.Is(err, ErrInvalidBool) {
		t.Fatalf("expected ErrInvalidBool, got %v", err)
	}
}

func TestRegistryDerivesDefaultEnvVar(t *testing.T) {
	reg := NewRegistry()
	reg.Register(Flag{
		Name:        "my-flag",
		Description: "Derived env var test",
		Default:     false,
	})
	env := map[string]string{
		"SEARCH_FEATURE_MY_FLAG": "true",
	}
	if err := reg.ApplyEnv(func(k string) string { return env[k] }); err != nil {
		t.Fatalf("ApplyEnv: %v", err)
	}
	if !reg.IsEnabled("my-flag") {
		t.Fatal("expected my-flag enabled via derived SEARCH_FEATURE_MY_FLAG")
	}
}
