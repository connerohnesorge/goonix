// Copyright 2026 The goonix authors
//
// SPDX-License-Identifier: Apache-2.0

package local

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// nixDatabase is where Nix on this machine keeps what is in /nix/store.
const nixDatabase = "/nix/var/nix/db/db.sqlite"

// Closure finds out what a store path refers to, what that refers to, and so on:
// in the store at root, which may be empty, or else in Nix's own. It is nil if
// neither has the path. It does not write to them.
func Closure(root, logicalPath string) (map[string][]string, error) {
	if root != "" {
		closure, err := queryClosure(filepath.Join(root, "db.sqlite"), logicalPath,
			`SELECT path FROM ValidPaths WHERE path = ?`,
			`SELECT reference, reference FROM Refs WHERE referrer = ? ORDER BY reference`)
		if closure != nil || err != nil {
			return closure, err
		}
	}
	return queryClosure(nixDatabase, logicalPath,
		`SELECT id FROM ValidPaths WHERE path = ?`,
		`SELECT id, path FROM Refs JOIN ValidPaths ON reference = id WHERE referrer = ? ORDER BY path`)
}

// queryClosure gets the key of a path from the first query. The second gives the
// keys and paths of its references for that key.
func queryClosure(database, logicalPath, keyQuery, refsQuery string) (map[string][]string, error) {
	if _, err := os.Stat(database); err != nil {
		return nil, nil
	}
	// A reader takes part in the write-ahead log, and creates it if nobody else
	// does. A user who may not do so reads the file as it is, which is all there
	// is without a log.
	if idle, err := databaseIdle(database); err == nil {
		closure, err := queryDatabase(database, "immutable=1", logicalPath, keyQuery, refsQuery)
		if now, statErr := databaseIdle(database); statErr == nil && now == idle {
			return closure, err
		}
	}
	return queryDatabase(database, "mode=ro&_pragma=busy_timeout(10000)", logicalPath, keyQuery, refsQuery)
}

type databaseState struct {
	size     int64
	modified time.Time
}

// databaseIdle fails if somebody has the database open to write to it, or left
// it like that. While the result stays the same, nobody has written to it.
func databaseIdle(database string) (databaseState, error) {
	for _, suffix := range []string{"-wal", "-journal"} {
		if _, err := os.Lstat(database + suffix); !os.IsNotExist(err) {
			return databaseState{}, os.ErrExist
		}
	}
	info, err := os.Stat(database)
	if err != nil {
		return databaseState{}, err
	}
	return databaseState{info.Size(), info.ModTime()}, nil
}

func queryDatabase(database, options, logicalPath, keyQuery, refsQuery string) (map[string][]string, error) {
	file := filepath.ToSlash(database)
	if !strings.HasPrefix(file, "/") {
		file = "/" + file // C:/dir is file:///C:/dir
	}
	uri := url.URL{Scheme: "file", Path: file, RawQuery: options}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	defer db.Close()

	type node struct {
		key  any
		path string
	}
	root := node{path: logicalPath}
	if err := db.QueryRow(keyQuery, logicalPath).Scan(&root.key); err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	stmt, err := db.Prepare(refsQuery)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	closure := map[string][]string{logicalPath: nil}
	for todo := []node{root}; len(todo) > 0; {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		rows, err := stmt.Query(n.key)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var ref node
			if err := rows.Scan(&ref.key, &ref.path); err != nil {
				rows.Close()
				return nil, err
			}
			closure[n.path] = append(closure[n.path], ref.path)
			if _, ok := closure[ref.path]; !ok {
				closure[ref.path] = nil
				todo = append(todo, ref)
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return closure, nil
}
