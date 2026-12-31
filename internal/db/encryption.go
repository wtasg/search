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

// Open ensures restrictive permissions on the data directory and database file
// before opening the SQLite connection (avoiding a creation-time umask window).
func (DefaultOpener) Open(dbPath string) (*sql.DB, error) {
	if err := ensureSecureDir(filepath.Dir(dbPath)); err != nil {
		return nil, err
	}
	if err := ensureSecureDBFile(dbPath); err != nil {
		return nil, err
	}
	conn, err := sql.Open("sqlite3", dbPath+"?_fk=on&_busy_timeout=5000&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	return conn, nil
}

func ensureSecureDBFile(dbPath string) error {
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return fmt.Errorf("failed to create database file: %w", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(dbPath, 0600)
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

func restrictDBFilePermissions(dbPath string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		target := dbPath + suffix
		info, err := os.Stat(target)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if !info.IsDir() {
			if err := os.Chmod(target, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}
