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
	"github.com/wtasg/search/internal/config"
	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/features"
	"github.com/wtasg/search/internal/indexer"
	"github.com/wtasg/search/internal/output"
	"github.com/wtasg/search/internal/privacy"
	"github.com/wtasg/search/internal/scanner"
	"github.com/wtasg/search/internal/search"
)

const (
	// App metadata
	AppName = "search"
	AppDesc = "A fast file search indexer using SQLite FTS5"

	// Fixed width for the left description part of the indexing progress line
	progressDescWidth = 60
)

// Build-time metadata injected via -ldflags.
var (
	AppVersion = "dev"
	GitCommit  = "unknown"
	BuildDate  = "unknown"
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
	configPath       string
	dbPath           string
	excludes         []string
	maxFileSize      int64
	silent           bool
	includeSensitive bool
	allowSensitive   []string
	showSensitive    bool
	forceHash        bool
	pruneMissing     bool
	jsonOutput       bool
	limit            int
	extFilter        string
	pathFilter       string
	featuresFlag     string
	featureRegistry  = features.NewDefaultRegistry()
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
	// Create directory with restrictive permissions (owner only)
	if err := os.MkdirAll(appDir, 0700); err != nil {
		return ".search.db"
	}
	return filepath.Join(appDir, "search.db")
}

func resolveFeatures(getenv func(string) string, csvFlag string) (*features.Registry, error) {
	return resolveFeaturesWithConfig(nil, getenv, csvFlag)
}

func resolveFeaturesWithConfig(configFlags map[string]bool, getenv func(string) string, csvFlag string) (*features.Registry, error) {
	reg := features.NewDefaultRegistry()
	if len(configFlags) > 0 {
		if err := reg.ApplyMap(configFlags, features.SourceConfig); err != nil {
			return nil, err
		}
	}
	if err := reg.ApplyEnv(getenv); err != nil {
		return nil, err
	}
	if csvFlag != "" {
		if err := reg.ApplyCSV(csvFlag, features.SourceCLI); err != nil {
			return nil, err
		}
	}
	return reg, nil
}

func featureStatesToOutput(reg *features.Registry) []output.FeatureState {
	if reg == nil {
		return nil
	}
	snaps := reg.Snapshot()
	items := make([]output.FeatureState, len(snaps))
	for i, s := range snaps {
		items[i] = output.FeatureState{
			Name:    s.Name,
			Enabled: s.Enabled,
			Source:  s.Source,
		}
	}
	return items
}

func formatFeatureFlags(reg *features.Registry) string {
	return output.FormatFeatureFlagsText(featureStatesToOutput(reg))
}

func applyConfigDefaults(cmd *cobra.Command, cfg config.Config) {
	if cfg.DBPath != "" && !cmd.Flags().Changed("db") {
		dbPath = cfg.DBPath
	}
	if cfg.MaxFileSize > 0 && cmd.Name() == "index" && !cmd.Flags().Changed("max-size") {
		maxFileSize = cfg.MaxFileSize
	}
	if len(cfg.Excludes) > 0 && cmd.Name() == "index" && !cmd.Flags().Changed("exclude") {
		excludes = append([]string{}, cfg.Excludes...)
	}
	if cmd.Name() == "serve" {
		if cfg.ServeHost != "" && !cmd.Flags().Changed("host") {
			serveHost = cfg.ServeHost
		}
		if cfg.ServePort > 0 && !cmd.Flags().Changed("port") {
			servePort = cfg.ServePort
		}
	}
	if cmd.Name() == "api" {
		if cfg.APIHost != "" && !cmd.Flags().Changed("host") {
			apiHost = cfg.APIHost
		}
		if cfg.APIPort > 0 && !cmd.Flags().Changed("port") {
			apiPort = cfg.APIPort
		}
	}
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
		cfg, err := config.NewFileProvider(configPath).Load()
		if err != nil {
			return err
		}
		if err := cfg.ApplyEnv(os.Getenv); err != nil {
			return err
		}
		applyConfigDefaults(cmd, cfg)

		reg, err := resolveFeaturesWithConfig(cfg.Features, os.Getenv, featuresFlag)
		if err != nil {
			return err
		}
		featureRegistry = reg
		return nil
	},
}

func checkEncryptedDBFlag() error {
	if featureRegistry != nil && featureRegistry.IsEnabled(features.FlagEncryptedDB) {
		return db.ErrEncryptionUnavailable
	}
	return nil
}

func openDB(path string) (*db.DB, error) {
	if err := checkEncryptedDBFlag(); err != nil {
		return nil, err
	}
	database, err := db.New(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	return database, nil
}

// indexCmd indexes files in a directory
var indexCmd = &cobra.Command{
	Use:   "index <path>",
	Short: "Index files in a directory",
	Long: `Recursively scan a directory and index all files for searching.

With --prune, remove index entries under the indexed path whose files no
longer exist on disk (scoped to that path; other roots are untouched).`,
	Example: `  # Index your home directory
  search index ~

  # Index a specific project
  search index /path/to/project

  # Index with exclusions
  search index ~/code --exclude node_modules --exclude .git

  # Index and drop index entries for files that were deleted
  search index ~/code --prune

  # Silent mode (no progress output)
  search index ~/documents --silent`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := args[0]

		// Validate path and encryption flag
		if err := checkEncryptedDBFlag(); err != nil {
			return err
		}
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
		if includeSensitive {
			opts.SensitivityFilter = nil
		} else if len(allowSensitive) > 0 {
			opts.SensitivityFilter = privacy.NewPatternFilter(privacy.DefaultDenyPatterns(), allowSensitive)
		}
		if len(excludes) > 0 {
			opts.ExcludePatterns = append(opts.ExcludePatterns, excludes...)
		}

		// Create indexer
		idx := indexer.New(database, opts)
		redactSecrets := featureRegistry.IsEnabled(features.FlagSecretRedaction)
		idx.SetSecretRedaction(redactSecrets)
		useParallel := featureRegistry.IsEnabled(features.FlagParallelIndexer)
		useMtimeFast := featureRegistry.IsEnabled(features.FlagMtimeFastPath)

		runIndex := func(cb indexer.ProgressCallback) (*indexer.IndexResult, error) {
			if useParallel {
				cfg := indexer.DefaultPipelineConfig(database)
				cfg.UseMtimeFast = useMtimeFast
				cfg.ForceHash = forceHash
				cfg.RedactSecrets = redactSecrets
				return idx.IndexParallel(path, cfg, cb)
			}
			return idx.Index(path, cb)
		}

		var result *indexer.IndexResult
		var pruned int64

		// pruneMissing removes index entries under path for files that no
		// longer exist on disk. Scoped to path so other roots are untouched.
		runPrune := func() error {
			if !pruneMissing {
				return nil
			}
			n, err := idx.CleanupMissing(path)
			if err != nil {
				return fmt.Errorf("failed to prune missing files: %w", err)
			}
			pruned = int64(n)
			return nil
		}

		if silent || jsonOutput {
			// Silent or JSON mode - no progress output
			var err error
			result, err = runIndex(nil)
			if err != nil {
				return err
			}
			if err := runPrune(); err != nil {
				return err
			}
			if jsonOutput {
				indexSize := getFileSize(dbPath)
				return (output.JSONFormatter{}).WriteJSON(os.Stdout, output.IndexPayload{
					Path:           path,
					TotalFiles:     result.TotalFiles,
					IndexedFiles:   result.IndexedFiles,
					SkippedFiles:   result.SkippedFiles,
					Errors:         result.Errors,
					ErrorCounts:    result.ErrorCounts,
					FilesSize:      result.TotalBytes,
					FilesSizeHuman: indexer.FormatBytes(result.TotalBytes),
					IndexSize:      indexSize,
					IndexSizeHuman: indexer.FormatBytes(indexSize),
					PrunedFiles:    pruned,
				})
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
			result, err = runIndex(func(current, total int64, currentFile string) {
				if total > 0 {
					bar.ChangeMax64(total)
				}
				bar.Describe(formatProgressDescription(currentFile, progressDescWidth))
				bar.Set64(current)
			})

			bar.Finish()
			fmt.Println()

			if err != nil {
				return err
			}
			if err := runPrune(); err != nil {
				return err
			}

			// Print summary
			fmt.Printf("\033[1;32m✓ Indexing complete\033[0m\n")
			fmt.Printf("  Total files:   %d\n", result.TotalFiles)
			fmt.Printf("  Indexed:       %d\n", result.IndexedFiles)
			fmt.Printf("  Skipped:       %d (unchanged)\n", result.SkippedFiles)
			if pruneMissing {
				fmt.Printf("  Pruned:        %d (missing files)\n", pruned)
			}
			fmt.Printf("  Files size:    %s\n", indexer.FormatBytes(result.TotalBytes))
			fmt.Printf("  Index size:    %s\n", indexer.FormatBytes(getFileSize(dbPath)))
			if result.Errors > 0 {
				fmt.Printf("  \033[1;33mErrors:        %d\033[0m\n", result.Errors)
				for kind, count := range result.ErrorCounts {
					fmt.Printf("    %-12s %d\n", kind+":", count)
				}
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

		database, err := openDB(dbPath)
		if err != nil {
			return err
		}
		defer database.Close()

		// Create search engine
		engine := search.New(database)

		// Execute search
		opts := search.Options{
			Limit:          limit,
			Extension:      extFilter,
			PathPrefix:     pathFilter,
			UseQuerySyntax: featureRegistry.IsEnabled(features.FlagQuerySyntax),
		}

		results, err := engine.Query(query, opts)
		if err != nil {
			return fmt.Errorf("search failed: %w", err)
		}

		if jsonOutput {
			items := make([]output.SearchResultItem, len(results))
			for i, r := range results {
				items[i] = output.SearchResultItem{
					Path:      r.Path,
					Name:      r.Name,
					Extension: r.Extension,
					Size:      r.Size,
					Snippet:   r.Snippet,
					Rank:      r.Rank,
				}
			}
			return (output.JSONFormatter{}).WriteJSON(os.Stdout, items)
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
		if showSensitive {
			patterns := privacy.NewDefaultFilter().Patterns()
			if jsonOutput {
				return (output.JSONFormatter{}).WriteJSON(os.Stdout, map[string][]string{
					"sensitivePatterns": patterns,
				})
			}
			fmt.Printf("\033[1mActive sensitive-file deny patterns (%d):\033[0m\n", len(patterns))
			for _, p := range patterns {
				fmt.Printf("  %s\n", p)
			}
			return nil
		}

		database, err := openDB(dbPath)
		if err != nil {
			return err
		}
		defer database.Close()

		stats, err := database.GetStats()
		if err != nil {
			return fmt.Errorf("failed to get stats: %w", err)
		}

		if jsonOutput {
			indexSize := getFileSize(dbPath)
			lastIndexed := ""
			if !stats.IndexedAt.IsZero() {
				lastIndexed = stats.IndexedAt.Format(time.RFC3339)
			}
			return (output.JSONFormatter{}).WriteJSON(os.Stdout, output.StatusPayload{
				DatabasePath:   dbPath,
				TotalFiles:     stats.TotalFiles,
				FilesSize:      stats.TotalSize,
				FilesSizeHuman: indexer.FormatBytes(stats.TotalSize),
				IndexSize:      indexSize,
				IndexSizeHuman: indexer.FormatBytes(indexSize),
				LastIndexed:    lastIndexed,
				Extensions:     stats.ExtensionCount,
				Features:       featureStatesToOutput(featureRegistry),
			})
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
		fmt.Printf("Commit:      %s\n", GitCommit)
		fmt.Printf("Built:       %s\n", BuildDate)
		fmt.Printf("Description: %s\n", AppDesc)
		fmt.Printf("Config:      %s\n", configPath)
		fmt.Printf("Database:    %s\n", dbPath)
	},
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVar(&configPath, "config", config.DefaultPath(), "Config file path (TOML)")
	rootCmd.PersistentFlags().StringVar(&dbPath, "db", defaultDBPath(), "Database file path")
	rootCmd.PersistentFlags().StringVar(&featuresFlag, "features", "", "Comma-separated feature flag overrides (e.g., react_ui,-other; env: SEARCH_FEATURES)")

	// Index command flags
	indexCmd.Flags().BoolVar(&silent, "silent", false, "Silent mode - no output during indexing")
	indexCmd.Flags().BoolVar(&includeSensitive, "include-sensitive", false, "Index files matching the default sensitive-file deny list")
	indexCmd.Flags().BoolVar(&forceHash, "force-hash", false, "Always recompute SHA-256 hash even when mtime and size match")
	indexCmd.Flags().BoolVar(&pruneMissing, "prune", false, "Remove index entries for files that no longer exist (scoped to the indexed path)")
	indexCmd.Flags().StringArrayVar(&allowSensitive, "allow-sensitive", nil, "Override specific sensitive-file deny patterns (can be repeated)")
	indexCmd.Flags().BoolVar(&jsonOutput, "json", false, "Output result as JSON (suppresses progress output)")
	indexCmd.Flags().StringArrayVar(&excludes, "exclude", nil, "Patterns to exclude (can be repeated)")
	indexCmd.Flags().Int64Var(&maxFileSize, "max-size", 1<<20, "Max file size to index content (bytes)")

	// Query command flags
	queryCmd.Flags().IntVar(&limit, "limit", 20, "Maximum results to return")
	queryCmd.Flags().StringVar(&extFilter, "ext", "", "Filter by file extension (e.g., .go)")
	queryCmd.Flags().StringVar(&pathFilter, "path", "", "Filter by path prefix")
	queryCmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results as JSON")

	// Status command flags
	statusCmd.Flags().BoolVar(&jsonOutput, "json", false, "Output status as JSON")
	statusCmd.Flags().BoolVar(&showSensitive, "show-sensitive", false, "Print active sensitive-file deny patterns")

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
