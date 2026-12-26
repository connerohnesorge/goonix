// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/store"
)

// AddToStoreText writes a text object and registers it in the DB.
func (s *Store) AddToStoreText(name, contents string) (logicalPath string, err error) {
	refs, err := s.ScanReferences([]byte(contents))
	if err != nil {
		return "", err
	}
	logicalPath, err = s.pathConfig().StorePathForText(name, contents, refs...)
	if err != nil {
		return "", err
	}
	phys := PhysicalPath(s.Root, logicalPath)
	if err := os.MkdirAll(filepath.Dir(phys), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(phys, []byte(contents), 0o444); err != nil {
		return "", err
	}
	if err := MakeReadOnly(phys); err != nil {
		return "", err
	}
	return logicalPath, s.registerPath(logicalPath, "", 0, refs)
}

// AddToStoreFlat copies a single file into the store (flat NAR fingerprint).
func (s *Store) AddToStoreFlat(sourceFile, name string) (logicalPath string, err error) {
	logicalPath, err = s.pathConfig().StorePathForFilesystemPath(sourceFile, name)
	if err != nil {
		return "", err
	}
	phys := PhysicalPath(s.Root, logicalPath)
	if err := copyFile(sourceFile, phys); err != nil {
		return "", err
	}
	if err := MakeReadOnly(phys); err != nil {
		return "", err
	}
	narHash, narSize, err := FlatNarHashAndSize(sourceFile)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := store.DumpPath(&buf, sourceFile); err != nil {
		return "", err
	}
	refs, err := s.ScanReferences(buf.Bytes())
	if err != nil {
		return "", err
	}
	return logicalPath, s.registerPath(logicalPath, narHash, narSize, refs)
}

// AddToStoreRecursive copies a directory tree into the store.
func (s *Store) AddToStoreRecursive(sourceDir, name string) (logicalPath string, err error) {
	logicalPath, err = s.pathConfig().StorePathForFilesystemPath(sourceDir, name)
	if err != nil {
		return "", err
	}
	phys := PhysicalPath(s.Root, logicalPath)
	if err := store.CopyPathToStore(sourceDir, phys); err != nil {
		return "", err
	}
	if err := MakeReadOnly(phys); err != nil {
		return "", err
	}
	narHash, narSize, err := NarHashAndSize(phys)
	if err != nil {
		return "", err
	}
	refs, err := s.ScanPathReferences(logicalPath)
	if err != nil {
		return "", err
	}
	return logicalPath, s.registerPath(logicalPath, narHash, narSize, refs)
}

// ImportNAR streams the NAR in r into logicalPath. It hashes the NAR while
// unpacking it into a temporary directory beside the store object, and only
// moves it into place and registers it when the hash equals expectNarHash
// (if given). Memory use does not grow with the NAR size.
func (s *Store) ImportNAR(logicalPath string, r io.Reader, expectNarHash string) error {
	phys := PhysicalPath(s.Root, logicalPath)
	if err := os.MkdirAll(filepath.Dir(phys), 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(filepath.Dir(phys), ".import-")
	if err != nil {
		return err
	}
	defer func() { _ = RemoveStoreTree(tmpDir) }()
	h := sha256.New()
	counted := &countingReader{r: io.TeeReader(r, h)}
	tmp := filepath.Join(tmpDir, "nar")
	if err := unpackNAR(counted, tmp); err != nil {
		return err
	}
	// Hash any bytes the NAR reader left unread, so trailing data fails the
	// hash check instead of being ignored.
	if _, err := io.Copy(io.Discard, counted); err != nil {
		return err
	}
	got := nixbase32.EncodeToString(h.Sum(nil))
	if expectNarHash != "" && got != expectNarHash {
		return fmt.Errorf("nar hash mismatch: got %s want %s", got, expectNarHash)
	}
	// Another process may have fetched the same path and be using it already.
	unlock, err := s.LockPaths(logicalPath)
	if err != nil {
		return err
	}
	defer unlock()
	if ok, err := s.HasPath(logicalPath); err != nil || ok {
		return err
	}
	if err := RemoveStoreTree(phys); err != nil {
		return err
	}
	if err := MoveStoreTree(tmp, phys); err != nil {
		return err
	}
	refs, err := s.ScanPathReferences(logicalPath)
	if err != nil {
		return err
	}
	return s.registerPath(logicalPath, got, counted.n, refs)
}

// MoveStoreTree renames a store object. Moving a directory updates its ".."
// entry, which needs write permission on the directory itself, so its mode is
// changed for the move and put back afterwards.
func MoveStoreTree(from, to string) error {
	fi, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return os.Rename(from, to)
	}
	if err := os.Chmod(from, 0o755); err != nil {
		return err
	}
	if err := os.Rename(from, to); err != nil {
		return err
	}
	return os.Chmod(to, fi.Mode().Perm())
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// RemoveStoreTree deletes a store object. Store directories are read-only
// (0555), and unlinking an entry needs write permission on its directory,
// so it makes the directories writable first. A missing path is not an error.
func RemoveStoreTree(path string) error {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return nil
	}
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(p, 0o755)
		}
		return nil
	})
	return os.RemoveAll(path)
}

func (s *Store) registerPath(logicalPath, narHash string, narSize int64, refs []string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT OR REPLACE INTO ValidPaths(path, narHash, narSize) VALUES (?, ?, ?)`, logicalPath, narHash, narSize); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM Refs WHERE referrer = ?`, logicalPath); err != nil {
		return err
	}
	for _, ref := range refs {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO Refs(referrer, reference) VALUES (?, ?)`, logicalPath, ref); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// IsValidPath reports whether logicalPath is registered.
func (s *Store) IsValidPath(logicalPath string) (bool, error) {
	return s.isValidPathQuery(logicalPath)
}

// PathMeta is the registered NAR metadata Nix puts in structured-attrs path info.
type PathMeta struct {
	NarHash string
	NarSize int64
	Refs    []string
}

// QueryPathMeta returns the registered NAR hash (nixbase32, no prefix), size, and references.
func (s *Store) QueryPathMeta(logicalPath string) (PathMeta, error) {
	var meta PathMeta
	err := s.DB.QueryRow(`SELECT narHash, narSize FROM ValidPaths WHERE path = ?`, logicalPath).Scan(&meta.NarHash, &meta.NarSize)
	if err != nil {
		return PathMeta{}, err
	}
	meta.Refs, err = s.QueryReferences(logicalPath)
	if err != nil {
		return PathMeta{}, err
	}
	return meta, nil
}

// QueryReferences returns direct references of logicalPath.
func (s *Store) QueryReferences(logicalPath string) ([]string, error) {
	rows, err := s.DB.Query(`SELECT reference FROM Refs WHERE referrer = ? ORDER BY reference`, logicalPath)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return nil, err
		}
		out = append(out, ref)
	}
	return out, rows.Err()
}

// RecordDerivationOutput links a built output path to its derivation.
func (s *Store) RecordDerivationOutput(drvPath, outputID, outPath string) error {
	_, err := s.DB.Exec(`INSERT OR REPLACE INTO DerivationOutputs(drvPath, id, path) VALUES (?, ?, ?)`, drvPath, outputID, outPath)
	return err
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o444)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

// VerifyFlatOutput checks a fixed-output flat hash against a built file (raw content, not NAR).
func VerifyFlatOutput(filePath, wantBase16, algo string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}
	if algo == "" {
		algo = "sha256"
	}
	var gotBase16 string
	switch algo {
	case "md5":
		sum := md5.Sum(data)
		gotBase16 = hex.EncodeToString(sum[:])
	case "sha256":
		sum := sha256.Sum256(data)
		gotBase16 = hex.EncodeToString(sum[:])
	case "sha1":
		sum := sha1.Sum(data)
		gotBase16 = hex.EncodeToString(sum[:])
	case "sha512":
		sum := sha512.Sum512(data)
		gotBase16 = hex.EncodeToString(sum[:])
	default:
		return fmt.Errorf("unknown hash algorithm '%s', expect 'md5', 'sha1', 'sha256', or 'sha512'", algo)
	}
	if gotBase16 != wantBase16 {
		return &OutputHashMismatch{GotBase16: gotBase16}
	}
	return nil
}

// OutputHashMismatch is a fixed-output digest that is not the one the derivation specified.
type OutputHashMismatch struct {
	GotBase16 string
}

func (e *OutputHashMismatch) Error() string {
	return "hash mismatch"
}

// VerifyRecursiveOutput checks a fixed-output recursive hash.
func VerifyRecursiveOutput(path, wantBase16 string) error {
	gotHash, _, err := NarHashAndSize(path)
	if err != nil {
		return err
	}
	raw, err := nixhash.ParseAny("sha256:"+gotHash, nil)
	if err != nil {
		return err
	}
	gotBase16 := raw.Format(nixhash.Base16, false)
	if gotBase16 != wantBase16 {
		return &OutputHashMismatch{GotBase16: gotBase16}
	}
	return nil
}
