package cmd

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os/exec"
	"runtime"

	"github.com/spf13/cobra"
	"github.com/wtasg/search/internal/api"
	"github.com/wtasg/search/internal/db"
)

//go:embed all:web
var webAssets embed.FS

var (
	servePort int
	openBrowser bool
)

// serveCmd starts the web server
var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start web interface",
	Long:  "Start a local web server with a GUI for searching indexed files.",
	Example: `  # Start on default port 7979
  search serve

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

		// Get web assets subfolder
		webFS, err := fs.Sub(webAssets, "web")
		if err != nil {
			return fmt.Errorf("failed to load web assets: %w", err)
		}

		// Setup routes
		mux := http.NewServeMux()

		// API routes
		mux.HandleFunc("/api/search", server.HandleSearch)
		mux.HandleFunc("/q", server.HandleQuickSearch)
		mux.HandleFunc("/api/status", server.HandleStatus)
		mux.HandleFunc("/api/file", server.HandleFile)
		mux.HandleFunc("/api/index", server.HandleIndex)
		mux.HandleFunc("/api/settings", server.HandleSettings)

		// Static files
		mux.Handle("/", http.FileServer(http.FS(webFS)))

		addr := fmt.Sprintf(":%d", servePort)
		url := fmt.Sprintf("http://localhost%s", addr)

		fmt.Printf("\033[1;32m✓ Search web interface starting\033[0m\n")
		fmt.Printf("  URL:      %s\n", url)
		fmt.Printf("  Database: %s\n", dbPath)
		fmt.Println()
		fmt.Println("Press Ctrl+C to stop")

		// Open browser if requested
		if openBrowser {
			go openURL(url)
		}

		return http.ListenAndServe(addr, mux)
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
	serveCmd.Flags().IntVar(&servePort, "port", 7979, "Port to listen on")
	serveCmd.Flags().BoolVar(&openBrowser, "open", false, "Open browser automatically")
	rootCmd.AddCommand(serveCmd)
}
