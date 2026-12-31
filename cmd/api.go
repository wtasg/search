package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/features"
	"github.com/wtasg/search/internal/search"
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
		// Open database
		database, err := db.New(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer database.Close()

		// Setup routes
		mux := http.NewServeMux()
		mux.HandleFunc("/q", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				return
			}

			query := r.URL.Query().Get("q")
			if query == "" {
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode([]interface{}{})
				return
			}

			limitStr := r.URL.Query().Get("limit")
			limit := 20
			if limitStr != "" {
				if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
					limit = l
				}
			}

			ext := r.URL.Query().Get("ext")
			pathPrefix := r.URL.Query().Get("path")

			engine := search.New(database)
			opts := search.Options{
				Limit:          limit,
				Extension:      ext,
				PathPrefix:     pathPrefix,
				SearchFilename: true,
				SearchContent:  true,
				SearchPath:     true,
			}

			results, err := engine.Query(query, opts)
			if err != nil {
				if errors.Is(err, search.ErrInvalidQuery) {
					http.Error(w, "Invalid search query", http.StatusBadRequest)
					return
				}
				http.Error(w, fmt.Sprintf("Search error: %v", err), http.StatusInternalServerError)
				return
			}

			// Convert to simplified JSON response
			type Result struct {
				Path      string  `json:"path"`
				Name      string  `json:"name"`
				Extension string  `json:"ext"`
				Size      int64   `json:"size"`
				Snippet   string  `json:"snippet"`
				Rank      float64 `json:"rank"`
			}

			jsonResults := make([]Result, len(results))
			for i, r := range results {
				jsonResults[i] = Result{
					Path:      r.Path,
					Name:      r.Name,
					Extension: r.Extension,
					Size:      r.Size,
					Snippet:   r.Snippet,
					Rank:      r.Rank,
				}
			}

			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(jsonResults)
		})

		if err := security.ValidateBindHost(apiHost, featureRegistry.IsEnabled(features.FlagAllowExternalBind)); err != nil {
			return err
		}

		var apiToken string
		if featureRegistry.IsEnabled(features.FlagAPIAuthToken) {
			apiToken = os.Getenv("SEARCH_API_TOKEN")
			if apiToken == "" {
				apiToken, err = security.GenerateToken()
				if err != nil {
					return fmt.Errorf("failed to generate API token: %w", err)
				}
			}
		}

		handler := security.Chain(
			mux,
			security.SecurityHeadersMiddleware(),
			security.HostOriginMiddleware([]string{apiHost}),
			security.BearerAuthMiddleware(apiToken),
		)

		addr := net.JoinHostPort(apiHost, strconv.Itoa(apiPort))

		fmt.Printf("\033[1;32m✓ Search API server starting\033[0m\n")
		fmt.Printf("  Endpoint: http://%s/q?q=<query>\n", addr)
		fmt.Printf("  Database: %s\n", dbPath)
		if apiToken != "" {
			fmt.Printf("  Auth:     Bearer token enabled (SEARCH_API_TOKEN or generated token)\n")
		}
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
