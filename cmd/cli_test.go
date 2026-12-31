package cmd

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/wtasg/search/internal/config"
)

func TestApplyConfigDefaultsRespectsCLIFlags(t *testing.T) {
	origDB, origExcludes, origMax := dbPath, excludes, maxFileSize
	t.Cleanup(func() {
		dbPath, excludes, maxFileSize = origDB, origExcludes, origMax
	})

	cfg := config.Config{
		DBPath:      "/cfg.db",
		Excludes:    []string{".cache", "tmp"},
		MaxFileSize: 2048,
	}

	// Reset flags to unchanged state for test
	dbPath, excludes, maxFileSize = "/default.db", nil, 1024
	applyConfigDefaults(indexCmd, cfg)
	if !reflect.DeepEqual(excludes, []string{".cache", "tmp"}) {
		t.Errorf("expected config excludes applied, got %+v", excludes)
	}

	// Explicitly setting --exclude overrides config excludes
	if err := indexCmd.Flags().Set("exclude", "custom"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		indexCmd.Flags().Lookup("exclude").Changed = false
	})
	excludes = []string{"custom"}
	applyConfigDefaults(indexCmd, cfg)
	if !reflect.DeepEqual(excludes, []string{"custom"}) {
		t.Errorf("expected CLI --exclude to override config, got %+v", excludes)
	}
}

func TestShellCompletionsGenerate(t *testing.T) {
	var buf bytes.Buffer
	if err := rootCmd.GenBashCompletionV2(&buf, true); err != nil || buf.Len() == 0 {
		t.Fatalf("bash completion failed: err=%v len=%d", err, buf.Len())
	}
	buf.Reset()
	if err := rootCmd.GenZshCompletion(&buf); err != nil || buf.Len() == 0 {
		t.Fatalf("zsh completion failed: err=%v len=%d", err, buf.Len())
	}
	buf.Reset()
	if err := rootCmd.GenFishCompletion(&buf, true); err != nil || buf.Len() == 0 {
		t.Fatalf("fish completion failed: err=%v len=%d", err, buf.Len())
	}
}
