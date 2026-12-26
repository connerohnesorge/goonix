// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nix-community/go-nix/pkg/nixbase32"
	"github.com/nix-community/go-nix/pkg/nixhash"

	"github.com/connerohnesorge/goonix/store"
)

// AddToStoreText adds a text object that refers to every valid path whose hash
// part it contains, as Nix's toFile does with the context of its argument.
func (s *Store) AddToStoreText(name, contents string) (logicalPath string, err error) {
	refs, err := s.ScanReferences([]byte(contents))
	if err != nil {
		return "", err
	}
	logicalPath, err = s.pathConfig().StorePathForText(name, contents, refs...)
	if err != nil {
		return "", err
	}
	return logicalPath, s.add(logicalPath, refs, func(phys string) error {
		return store.WriteTextToStore(phys, contents)
	})
}

// AddToStore copies the file, symlink or directory at source into the store,
// as `nix-store --add` does. A source has no references.
func (s *Store) AddToStore(source, name string) (logicalPath string, err error) {
	logicalPath, err = s.pathConfig().StorePathForFilesystemPath(source, name)
	if err != nil {
		return "", err
	}
	return logicalPath, s.add(logicalPath, nil, func(phys string) error {
		if err := store.CopyPathToStore(source, phys); err != nil {
			return err
		}
		// The path was computed from an earlier read of the source.
		copied, err := s.pathConfig().StorePathForFilesystemPath(phys, name)
		if err != nil {
			return err
		}
		if copied != logicalPath {
			return errors.Join(fmt.Errorf("'%s' changed while it was being added to the store", source), RemoveStoreTree(phys))
		}
		return nil
	})
}

// add has write put an object at the physical path of logicalPath, and makes
// it valid. write must be atomic. An object that is there without being valid
// is replaced: it may be half of one, or changed since.
func (s *Store) add(logicalPath string, refs []string, write func(phys string) error) error {
	if ok, err := s.HasPath(logicalPath); err != nil || ok {
		return err
	}
	unlock, err := s.LockPaths(logicalPath)
	if err != nil {
		return err
	}
	defer unlock()
	// Another process may have added it, and be using it already.
	if ok, err := s.HasPath(logicalPath); err != nil || ok {
		return err
	}
	phys := PhysicalPath(s.Root, logicalPath)
	if err := write(phys); err != nil {
		return err
	}
	if err := MakeReadOnly(phys); err != nil {
		return err
	}
	narHash, narSize, err := NarHashAndSize(phys)
	if err != nil {
		return err
	}
	return s.RegisterPath(PathInfo{Path: logicalPath, PathMeta: PathMeta{NarHash: narHash, NarSize: narSize, Refs: refs}})
}

// ImportPath streams the NAR in r into info.Path and registers it with the
// rest of info. It hashes the NAR while unpacking it into a temporary
// directory beside the store object, and only moves it into place when its
// hash is info.NarHash and its size is info.NarSize. What info.Path refers to
// must be valid. Memory use does not grow with the NAR size.
//
// After reading r it locks the path. When someone else has that lock, it calls
// waiting, if that is not nil, and gives up when ctx is done.
func (s *Store) ImportPath(ctx context.Context, info PathInfo, r io.Reader, waiting func()) error {
	phys := PhysicalPath(s.Root, info.Path)
	if err := os.MkdirAll(filepath.Dir(phys), 0o755); err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp(filepath.Dir(phys), ".import-")
	if err != nil {
		return err
	}
	defer func() { _ = RemoveStoreTree(tmpDir) }()
	h := sha256.New()
	// One byte more than expected is enough to see that the NAR is too long,
	// however much a hostile archive would expand to.
	counted := &countingReader{r: io.TeeReader(io.LimitReader(r, info.NarSize+1), h)}
	tmp := filepath.Join(tmpDir, "nar")
	unpackErr := unpackNAR(counted, tmp)
	if counted.n > info.NarSize {
		return fmt.Errorf("size mismatch importing path '%s'; wanted: %d, got more", info.Path, info.NarSize)
	}
	if unpackErr != nil {
		return unpackErr
	}
	// Hash any bytes the NAR reader left unread, so trailing data fails the
	// checks instead of being ignored.
	if _, err := io.Copy(io.Discard, counted); err != nil {
		return err
	}
	if got := nixbase32.EncodeToString(h.Sum(nil)); got != info.NarHash {
		return fmt.Errorf("hash mismatch importing path '%s'; wanted: sha256:%s, got: sha256:%s", info.Path, info.NarHash, got)
	}
	if counted.n != info.NarSize {
		return fmt.Errorf("size mismatch importing path '%s'; wanted: %d, got: %d", info.Path, info.NarSize, counted.n)
	}
	for _, ref := range info.Refs {
		if ref == info.Path {
			continue
		}
		if ok, err := s.IsValidPath(ref); err != nil {
			return err
		} else if !ok {
			return fmt.Errorf("cannot import '%s': its reference '%s' is not valid", info.Path, ref)
		}
	}
	// Another process may have fetched the same path and be using it already.
	unlock, err := s.LockPathsContext(ctx, waiting, info.Path)
	if err != nil {
		return err
	}
	defer unlock()
	if ok, err := s.HasPath(info.Path); err != nil || ok {
		return err
	}
	// What is there is not valid. It stays whole until it is gone.
	if err := MoveStoreTree(phys, filepath.Join(tmpDir, "old")); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := MoveStoreTree(tmp, phys); err != nil {
		return err
	}
	return s.RegisterPath(info)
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

// RegisterPath marks info.Path valid, replacing what was known about it.
func (s *Store) RegisterPath(info PathInfo) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT OR REPLACE INTO ValidPaths(path, narHash, narSize, registrationTime, deriver, sigs, ca) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		info.Path, info.NarHash, info.NarSize, time.Now().Unix(), info.Deriver, strings.Join(info.Sigs, " "), info.CA); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM Refs WHERE referrer = ?`, info.Path); err != nil {
		return err
	}
	for _, ref := range info.Refs {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO Refs(referrer, reference) VALUES (?, ?)`, info.Path, ref); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RegisterValidPath marks logicalPath valid. Deriver, signatures and content
// address are left empty: RegisterPath takes those.
func (s *Store) RegisterValidPath(logicalPath, narHash string, narSize int64, refs []string) error {
	return s.RegisterPath(PathInfo{Path: logicalPath, PathMeta: PathMeta{NarHash: narHash, NarSize: narSize, Refs: refs}})
}

// IsValidPath reports whether logicalPath is registered.
func (s *Store) IsValidPath(logicalPath string) (bool, error) {
	var one int
	err := s.DB.QueryRow(`SELECT 1 FROM ValidPaths WHERE path = ?`, logicalPath).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// PathInfo is a store path with what the store knows about it.
type PathInfo struct {
	Path string
	PathMeta
}

// PathMeta is what the store knows about a valid path.
type PathMeta struct {
	NarHash string // nixbase32 SHA-256, without a prefix
	NarSize int64
	Refs    []string
	Deriver string   // the store path of the .drv, or empty
	Sigs    []string // "keyname:base64", as a binary cache gave them
	CA      string   // content address, or empty
}

// QueryPathMeta returns what the store knows about logicalPath, which must be
// valid.
func (s *Store) QueryPathMeta(logicalPath string) (PathMeta, error) {
	var meta PathMeta
	var sigs string
	err := s.DB.QueryRow(`SELECT coalesce(narHash, ''), narSize, deriver, sigs, ca FROM ValidPaths WHERE path = ?`, logicalPath).
		Scan(&meta.NarHash, &meta.NarSize, &meta.Deriver, &sigs, &meta.CA)
	if err != nil {
		return PathMeta{}, err
	}
	meta.Sigs = strings.Fields(sigs)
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
