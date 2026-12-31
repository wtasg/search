package indexer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/privacy"
	"github.com/wtasg/search/internal/scanner"
)

// IndexResult contains statistics from an indexing operation
type IndexResult struct {
	TotalFiles   int64
	IndexedFiles int64
	SkippedFiles int64
	Errors       int64
	TotalBytes   int64
	ErrorCounts  map[string]int64
}

// ProgressCallback is called during indexing to report progress
type ProgressCallback func(current, total int64, currentFile string)

// Indexer orchestrates file scanning and database insertion
type Indexer struct {
	db            *db.DB
	opts          scanner.ScanOptions
	maxFileSize   int64
	redactSecrets bool
}

// SetSecretRedaction enables or disables redacting common secret patterns before FTS indexing.
func (idx *Indexer) SetSecretRedaction(enabled bool) {
	idx.redactSecrets = enabled
}

// New creates a new Indexer
func New(database *db.DB, opts scanner.ScanOptions) *Indexer {
	if opts.MaxFileSize == 0 {
		opts.MaxFileSize = 1 << 20 // 1MB default
	}
	return &Indexer{
		db:          database,
		opts:        opts,
		maxFileSize: opts.MaxFileSize,
	}
}

// Index indexes all files in the given root directory
func (idx *Indexer) Index(root string, progress ProgressCallback) (*IndexResult, error) {
	// Resolve to absolute path
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	// First pass: count files for progress
	var totalCount int64
	files, errs := scanner.Scan(absRoot, idx.opts)
	for range files {
		totalCount++
	}
	if err := <-errs; err != nil {
		return nil, fmt.Errorf("failed to scan directory: %w", err)
	}

	// Second pass: index files
	result := &IndexResult{}
	var currentCount int64

	files, errs = scanner.Scan(absRoot, idx.opts)
	for file := range files {
		atomic.AddInt64(&currentCount, 1)
		atomic.AddInt64(&result.TotalFiles, 1)
		atomic.AddInt64(&result.TotalBytes, file.Size)

		if progress != nil {
			progress(currentCount, totalCount, file.Path)
		}

		// Check if file needs reindexing
		existing, err := idx.db.GetFileByPath(file.Path)
		if err != nil {
			atomic.AddInt64(&result.Errors, 1)
			continue
		}

		// Compute hash for change detection
		hash, err := scanner.ComputeHash(file.Path)
		if err != nil {
			atomic.AddInt64(&result.Errors, 1)
			continue
		}

		// Skip if unchanged
		if existing != nil && existing.ContentHash == hash {
			atomic.AddInt64(&result.SkippedFiles, 1)
			continue
		}

		// Create file record
		record := &db.FileRecord{
			Path:        file.Path,
			Name:        file.Name,
			Extension:   file.Extension,
			Size:        file.Size,
			ModifiedAt:  file.ModifiedAt,
			ContentHash: hash,
		}

		// Insert/update file record
		id, err := idx.db.UpsertFile(record)
		if err != nil {
			atomic.AddInt64(&result.Errors, 1)
			continue
		}

		// Extract and index content for text files
		if scanner.IsTextFile(file.Path) && file.Size > 0 && file.Size <= idx.maxFileSize {
			content, err := scanner.ReadContent(file.Path, idx.maxFileSize)
			if err == nil && content != "" {
				if idx.redactSecrets {
					content = privacy.RedactSecrets(content)
				}
				if err := idx.db.UpdateFTSContent(id, file.Path, file.Name, content); err != nil {
					atomic.AddInt64(&result.Errors, 1)
					continue
				}
			}
		} else {
			// Update FTS with just path and name
			if err := idx.db.UpdateFTSContent(id, file.Path, file.Name, ""); err != nil {
				atomic.AddInt64(&result.Errors, 1)
				continue
			}
		}

		atomic.AddInt64(&result.IndexedFiles, 1)
	}

	if err := <-errs; err != nil {
		return result, fmt.Errorf("scan completed with errors: %w", err)
	}

	return result, nil
}

// CleanupMissing removes files from the index that no longer exist on disk,
// strictly scoped to paths under root. Existence is checked with os.Stat so
// the result matches what the scanner can index: a dangling symlink (target
// removed, link still present) counts as missing because the default scanner
// skips symlinks, so such a row could never be refreshed. Cleanup only
// removes index rows; it never touches the filesystem.
func (idx *Indexer) CleanupMissing(root string) (int, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return 0, fmt.Errorf("failed to resolve root path: %w", err)
	}
	paths, err := idx.db.ListPathsUnderRoot(absRoot)
	if err != nil {
		return 0, fmt.Errorf("failed to list indexed paths: %w", err)
	}
	var missing []string
	for _, p := range paths {
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return 0, nil
	}
	if err := idx.db.DeleteMissingFiles(missing); err != nil {
		return 0, fmt.Errorf("failed to delete missing files: %w", err)
	}
	return len(missing), nil
}

// FormatBytes formats bytes into human-readable format
func FormatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// ValidatePath checks if a path exists and is a directory
func ValidatePath(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("path does not exist: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a directory: %s", path)
	}
	return nil
}
