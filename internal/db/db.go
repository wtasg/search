package db

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

// FileRecord represents a file in the database
type FileRecord struct {
	ID          int64
	Path        string
	Name        string
	Extension   string
	Size        int64
	ModifiedAt  time.Time
	IndexedAt   time.Time
	ContentHash string
	Content     string
}

// SearchResult represents a search result
type SearchResult struct {
	Path      string
	Name      string
	Extension string
	Size      int64
	Snippet   string
	Rank      float64
}

// Stats represents index statistics
type Stats struct {
	TotalFiles     int64
	TotalSize      int64
	IndexedAt      time.Time
	ExtensionCount map[string]int64
}

// DB wraps the SQLite database connection
type DB struct {
	conn *sql.DB
}

// New creates a new database connection using DefaultOpener and enforces
// restrictive 0700/0600 permissions on the directory, database, and WAL/SHM files.
func New(dbPath string) (*DB, error) {
	return NewWithOpener(dbPath, DefaultOpener{})
}

// NewWithOpener creates a new database connection using the supplied DBOpener.
func NewWithOpener(dbPath string, opener DBOpener) (*DB, error) {
	if opener == nil {
		opener = DefaultOpener{}
	}
	conn, err := opener.Open(dbPath)
	if err != nil {
		return nil, err
	}

	db := &DB{conn: conn}
	if err := db.InitSchema(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}
	if err := restrictDBFilePermissions(dbPath); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to restrict database permissions: %w", err)
	}

	return db, nil
}

// Close closes the database connection
func (db *DB) Close() error {
	return db.conn.Close()
}

// InitSchema creates the database schema
func (db *DB) InitSchema() error {
	schema := `
		CREATE TABLE IF NOT EXISTS files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			path TEXT UNIQUE NOT NULL,
			name TEXT NOT NULL,
			extension TEXT,
			size INTEGER,
			modified_at DATETIME,
			indexed_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			content_hash TEXT
		);

		CREATE INDEX IF NOT EXISTS idx_files_path ON files(path);
		CREATE INDEX IF NOT EXISTS idx_files_extension ON files(extension);
		CREATE INDEX IF NOT EXISTS idx_files_name ON files(name);

		CREATE VIRTUAL TABLE IF NOT EXISTS files_fts USING fts5(
			path,
			name,
			content,
			tokenize='porter unicode61'
		);
	`

	_, err := db.conn.Exec(schema)
	return err
}

// UpsertFile inserts or updates a file record
func (db *DB) UpsertFile(f *FileRecord) (int64, error) {
	query := `
		INSERT INTO files (path, name, extension, size, modified_at, indexed_at, content_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			name = excluded.name,
			extension = excluded.extension,
			size = excluded.size,
			modified_at = excluded.modified_at,
			indexed_at = excluded.indexed_at,
			content_hash = excluded.content_hash
		RETURNING id
	`

	var id int64
	err := db.conn.QueryRow(query,
		f.Path, f.Name, f.Extension, f.Size, f.ModifiedAt, time.Now(), f.ContentHash,
	).Scan(&id)

	return id, err
}

// UpdateFTSContent updates the FTS content for a file
func (db *DB) UpdateFTSContent(id int64, path, name, content string) error {
	// Delete old entry if exists
	deleteQuery := `DELETE FROM files_fts WHERE rowid = ?`
	if _, err := db.conn.Exec(deleteQuery, id); err != nil {
		// Ignore errors - entry might not exist
	}

	// Insert new entry
	insertQuery := `INSERT INTO files_fts(rowid, path, name, content) VALUES (?, ?, ?, ?)`
	_, err := db.conn.Exec(insertQuery, id, path, name, content)
	return err
}

// GetFileByPath retrieves a file record by path
func (db *DB) GetFileByPath(path string) (*FileRecord, error) {
	query := `
		SELECT id, path, name, extension, size, modified_at, indexed_at, content_hash
		FROM files WHERE path = ?
	`

	f := &FileRecord{}
	err := db.conn.QueryRow(query, path).Scan(
		&f.ID, &f.Path, &f.Name, &f.Extension, &f.Size, &f.ModifiedAt, &f.IndexedAt, &f.ContentHash,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	return f, err
}

// Search performs a full-text search
func (db *DB) Search(query string, limit int, extFilter, pathFilter string) ([]SearchResult, error) {
	sqlQuery := `
		SELECT 
			f.path,
			f.name,
			f.extension,
			f.size,
			snippet(files_fts, 2, '>>>', '<<<', '...', 32) as snippet,
			bm25(files_fts) as rank
		FROM files_fts
		JOIN files f ON f.id = files_fts.rowid
		WHERE files_fts MATCH ?
	`

	args := []interface{}{query}

	if extFilter != "" {
		sqlQuery += " AND f.extension = ?"
		args = append(args, extFilter)
	}
	if pathFilter != "" {
		sqlQuery += " AND f.path LIKE ?"
		args = append(args, pathFilter+"%")
	}

	sqlQuery += " ORDER BY rank LIMIT ?"
	args = append(args, limit)

	rows, err := db.conn.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		if err := rows.Scan(&r.Path, &r.Name, &r.Extension, &r.Size, &r.Snippet, &r.Rank); err != nil {
			return nil, err
		}
		results = append(results, r)
	}

	return results, rows.Err()
}

func buildFTSQuery(query string, searchFilename, searchContent, searchPath bool) string {
	var ftsColumns []string
	if searchPath {
		ftsColumns = append(ftsColumns, "path")
	}
	if searchFilename {
		ftsColumns = append(ftsColumns, "name")
	}
	if searchContent {
		ftsColumns = append(ftsColumns, "content")
	}
	if len(ftsColumns) == 0 {
		ftsColumns = []string{"path", "name", "content"}
	}
	// Parentheses ensure the column filter applies to the entire expression, not just the first term.
	return fmt.Sprintf("{%s}: (%s)", strings.Join(ftsColumns, " "), query)
}

func scanSearchResults(rows *sql.Rows) ([]SearchResult, error) {
	var results []SearchResult
	for rows.Next() {
		var r SearchResult
		if err := rows.Scan(&r.Path, &r.Name, &r.Extension, &r.Size, &r.Snippet, &r.Rank); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, rows.Err()
}

// SearchAdvanced performs a full-text search with mode options
func (db *DB) SearchAdvanced(query string, limit int, extFilter, pathFilter string,
	caseSensitive, searchFilename, searchContent, searchPath bool) ([]SearchResult, error) {

	ftsQuery := buildFTSQuery(query, searchFilename, searchContent, searchPath)

	sqlQuery := `
		SELECT 
			f.path,
			f.name,
			f.extension,
			f.size,
			snippet(files_fts, 2, '>>>', '<<<', '...', 32) as snippet,
			bm25(files_fts) as rank
		FROM files_fts
		JOIN files f ON f.id = files_fts.rowid
		WHERE files_fts MATCH ?
	`

	args := []interface{}{ftsQuery}

	if extFilter != "" {
		sqlQuery += " AND f.extension = ?"
		args = append(args, extFilter)
	}
	if pathFilter != "" {
		sqlQuery += " AND f.path LIKE ?"
		args = append(args, pathFilter+"%")
	}

	sqlQuery += " ORDER BY rank LIMIT ?"
	args = append(args, limit)

	rows, err := db.conn.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanSearchResults(rows)
}

// SearchFilter holds parameterized SQL filters applied alongside an FTS5 query.
type SearchFilter struct {
	Extensions              []string
	PathFilters             []string
	PathPrefix              string
	MinSize                 *int64
	MinSizeExclusive        bool
	MaxSize                 *int64
	MaxSizeExclusive        bool
	ModifiedAfter           *time.Time
	ModifiedAfterExclusive  bool
	ModifiedBefore          *time.Time
	ModifiedBeforeExclusive bool
}

// SearchFiltered performs a full-text search (or metadata-only filter query if
// query is empty) with strictly parameterized SQL filter predicates.
func (db *DB) SearchFiltered(query string, limit int, filter SearchFilter,
	searchFilename, searchContent, searchPath bool) ([]SearchResult, error) {

	if limit <= 0 {
		limit = 20
	}

	var args []interface{}
	var sqlQuery string

	if query != "" {
		ftsQuery := buildFTSQuery(query, searchFilename, searchContent, searchPath)
		sqlQuery = `
			SELECT
				f.path,
				f.name,
				f.extension,
				f.size,
				snippet(files_fts, 2, '>>>', '<<<', '...', 32) as snippet,
				bm25(files_fts) as rank
			FROM files_fts
			JOIN files f ON f.id = files_fts.rowid
			WHERE files_fts MATCH ?
		`
		args = append(args, ftsQuery)
	} else {
		sqlQuery = `
			SELECT
				f.path,
				f.name,
				f.extension,
				f.size,
				'' as snippet,
				0 as rank
			FROM files f
			WHERE 1=1
		`
	}

	if len(filter.Extensions) > 0 {
		placeholders := make([]string, len(filter.Extensions))
		for i, ext := range filter.Extensions {
			placeholders[i] = "?"
			args = append(args, ext)
		}
		sqlQuery += " AND f.extension IN (" + strings.Join(placeholders, ",") + ")"
	}
	if filter.PathPrefix != "" {
		sqlQuery += " AND f.path LIKE ?"
		args = append(args, filter.PathPrefix+"%")
	}
	for _, pf := range filter.PathFilters {
		sqlQuery += " AND instr(f.path, ?) > 0"
		args = append(args, pf)
	}
	if filter.MinSize != nil {
		op := ">="
		if filter.MinSizeExclusive {
			op = ">"
		}
		sqlQuery += " AND f.size " + op + " ?"
		args = append(args, *filter.MinSize)
	}
	if filter.MaxSize != nil {
		op := "<="
		if filter.MaxSizeExclusive {
			op = "<"
		}
		sqlQuery += " AND f.size " + op + " ?"
		args = append(args, *filter.MaxSize)
	}
	if filter.ModifiedAfter != nil {
		op := ">="
		if filter.ModifiedAfterExclusive {
			op = ">"
		}
		sqlQuery += " AND julianday(f.modified_at) " + op + " julianday(?)"
		args = append(args, filter.ModifiedAfter.UTC().Format(time.RFC3339Nano))
	}
	if filter.ModifiedBefore != nil {
		op := "<="
		if filter.ModifiedBeforeExclusive {
			op = "<"
		}
		sqlQuery += " AND julianday(f.modified_at) " + op + " julianday(?)"
		args = append(args, filter.ModifiedBefore.UTC().Format(time.RFC3339Nano))
	}

	if query != "" {
		sqlQuery += " ORDER BY rank LIMIT ?"
	} else {
		sqlQuery += " ORDER BY f.modified_at DESC LIMIT ?"
	}
	args = append(args, limit)

	rows, err := db.conn.Query(sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanSearchResults(rows)
}

// GetStats returns index statistics
func (db *DB) GetStats() (*Stats, error) {
	stats := &Stats{
		ExtensionCount: make(map[string]int64),
	}

	// Total files and size
	err := db.conn.QueryRow(`SELECT COUNT(*), COALESCE(SUM(size), 0) FROM files`).Scan(&stats.TotalFiles, &stats.TotalSize)
	if err != nil {
		return nil, err
	}

	// Last indexed time
	var indexedAt sql.NullString
	db.conn.QueryRow(`SELECT MAX(indexed_at) FROM files`).Scan(&indexedAt)
	if indexedAt.Valid && indexedAt.String != "" {
		// Try parsing common SQLite datetime formats
		formats := []string{
			time.RFC3339,
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05.999999999",
			"2006-01-02 15:04:05",
			"2006-01-02T15:04:05Z",
		}
		for _, format := range formats {
			if t, err := time.Parse(format, indexedAt.String); err == nil {
				stats.IndexedAt = t
				break
			}
		}
	}

	// Extension counts
	rows, err := db.conn.Query(`SELECT COALESCE(extension, ''), COUNT(*) FROM files GROUP BY extension ORDER BY COUNT(*) DESC LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var ext string
		var count int64
		if err := rows.Scan(&ext, &count); err != nil {
			return nil, err
		}
		if ext == "" {
			ext = "(no extension)"
		}
		stats.ExtensionCount[ext] = count
	}

	return stats, rows.Err()
}

// BatchItem bundles a file record and its extracted FTS content for batched writes.
type BatchItem struct {
	Record  *FileRecord
	Content string
}

// BatchUpsertWithFTS inserts/updates records and their FTS5 entries inside a single transaction.
func (db *DB) BatchUpsertWithFTS(items []BatchItem) (int, error) {
	if len(items) == 0 {
		return 0, nil
	}

	tx, err := db.conn.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	upsertStmt, err := tx.Prepare(`
		INSERT INTO files (path, name, extension, size, modified_at, indexed_at, content_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			name = excluded.name,
			extension = excluded.extension,
			size = excluded.size,
			modified_at = excluded.modified_at,
			indexed_at = excluded.indexed_at,
			content_hash = excluded.content_hash
		RETURNING id
	`)
	if err != nil {
		return 0, err
	}
	defer upsertStmt.Close()

	delFTSStmt, err := tx.Prepare(`DELETE FROM files_fts WHERE rowid = ?`)
	if err != nil {
		return 0, err
	}
	defer delFTSStmt.Close()

	insFTSStmt, err := tx.Prepare(`INSERT INTO files_fts(rowid, path, name, content) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer insFTSStmt.Close()

	now := time.Now()
	written := 0
	for _, item := range items {
		f := item.Record
		var id int64
		if err := upsertStmt.QueryRow(
			f.Path, f.Name, f.Extension, f.Size, f.ModifiedAt, now, f.ContentHash,
		).Scan(&id); err != nil {
			// Transaction will roll back via defer, so 0 rows were committed.
			return 0, err
		}
		if _, err := delFTSStmt.Exec(id); err != nil {
			return 0, err
		}
		if _, err := insFTSStmt.Exec(id, f.Path, f.Name, item.Content); err != nil {
			return 0, err
		}
		written++
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return written, nil
}

// ListPathsUnderRoot returns all indexed file paths strictly inside root.
// Uses substr equality rather than LIKE so '_', '%', and '\' in paths are matched literally.
func (db *DB) ListPathsUnderRoot(root string) ([]string, error) {
	prefix := strings.TrimRight(root, string(filepath.Separator)) + string(filepath.Separator)
	rows, err := db.conn.Query(`SELECT path FROM files WHERE substr(path, 1, length(?)) = ?`, prefix, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// DeleteMissingFiles removes files (and their FTS entries) that no longer exist at their paths.
func (db *DB) DeleteMissingFiles(paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	tx, err := db.conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	delFTSStmt, err := tx.Prepare("DELETE FROM files_fts WHERE rowid IN (SELECT id FROM files WHERE path = ?)")
	if err != nil {
		return err
	}
	defer delFTSStmt.Close()

	stmt, err := tx.Prepare("DELETE FROM files WHERE path = ?")
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, path := range paths {
		if _, err := delFTSStmt.Exec(path); err != nil {
			return err
		}
		if _, err := stmt.Exec(path); err != nil {
			return err
		}
	}

	return tx.Commit()
}
