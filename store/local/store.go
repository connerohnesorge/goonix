// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

// Package local implements the on-disk Nix store (Phase 4b).
package local

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"

	"github.com/connerohnesorge/goonix/store"
	"github.com/connerohnesorge/goonix/store/place"

	_ "modernc.org/sqlite"
)

// Store is a content-addressed store with SQLite metadata.
type Store struct {
	Root    string
	pathCfg store.Config
	DB      *sql.DB
}

// OpenStore opens or creates a store at physical root (logical paths use /nix/store unless configured).
func OpenStore(physicalRoot string) (*Store, error) {
	return OpenStoreWithConfig(physicalRoot, store.Config{})
}

const maxConnections = 8

// OpenStoreWithConfig opens a store with a custom logical store directory prefix.
func OpenStoreWithConfig(physicalRoot string, cfg store.Config) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(physicalRoot, "store"), 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(physicalRoot, "db.sqlite")
	// Another goonix process may hold a write transaction: wait for it
	// instead of failing with "database is locked". WAL lets readers run
	// alongside one writer.
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	// Each connection has files open, and any number of builds and downloads use
	// the store at a time. Nothing may start a query inside
	// another one, since the last connection could be taken.
	db.SetMaxOpenConns(maxConnections)
	db.SetMaxIdleConns(maxConnections)
	// Switching a new database to WAL fails at once when another process does
	// the same, whatever the timeout, so one opens it at a time.
	unlock, err := LockFile(filepath.Join(physicalRoot, "db.lock"), true)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	defer unlock()
	s := &Store{Root: physicalRoot, pathCfg: cfg, DB: db}
	if err := s.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) pathConfig() store.Config { return s.pathCfg }

// Config returns the logical store path configuration.
func (s *Store) Config() store.Config { return s.pathCfg }

// StoreDir is the logical prefix for store paths (NIX_STORE_DIR style).
func (s *Store) StoreDir() string { return s.pathCfg.LogicalStoreDir() }

func (s *Store) initSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS ValidPaths (path TEXT PRIMARY KEY, narHash TEXT, narSize INTEGER NOT NULL DEFAULT 0,
			registrationTime INTEGER NOT NULL DEFAULT 0, deriver TEXT NOT NULL DEFAULT '', sigs TEXT NOT NULL DEFAULT '', ca TEXT NOT NULL DEFAULT '')`,
		`CREATE TABLE IF NOT EXISTS Refs (referrer TEXT, reference TEXT, PRIMARY KEY(referrer, reference))`,
		`CREATE TABLE IF NOT EXISTS DerivationOutputs (drvPath TEXT, id TEXT, path TEXT, PRIMARY KEY(drvPath, id))`,
		// Paths that gc has forgotten and may not have deleted yet.
		`CREATE TABLE IF NOT EXISTS GcPending (path TEXT PRIMARY KEY)`,
		`CREATE TABLE IF NOT EXISTS GcRoots (root TEXT PRIMARY KEY, path TEXT NOT NULL)`,
	}
	for _, q := range stmts {
		if _, err := s.DB.Exec(q); err != nil {
			return err
		}
	}
	return s.addMissingColumns()
}

// addMissingColumns brings the ValidPaths table of an older store up to date.
func (s *Store) addMissingColumns() error {
	for _, col := range []struct{ name, def string }{
		{"narHash", "TEXT"},
		{"narSize", "INTEGER NOT NULL DEFAULT 0"},
		{"registrationTime", "INTEGER NOT NULL DEFAULT 0"},
		{"deriver", "TEXT NOT NULL DEFAULT ''"},
		{"sigs", "TEXT NOT NULL DEFAULT ''"},
		{"ca", "TEXT NOT NULL DEFAULT ''"},
	} {
		var n int
		if err := s.DB.QueryRow(`SELECT count(*) FROM pragma_table_info('ValidPaths') WHERE name = ?`, col.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := s.DB.Exec(`ALTER TABLE ValidPaths ADD COLUMN ` + col.name + ` ` + col.def); err != nil {
			return err
		}
	}
	return nil
}

// WriteDerivation writes a .drv file using store computation helpers.
func (s *Store) WriteDerivation(content []byte, drvPath string) error {
	d, err := store.ReadDerivation(bytes.NewReader(content))
	if err != nil {
		return err
	}
	refs := append([]string(nil), d.InputSources...)
	for in := range d.InputDerivations {
		refs = append(refs, in)
	}
	phys := PhysicalPath(s.Root, drvPath)
	// The path names the content, so nothing is left to do for a file that is
	// valid and as it should be. Older stores did not record the hash.
	if meta, err := s.QueryPathMeta(drvPath); err == nil && meta.NarHash != "" {
		if old, err := os.ReadFile(phys); err == nil && bytes.Equal(old, content) {
			return nil
		}
	}
	unlock, err := s.LockPaths(drvPath)
	if err != nil {
		return err
	}
	defer unlock()
	// Another process may have written the file since, and be using it.
	// Windows also refuses to rename over a read-only file.
	if old, err := os.ReadFile(phys); err != nil || !bytes.Equal(old, content) {
		if err := place.Text(phys, string(content)); err != nil {
			return err
		}
	}
	if err := MakeReadOnly(phys); err != nil {
		return err
	}
	narHash, narSize, err := NarHashAndSize(phys)
	if err != nil {
		return err
	}
	return s.RegisterValidPath(drvPath, narHash, narSize, refs)
}

// Close closes the metadata database.
func (s *Store) Close() error {
	if s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

// PhysicalPath maps a logical store path to the physical layout.
func PhysicalPath(root, logical string) string {
	if root == "" {
		return logical
	}
	base := filepath.Base(logical)
	return filepath.Join(root, "store", base)
}
