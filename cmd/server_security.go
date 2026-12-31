package cmd

import (
	"fmt"
	"os"

	"github.com/wtasg/search/internal/features"
	"github.com/wtasg/search/internal/security"
)

type serverSecurityConfig struct {
	apiToken  string
	generated bool
}

func prepareServerSecurity(host string, reg *features.Registry) (serverSecurityConfig, error) {
	allowExternal := reg != nil && reg.IsEnabled(features.FlagAllowExternalBind)
	if err := security.ValidateBindHost(host, allowExternal); err != nil {
		return serverSecurityConfig{}, err
	}

	var cfg serverSecurityConfig
	if reg != nil && reg.IsEnabled(features.FlagAPIAuthToken) {
		cfg.apiToken = os.Getenv("SEARCH_API_TOKEN")
		if cfg.apiToken == "" {
			tok, err := security.GenerateToken()
			if err != nil {
				return serverSecurityConfig{}, fmt.Errorf("failed to generate API token: %w", err)
			}
			cfg.apiToken = tok
			cfg.generated = true
		}
	}
	return cfg, nil
}

func printAuthBanner(cfg serverSecurityConfig) {
	if cfg.apiToken == "" {
		return
	}
	if cfg.generated {
		fmt.Printf("  Auth:     Bearer token (generated): %s\n", cfg.apiToken)
	} else {
		fmt.Printf("  Auth:     Bearer token enabled (from SEARCH_API_TOKEN)\n")
	}
}
