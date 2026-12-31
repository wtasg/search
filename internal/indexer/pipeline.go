package indexer

import (
	"fmt"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/wtasg/search/internal/db"
	"github.com/wtasg/search/internal/privacy"
	"github.com/wtasg/search/internal/scanner"
)

// Categorized error kind keys recorded in IndexResult.ErrorCounts.
const (
	ErrKindDBLookup = "db_lookup"
	ErrKindHash     = "hash"
	ErrKindRead     = "read"
	ErrKindDBWrite  = "db_write"
)

// Hasher computes a content fingerprint for change detection.
type Hasher interface {
	Hash(path string) (string, error)
}

// ContentReader extracts searchable text content from a file.
type ContentReader interface {
	Read(path string, maxSize int64) (string, error)
}

// BatchWriter persists batches of file records and FTS content.
type BatchWriter interface {
	WriteBatch(items []db.BatchItem) (int, error)
}

// ProgressReporter receives serialized, monotonic indexing progress updates.
type ProgressReporter interface {
	Report(current, total int64, currentFile string)
}

type defaultHasher struct{}

func (defaultHasher) Hash(path string) (string, error) {
	return scanner.ComputeHash(path)
}

type defaultContentReader struct{}

func (defaultContentReader) Read(path string, maxSize int64) (string, error) {
	return scanner.ReadContent(path, maxSize)
}

type dbBatchWriter struct {
	db *db.DB
}

func (w dbBatchWriter) WriteBatch(items []db.BatchItem) (int, error) {
	return w.db.BatchUpsertWithFTS(items)
}

type callbackReporter struct {
	fn ProgressCallback
}

func (r callbackReporter) Report(current, total int64, currentFile string) {
	if r.fn != nil {
		r.fn(current, total, currentFile)
	}
}

// PipelineConfig configures concurrency and batching for IndexParallel.
type PipelineConfig struct {
	Workers       int
	BatchSize     int
	UseMtimeFast  bool
	ForceHash     bool
	RedactSecrets bool
	Hasher        Hasher
	ContentReader ContentReader
	BatchWriter   BatchWriter
	Progress      ProgressReporter
}

// DefaultPipelineConfig returns balanced defaults for parallel indexing.
func DefaultPipelineConfig(database *db.DB) PipelineConfig {
	workers := runtime.NumCPU()
	if workers < 2 {
		workers = 2
	}
	if workers > 8 {
		workers = 8
	}
	return PipelineConfig{
		Workers:       workers,
		BatchSize:     256,
		Hasher:        defaultHasher{},
		ContentReader: defaultContentReader{},
		BatchWriter:   dbBatchWriter{db: database},
	}
}

func (c *PipelineConfig) normalize(database *db.DB) {
	if c.Workers <= 0 {
		c.Workers = 4
	}
	if c.BatchSize <= 0 {
		c.BatchSize = 256
	}
	if c.Hasher == nil {
		c.Hasher = defaultHasher{}
	}
	if c.ContentReader == nil {
		c.ContentReader = defaultContentReader{}
	}
	if c.BatchWriter == nil && database != nil {
		c.BatchWriter = dbBatchWriter{db: database}
	}
}

type processedFile struct {
	path    string
	size    int64
	item    *db.BatchItem
	skipped bool
	errKind string
	err     error
}

// IndexParallel performs single-pass scanning, bounded parallel hashing and
// content extraction, and single-writer batched SQLite transactions.
// Progress reports are emitted from the single writer loop so they are
// serialized and strictly monotonic.
func (idx *Indexer) IndexParallel(root string, cfg PipelineConfig, progress ProgressCallback) (*IndexResult, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve path: %w", err)
	}

	cfg.normalize(idx.db)
	if cfg.Progress == nil && progress != nil {
		cfg.Progress = callbackReporter{fn: progress}
	}
	redactSecrets := cfg.RedactSecrets || idx.redactSecrets

	result := &IndexResult{
		ErrorCounts: make(map[string]int64),
	}

	files, scanErrs := scanner.Scan(absRoot, idx.opts)
	results := make(chan processedFile, cfg.Workers*4)

	var wg sync.WaitGroup

	// Bounded worker pool for DB lookup, optional mtime+size fast-path, hashing, and reading.
	for w := 0; w < cfg.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for file := range files {
				existing, err := idx.db.GetFileByPath(file.Path)
				if err != nil {
					results <- processedFile{path: file.Path, size: file.Size, errKind: ErrKindDBLookup, err: err}
					continue
				}

				// Fast-path: skip SHA-256 hashing when size and mtime match.
				if cfg.UseMtimeFast && !cfg.ForceHash && existing != nil &&
					existing.Size == file.Size && existing.ModifiedAt.Equal(file.ModifiedAt) {
					results <- processedFile{path: file.Path, size: file.Size, skipped: true}
					continue
				}

				hash, err := cfg.Hasher.Hash(file.Path)
				if err != nil {
					results <- processedFile{path: file.Path, size: file.Size, errKind: ErrKindHash, err: err}
					continue
				}

				if existing != nil && existing.ContentHash == hash {
					results <- processedFile{path: file.Path, size: file.Size, skipped: true}
					continue
				}

				var content string
				if scanner.IsTextFile(file.Path) && file.Size > 0 && file.Size <= idx.maxFileSize {
					c, err := cfg.ContentReader.Read(file.Path, idx.maxFileSize)
					if err != nil {
						results <- processedFile{path: file.Path, size: file.Size, errKind: ErrKindRead, err: err}
						continue
					}
					if redactSecrets && c != "" {
						c = privacy.RedactSecrets(c)
					}
					content = c
				}

				results <- processedFile{
					path: file.Path,
					size: file.Size,
					item: &db.BatchItem{
						Record: &db.FileRecord{
							Path:        file.Path,
							Name:        file.Name,
							Extension:   file.Extension,
							Size:        file.Size,
							ModifiedAt:  file.ModifiedAt,
							ContentHash: hash,
						},
						Content: content,
					},
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	// Single writer loop batches transactions and emits serialized progress reports.
	batch := make([]db.BatchItem, 0, cfg.BatchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		written, err := cfg.BatchWriter.WriteBatch(batch)
		if err != nil {
			failed := int64(len(batch))
			result.Errors += failed
			result.ErrorCounts[ErrKindDBWrite] += failed
			batch = batch[:0]
			return
		}
		result.IndexedFiles += int64(written)
		batch = batch[:0]
	}

	for res := range results {
		result.TotalFiles++
		result.TotalBytes += res.size

		if cfg.Progress != nil {
			cfg.Progress.Report(result.TotalFiles, 0, res.path)
		}

		if res.err != nil {
			result.Errors++
			result.ErrorCounts[res.errKind]++
			continue
		}
		if res.skipped {
			result.SkippedFiles++
			continue
		}
		if res.item != nil {
			batch = append(batch, *res.item)
			if len(batch) >= cfg.BatchSize {
				flush()
			}
		}
	}
	flush()

	if err := <-scanErrs; err != nil {
		return result, fmt.Errorf("scan completed with errors: %w", err)
	}
	return result, nil
}
