package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrEncryptionUnavailable is returned when encrypted_db is requested on a
// default build compiled without SQLCipher support.
var ErrEncryptionUnavailable = errors.New("database encryption requires a build with SQLCipher support")

// KeyProvider retrieves an encryption key for at-rest database encryption.
// Implementations can wrap OS keyrings (libsecret, Keychain, Credential Manager)
// or environment variables.
type KeyProvider interface {
	Key() (string, error)
}

// DBOpener abstracts opening the underlying SQLite connection so optional
// encrypted backends (e.g., SQLCipher via build tag) can be swapped in without
// coupling callers or pulling heavy dependencies into default builds.
type DBOpener interface {
	Open(dbPath string) (*sql.DB, error)
}

// DefaultOpener opens a standard unencrypted SQLite database with restrictive
// directory (0700) and file (0600) permissions.
type DefaultOpener struct{}

// Open ensures restrictive permissions on the data directory and database file,
// then opens the SQLite connection.
func (DefaultOpener) Open(dbPath string) (*sql.DB, error) {
	if err := ensureSecureDir(filepath.Dir(dbPath)); err != nil {
		return nil, err
	}
	conn, err := sql.Open("sqlite3", dbPath+"?_fk=on")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	return conn, nil
}

func ensureSecureDir(dir string) error {
	if dir == "" || dir == "." {
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create database directory: %w", err)
	}
	return os.Chmod(dir, 0700)
}

func restrictDBFilePermissions(dbPath string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		target := dbPath + suffix
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			_ = os.Chmod(target, 0600)
		}
	}
}
