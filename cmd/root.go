package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rivo/uniseg"
	"github.com/schollz/progressbar/v3"
	"github.com/spf13/cobra"
	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/features"
	"github.com/wtasg/search/internal/indexer"
	"github.com/wtasg/search/internal/scanner"
	"github.com/wtasg/search/internal/search"
)

const (
	// App metadata
	AppName    = "search"
	AppVersion = "1.0.0"
	AppDesc    = "A fast file search indexer using SQLite FTS5"

	// Fixed width for the left description part of the indexing progress line
	progressDescWidth = 60
)

func truncateToDisplayWidth(s string, maxWidth int) string {
	if maxWidth <= 0 || uniseg.StringWidth(s) <= maxWidth {
		return s
	}
	const ellipsis = "..."
	ellipsisWidth := uniseg.StringWidth(ellipsis)
	if maxWidth <= ellipsisWidth {
		var b strings.Builder
		w := 0
		gr := uniseg.NewGraphemes(s)
		for gr.Next() {
			cw := gr.Width()
			if w+cw > maxWidth {
				break
			}
			b.WriteString(gr.Str())
			w += cw
		}
		return b.String()
	}

	target := maxWidth - ellipsisWidth
	var b strings.Builder
	w := 0
	gr := uniseg.NewGraphemes(s)
	for gr.Next() {
		cw := gr.Width()
		if w+cw > target {
			break
		}
		b.WriteString(gr.Str())
		w += cw
	}
	b.WriteString(ellipsis)
	return b.String()
}

func formatProgressDescription(currentFile string, width int) string {
	const prefix = "Indexing: "
	prefixWidth := uniseg.StringWidth(prefix)
	maxNameWidth := width - prefixWidth
	if maxNameWidth < 4 {
		maxNameWidth = 4
	}
	name := ""
	if currentFile != "" {
		name = filepath.Base(currentFile)
	}
	name = truncateToDisplayWidth(name, maxNameWidth)
	desc := prefix + name
	descWidth := uniseg.StringWidth(desc)
	if descWidth < width {
		desc += strings.Repeat(" ", width-descWidth)
	}
	return desc
}

func getFileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

var (
	dbPath          string
	excludes        []string
	maxFileSize     int64
	silent          bool
	limit           int
	extFilter       string
	pathFilter      string
	featuresFlag    string
	featureRegistry = features.NewDefaultRegistry()
)

func defaultDBPath() string {
	// Use XDG Base Directory spec for Linux
	// Priority: $XDG_DATA_HOME > ~/.local/share
	dataDir := os.Getenv("XDG_DATA_HOME")
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ".search.db"
		}
		dataDir = filepath.Join(home, ".local", "share")
	}

	appDir := filepath.Join(dataDir, AppName)
	// Create directory if it doesn't exist
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return ".search.db"
	}
	return filepath.Join(appDir, "search.db")
}

func resolveFeatures(getenv func(string) string, csvFlag string) (*features.Registry, error) {
	reg := features.NewDefaultRegistry()
	if err := reg.ApplyEnv(getenv); err != nil {
		return nil, err
	}
	if csvFlag != "" {
		if err := reg.ApplyCSV(csvFlag, "cli"); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

func resolveUIMode(uiFlag, envUI string, reg *features.Registry) string {
	if uiFlag != "" {
		return uiFlag
	}
	if envUI != "" {
		return envUI
	}
	if reg != nil && reg.IsEnabled("react_ui") {
		return "react"
	}
	return ""
}

func formatFeatureFlags(reg *features.Registry) string {
	if reg == nil {
		return ""
	}
	flags := reg.Snapshot()
	if len(flags) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\033[1mFeature flags:\033[0m\n")
	for _, f := range flags {
		state := "off"
		if f.Enabled {
			state = "on"
		}
		fmt.Fprintf(&b, "  %-15s %-4s (%s)\n", f.Name, state, f.Source)
	}
	return b.String()
}

// rootCmd is the base command
var rootCmd = &cobra.Command{
	Use:     "search",
	Short:   "A file search indexer using SQLite FTS5",
	Version: AppVersion,
	Long: fmt.Sprintf(`search v%s - A fast file search tool that indexes local files
and their content into a SQLite database with full-text search capabilities.

Usage:
  search index <path>     Index files in a directory
  search query <term>     Search indexed files
  search status           Show index statistics`, AppVersion),
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		reg, err := resolveFeatures(os.Getenv, featuresFlag)
		if err != nil {
			return err
		}
		featureRegistry = reg
		return nil
	},
}

// indexCmd indexes files in a directory
var indexCmd = &cobra.Command{
	Use:   "index <path>",
	Short: "Index files in a directory",
	Long:  "Recursively scan a directory and index all files for searching.",
	Example: `  # Index your home directory
  search index ~

  # Index a specific project
  search index /path/to/project

  # Index with exclusions
  search index ~/code --exclude node_modules --exclude .git

  # Silent mode (no progress output)
  search index ~/documents --silent`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := args[0]

		// Validate path
		if err := indexer.ValidatePath(path); err != nil {
			return err
		}

		// Open database
		database, err := db.New(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer database.Close()

		// Configure scanner options
		opts := scanner.DefaultScanOptions()
		opts.MaxFileSize = maxFileSize
		if len(excludes) > 0 {
			opts.ExcludePatterns = append(opts.ExcludePatterns, excludes...)
		}

		// Create indexer
		idx := indexer.New(database, opts)

		var result *indexer.IndexResult

		if silent {
			// Silent mode - no progress output
			var err error
			result, err = idx.Index(path, nil)
			if err != nil {
				return err
			}
		} else {
			// Create progress bar with fixed-width description and bar
			bar := progressbar.NewOptions64(
				-1,
				progressbar.OptionSetDescription(formatProgressDescription("", progressDescWidth)),
				progressbar.OptionShowCount(),
				progressbar.OptionSetWidth(40),
				progressbar.OptionThrottle(100*time.Millisecond),
				progressbar.OptionClearOnFinish(),
			)

			// Index with progress callback
			var err error
			result, err = idx.Index(path, func(current, total int64, currentFile string) {
				bar.ChangeMax64(total)
				bar.Describe(formatProgressDescription(currentFile, progressDescWidth))
				bar.Set64(current)
			})

			bar.Finish()
			fmt.Println()

			if err != nil {
				return err
			}

			// Print summary
			fmt.Printf("\033[1;32m✓ Indexing complete\033[0m\n")
			fmt.Printf("  Total files:   %d\n", result.TotalFiles)
			fmt.Printf("  Indexed:       %d\n", result.IndexedFiles)
			fmt.Printf("  Skipped:       %d (unchanged)\n", result.SkippedFiles)
			fmt.Printf("  Files size:    %s\n", indexer.FormatBytes(result.TotalBytes))
			fmt.Printf("  Index size:    %s\n", indexer.FormatBytes(getFileSize(dbPath)))
			if result.Errors > 0 {
				fmt.Printf("  \033[1;33mErrors:        %d\033[0m\n", result.Errors)
			}
		}

		return nil
	},
}

// queryCmd searches indexed files
var queryCmd = &cobra.Command{
	Use:   "query <term>",
	Short: "Search indexed files",
	Long:  "Search for files containing the given term in their name, path, or content.",
	Example: `  # Simple search
  search query "hello world"

  # Search for a function name
  search query handleRequest

  # Filter by file extension
  search query TODO --ext .go

  # Filter by path and limit results
  search query config --path /home/user/project --limit 10`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		query := strings.Join(args, " ")

		// Open database
		database, err := db.New(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer database.Close()

		// Create search engine
		engine := search.New(database)

		// Execute search
		opts := search.Options{
			Limit:      limit,
			Extension:  extFilter,
			PathPrefix: pathFilter,
		}

		results, err := engine.Query(query, opts)
		if err != nil {
			return fmt.Errorf("search failed: %w", err)
		}

		if len(results) == 0 {
			fmt.Println("No results found.")
			return nil
		}

		fmt.Printf("\033[1mFound %d results:\033[0m\n\n", len(results))
		for _, r := range results {
			fmt.Print(search.FormatResult(r, true))
		}

		return nil
	},
}

// statusCmd shows index statistics
var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show index statistics",
	Long:  "Display statistics about the current search index.",
	Example: `  # Show index status
  search status

  # Show status with custom database
  search status --db /path/to/custom.db`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Open database
		database, err := db.New(dbPath)
		if err != nil {
			return fmt.Errorf("failed to open database: %w", err)
		}
		defer database.Close()

		stats, err := database.GetStats()
		if err != nil {
			return fmt.Errorf("failed to get stats: %w", err)
		}

		fmt.Printf("\033[1mSearch Index Status\033[0m\n")
		fmt.Printf("  Database:     %s\n", dbPath)
		fmt.Printf("  Total files:  %d\n", stats.TotalFiles)
		fmt.Printf("  Files size:   %s\n", indexer.FormatBytes(stats.TotalSize))
		fmt.Printf("  Index size:   %s\n", indexer.FormatBytes(getFileSize(dbPath)))
		if !stats.IndexedAt.IsZero() {
			fmt.Printf("  Last indexed: %s\n", stats.IndexedAt.Format("2006-01-02 15:04:05"))
		}

		if len(stats.ExtensionCount) > 0 {
			fmt.Printf("\n\033[1mTop extensions:\033[0m\n")
			for ext, count := range stats.ExtensionCount {
				fmt.Printf("  %-15s %d\n", ext, count)
			}
		}

		fmt.Print(formatFeatureFlags(featureRegistry))

		return nil
	},
}

// versionCmd displays version information
var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print version information",
	Long:  "Display the version, build information, and other details about the search application.",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("%s version %s\n", AppName, AppVersion)
		fmt.Printf("Description: %s\n", AppDesc)
		fmt.Printf("Database: %s\n", defaultDBPath())
	},
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&dbPath, "db", defaultDBPath(), "Database file path")
	rootCmd.PersistentFlags().StringVar(&featuresFlag, "features", "", "Comma-separated feature flag overrides (e.g., react_ui,-other; env: SEARCH_FEATURES)")

	// Index command flags
	indexCmd.Flags().BoolVar(&silent, "silent", false, "Silent mode - no output during indexing")
	indexCmd.Flags().StringArrayVar(&excludes, "exclude", nil, "Patterns to exclude (can be repeated)")
	indexCmd.Flags().Int64Var(&maxFileSize, "max-size", 1<<20, "Max file size to index content (bytes)")

	// Query command flags
	queryCmd.Flags().IntVar(&limit, "limit", 20, "Maximum results to return")
	queryCmd.Flags().StringVar(&extFilter, "ext", "", "Filter by file extension (e.g., .go)")
	queryCmd.Flags().StringVar(&pathFilter, "path", "", "Filter by path prefix")

	// Add commands
	rootCmd.AddCommand(indexCmd)
	rootCmd.AddCommand(queryCmd)
	rootCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(versionCmd)
}

// Execute runs the root command
func Execute() error {
	return rootCmd.Execute()
}
