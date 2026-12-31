package cmd

import (
	"fmt"
	"net"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/wtasg/search/internal/api"
	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/security"
)

var (
	apiHost string
	apiPort int
)

// apiCmd starts the API-only server
var apiCmd = &cobra.Command{
	Use:   "api",
	Short: "Start API server",
	Long:  "Start a minimal HTTP API server with only the /q search endpoint.",
	Example: `  # Start on default port 7997
  search api

  # Start on custom port
  search api --port 3001

  # Use custom database
  search api --db ~/projects.db`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := checkEncryptedDBFlag(); err != nil {
			return err
		}
		database, err := db.New(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer database.Close()

		secCfg, err := prepareServerSecurity(apiHost, featureRegistry)
		if err != nil {
			return err
		}

		server := api.NewServer(database, dbPath)
		mux := http.NewServeMux()
		server.RegisterQuickRoutes(mux, security.BearerAuthMiddleware(secCfg.apiToken))

		handler := security.Chain(
			mux,
			security.SecurityHeadersMiddleware(),
			security.HostOriginMiddleware([]string{apiHost}),
		)

		addr := net.JoinHostPort(apiHost, strconv.Itoa(apiPort))

		fmt.Printf("\033[1;32m✓ Search API server starting\033[0m\n")
		fmt.Printf("  Endpoint: http://%s/q?q=<query>\n", addr)
		fmt.Printf("  Database: %s\n", dbPath)
		printAuthBanner(secCfg)
		fmt.Println()
		fmt.Println("Press Ctrl+C to stop")

		return http.ListenAndServe(addr, handler)
	},
}

func init() {
	apiCmd.Flags().StringVar(&apiHost, "host", "127.0.0.1", "Host/interface to bind (non-loopback requires feature allow_external_bind)")
	apiCmd.Flags().IntVar(&apiPort, "port", 7997, "Port to listen on")
	rootCmd.AddCommand(apiCmd)
}
