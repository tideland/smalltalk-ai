//go:build !bbolt

package main

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const engineName = "sqlite"

// sqliteStore owns one connection with the production adapter's durability settings.
//
// Implements: J-03@1/AC-09.
type sqliteStore struct{ db *sql.DB }

// openStorage opens the existing pinned SQLite driver with explicit file creation.
//
// Implements: J-03@1/AC-09.
func openStorage(path string, create bool) (storage, error) {
	if err := preparePath(path, create); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	q := u.Query()
	q.Set("mode", "rw")
	q.Add("_pragma", "busy_timeout(1000)")
	q.Add("_pragma", "synchronous(FULL)")
	if sqliteFullFsync {
		q.Add("_pragma", "fullfsync(ON)")
	}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &sqliteStore{db}
	if create {
		tx, beginErr := db.Begin()
		if beginErr != nil {
			db.Close()
			return nil, beginErr
		}
		defer tx.Rollback()
		for _, statement := range []string{
			"CREATE TABLE project (singleton INTEGER PRIMARY KEY CHECK (singleton = 1), snapshot BLOB NOT NULL)",
			"CREATE TABLE revisions (kind TEXT NOT NULL, identifier TEXT NOT NULL, version INTEGER NOT NULL, content BLOB NOT NULL, PRIMARY KEY (kind, identifier, version))",
			"PRAGMA user_version = 1",
		} {
			if _, err = tx.Exec(statement); err != nil {
				break
			}
		}
		if err == nil {
			err = tx.Commit()
		}
	} else {
		var version int
		err = db.QueryRow("PRAGMA user_version").Scan(&version)
		if err == nil && version != 1 {
			err = fmt.Errorf("unsupported SQLite experiment schema %d", version)
		}
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Save mirrors the production graph-first write order and immutable revision checks.
//
// Implements: J-03@1/AC-09.
func (s *sqliteStore) Save(value record, fail bool) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO project VALUES (1, ?) ON CONFLICT(singleton) DO UPDATE SET snapshot = excluded.snapshot", value.Snapshot); err != nil {
		return err
	}
	if fail {
		return errInjected
	}
	for _, revision := range value.Revisions {
		if _, err := tx.Exec("INSERT INTO revisions VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING", revision.Kind, revision.Identifier, revision.Version, []byte(revision.Text)); err != nil {
			return err
		}
		var content []byte
		if err := tx.QueryRow("SELECT content FROM revisions WHERE kind = ? AND identifier = ? AND version = ?", revision.Kind, revision.Identifier, revision.Version).Scan(&content); err != nil {
			return err
		}
		if string(content) != revision.Text {
			return fmt.Errorf("immutable revision conflict")
		}
	}
	return tx.Commit()
}

// Load reads graph and revisions from the same consistent transaction.
//
// Implements: J-03@1/AC-09.
func (s *sqliteStore) Load() (record, error) {
	var value record
	tx, err := s.db.Begin()
	if err != nil {
		return value, err
	}
	defer tx.Rollback()
	if err := tx.QueryRow("SELECT snapshot FROM project WHERE singleton = 1").Scan(&value.Snapshot); err != nil {
		return value, err
	}
	rows, err := tx.Query("SELECT kind, identifier, version, content FROM revisions")
	if err != nil {
		return value, err
	}
	defer rows.Close()
	for rows.Next() {
		var revision revision
		var content []byte
		if err := rows.Scan(&revision.Kind, &revision.Identifier, &revision.Version, &content); err != nil {
			return value, err
		}
		revision.Text = string(content)
		value.Revisions = append(value.Revisions, revision)
	}
	if err := rows.Err(); err != nil {
		return value, err
	}
	if err := rows.Close(); err != nil {
		return value, err
	}
	sortRevisions(value.Revisions)
	return value, tx.Commit()
}

// Close releases the SQLite handle and its connection.
//
// Implements: J-03@1/AC-09.
func (s *sqliteStore) Close() error { return s.db.Close() }

// Settings reports the actual connection-level SQLite durability settings.
//
// Implements: J-03@1/AC-09.
func (s *sqliteStore) Settings() string {
	var synchronous, fullfsync int
	var journal string
	must(s.db.QueryRow("PRAGMA synchronous").Scan(&synchronous))
	must(s.db.QueryRow("PRAGMA fullfsync").Scan(&fullfsync))
	must(s.db.QueryRow("PRAGMA journal_mode").Scan(&journal))
	return fmt.Sprintf("sqlite synchronous=%d fullfsync=%d journal_mode=%s", synchronous, fullfsync, journal)
}
