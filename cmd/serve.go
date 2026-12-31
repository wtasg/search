package cmd

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"

	"github.com/spf13/cobra"
	"github.com/wtasg/search/internal/api"
	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/features"
	"github.com/wtasg/search/internal/security"
	"github.com/wtasg/search/internal/webui"
)

var (
	serveHost   string
	servePort   int
	openBrowser bool
	uiMode      string
	uiDir       string
)

// resolveUIMode selects the web UI implementation with precedence:
// --ui flag > CLI --features react_ui > SEARCH_UI env > env/config react_ui > default.
func resolveUIMode(uiFlag, envUI string, reg *features.Registry) string {
	if uiFlag != "" {
		return uiFlag
	}
	if reg != nil {
		if st, ok := reg.StateOf(features.FlagReactUI); ok && st.Source == features.SourceCLI {
			if st.Enabled {
				return "react"
			}
			return webui.DefaultUIName
		}
	}
	if envUI != "" {
		return envUI
	}
	if reg != nil && reg.IsEnabled(features.FlagReactUI) {
		return "react"
	}
	return ""
}

// serveCmd starts the web server
var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start web interface",
	Long:  "Start a local web server with a GUI for searching indexed files.",
	Example: `  # Start on default port 7979 (vanilla UI)
  search serve

  # Start with the optional React UI (built with -tags react_ui or --ui-dir)
  search serve --ui react
  search serve --ui-dir ./web/dist

  # Start on custom port
  search serve --port 3000

  # Auto-open browser
  search serve --open

  # Use custom database
  search serve --db ~/projects.db`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Open database
		database, err := db.New(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer database.Close()

		// Create API server
		server := api.NewServer(database, dbPath)

		// Resolve web UI asset provider (feature-flagged: vanilla default, optional react)
		var provider webui.AssetProvider
		if uiDir != "" {
			provider = webui.NewDirProvider("custom", uiDir)
		} else {
			selected := resolveUIMode(uiMode, os.Getenv("SEARCH_UI"), featureRegistry)
			reg := webui.NewRegistry()
			reg.Register(vanillaUIProvider{})
			registerOptionalUIs(reg)

			provider, err = reg.Get(selected)
			if err != nil {
				return fmt.Errorf("failed to select web UI: %w (build with -tags react_ui or pass --ui-dir)", err)
			}
		}

		webFS, err := provider.FS()
		if err != nil {
			return fmt.Errorf("failed to load web assets: %w", err)
		}

		if err := security.ValidateBindHost(serveHost, featureRegistry.IsEnabled(features.FlagAllowExternalBind)); err != nil {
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

		// Setup routes
		mux := http.NewServeMux()

		// API routes
		apiAuth := security.BearerAuthMiddleware(apiToken)
		mux.Handle("/api/search", apiAuth(http.HandlerFunc(server.HandleSearch)))
		mux.Handle("/q", apiAuth(http.HandlerFunc(server.HandleQuickSearch)))
		mux.Handle("/api/status", apiAuth(http.HandlerFunc(server.HandleStatus)))
		mux.Handle("/api/file", apiAuth(http.HandlerFunc(server.HandleFile)))
		mux.Handle("/api/index", apiAuth(http.HandlerFunc(server.HandleIndex)))
		mux.Handle("/api/settings", apiAuth(http.HandlerFunc(server.HandleSettings)))

		// Static files: keep vanilla UI routing unchanged; enable SPA fallback for React/custom UIs.
		if provider.Name() == webui.DefaultUIName {
			mux.Handle("/", http.FileServer(http.FS(webFS)))
		} else {
			mux.Handle("/", webui.SPAHandler(webFS))
		}

		handler := security.Chain(
			mux,
			security.SecurityHeadersMiddleware(),
			security.HostOriginMiddleware([]string{serveHost}),
		)

		addr := net.JoinHostPort(serveHost, strconv.Itoa(servePort))
		url := fmt.Sprintf("http://%s", addr)

		fmt.Printf("\033[1;32m✓ Search web interface starting\033[0m\n")
		fmt.Printf("  URL:      %s\n", url)
		fmt.Printf("  UI:       %s\n", provider.Name())
		fmt.Printf("  Database: %s\n", dbPath)
		if apiToken != "" {
			fmt.Printf("  Auth:     Bearer token enabled (SEARCH_API_TOKEN or generated token)\n")
		}
		fmt.Println()
		fmt.Println("Press Ctrl+C to stop")

		// Open browser if requested
		if openBrowser {
			go openURL(url)
		}

		return http.ListenAndServe(addr, handler)
	},
}

func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return
	}
	cmd.Start()
}

func init() {
	serveCmd.Flags().StringVar(&serveHost, "host", "127.0.0.1", "Host/interface to bind (non-loopback requires feature allow_external_bind)")
	serveCmd.Flags().IntVar(&servePort, "port", 7979, "Port to listen on")
	serveCmd.Flags().BoolVar(&openBrowser, "open", false, "Open browser automatically")
	serveCmd.Flags().StringVar(&uiMode, "ui", "", "Web UI implementation: vanilla (default) or react (env: SEARCH_UI)")
	serveCmd.Flags().StringVar(&uiDir, "ui-dir", "", "Serve web UI static files from a local directory (e.g., web/dist)")
	rootCmd.AddCommand(serveCmd)
}
