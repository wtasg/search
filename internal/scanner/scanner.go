package scanner

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wtasg/search/internal/privacy"
)

// FileInfo contains information about a scanned file
type FileInfo struct {
	Path       string
	Name       string
	Extension  string
	Size       int64
	ModifiedAt time.Time
	IsDir      bool
}

// ScanOptions configures the scanner behavior
type ScanOptions struct {
	ExcludePatterns   []string
	MaxFileSize       int64 // Max size for content extraction
	FollowSymlinks    bool
	RespectGitignore  bool
	SensitivityFilter privacy.SensitivityFilter
}

// DefaultScanOptions returns sensible defaults
func DefaultScanOptions() ScanOptions {
	return ScanOptions{
		ExcludePatterns: []string{
			// Version control
			".git",
			".svn",
			".hg",
			// Dependencies & package manager caches
			"node_modules",
			"bower_components",
			"vendor",
			".npm",
			".yarn",
			".pnpm-store",
			".bun",
			".pip",
			".cargo",
			".rustup",
			".gradle",
			".m2",
			// Python environments & caches
			"__pycache__",
			".venv",
			"venv",
			".pytest_cache",
			".mypy_cache",
			".ruff_cache",
			".tox",
			".nox",
			// General, tool & build caches
			".cache",
			".parcel-cache",
			".turbo",
			".eslintcache",
			".terraform",
			// Build outputs & artifacts
			"dist",
			"build",
			"out",
			"target",
			"coverage",
			".next",
			".nuxt",
			".svelte-kit",
			".angular",
			// Editors & OS metadata
			".idea",
			".vscode",
			".DS_Store",
			// Databases
			"*.db",
			"*.sqlite",
			"*.sqlite3",
		},
		MaxFileSize:       1 << 20, // 1MB
		FollowSymlinks:    false,
		RespectGitignore:  true,
		SensitivityFilter: privacy.NewDefaultFilter(),
	}
}

// textExtensions are file extensions that contain indexable text
var textExtensions = map[string]bool{
	// Plain text
	".txt": true, ".md": true, ".rst": true, ".text": true,
	// Code
	".go": true, ".py": true, ".js": true, ".ts": true, ".jsx": true, ".tsx": true,
	".java": true, ".c": true, ".cpp": true, ".cc": true, ".h": true, ".hpp": true,
	".rs": true, ".rb": true, ".php": true, ".swift": true, ".kt": true, ".kts": true,
	".scala": true, ".clj": true, ".ex": true, ".exs": true, ".erl": true,
	".hs": true, ".lua": true, ".pl": true, ".pm": true, ".r": true,
	".cs": true, ".fs": true, ".vb": true, ".m": true, ".mm": true,
	".sh": true, ".bash": true, ".zsh": true, ".fish": true, ".ps1": true,
	".sql": true, ".graphql": true, ".gql": true,
	// Config
	".json": true, ".yaml": true, ".yml": true, ".toml": true, ".xml": true,
	".ini": true, ".env": true, ".conf": true, ".cfg": true, ".properties": true,
	// Web
	".html": true, ".htm": true, ".css": true, ".scss": true, ".sass": true, ".less": true,
	".vue": true, ".svelte": true,
	// Documentation
	".adoc": true, ".org": true, ".tex": true, ".latex": true,
	// Data
	".csv": true, ".tsv": true,
	// Misc
	".dockerfile": true, ".makefile": true, ".cmake": true,
	".gitignore": true, ".dockerignore": true, ".editorconfig": true,
}

// Scan walks a directory and returns file info through channels
func Scan(root string, opts ScanOptions) (<-chan FileInfo, <-chan error) {
	files := make(chan FileInfo, 100)
	errs := make(chan error, 1)

	go func() {
		defer close(files)
		defer close(errs)

		var gi gitignoreMatcher

		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil // Skip inaccessible paths
			}

			// Check exclusions (skip root itself)
			name := d.Name()
			if path != root {
				if opts.SensitivityFilter != nil && opts.SensitivityFilter.IsSensitive(name, d.IsDir()) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}

				for _, pattern := range opts.ExcludePatterns {
					if matched, _ := filepath.Match(pattern, name); matched {
						if d.IsDir() {
							return filepath.SkipDir
						}
						return nil
					}
				}

				if opts.RespectGitignore && gi.isIgnored(path, d.IsDir()) {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
			}

			if d.IsDir() {
				if opts.RespectGitignore {
					gi.pushDir(path)
				}
				return nil
			}

			info, err := d.Info()
			if err != nil {
				return nil
			}

			// Skip symlinks if not following
			if !opts.FollowSymlinks && info.Mode()&os.ModeSymlink != 0 {
				return nil
			}

			ext := strings.ToLower(filepath.Ext(name))

			files <- FileInfo{
				Path:       path,
				Name:       name,
				Extension:  ext,
				Size:       info.Size(),
				ModifiedAt: info.ModTime(),
				IsDir:      false,
			}

			return nil
		})

		if err != nil {
			errs <- err
		}
	}()

	return files, errs
}

// IsTextFile returns true if the file extension indicates a text file
func IsTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if textExtensions[ext] {
		return true
	}

	// Check for extensionless files that are commonly text
	name := strings.ToLower(filepath.Base(path))
	switch name {
	case "makefile", "dockerfile", "vagrantfile", "gemfile", "rakefile",
		"readme", "license", "changelog", "authors", "contributors",
		"todo", "copying", "install", "news":
		return true
	}

	return false
}

// ReadContent reads the text content of a file up to maxSize bytes
func ReadContent(path string, maxSize int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	// Limit reader to maxSize
	reader := io.LimitReader(file, maxSize)

	// Read content
	var builder strings.Builder
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	for scanner.Scan() {
		builder.WriteString(scanner.Text())
		builder.WriteString(" ")
	}

	if err := scanner.Err(); err != nil {
		return "", err
	}

	return builder.String(), nil
}

// ComputeHash computes SHA256 hash of a file
func ComputeHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}
