package storage

import (
	"database/sql"
	"fmt"
	"time"
	"github.com/yontmee/sxev-00/internal/model"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

const schema = `
CREATE TABLE IF NOT EXISTS events (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    timestamp  DATETIME DEFAULT CURRENT_TIMESTAMP,
    event_type TEXT,
    old_value  TEXT,
    new_value  TEXT,
    detail     TEXT
);`

// Store wraps a *sql.DB with SXEV-00 event-log helpers.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path and ensures the schema
// exists. Use ":memory:" for an ephemeral store (handy in tests).
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %q: %w", path, err)
	}
	// SQLite handles concurrency best with a single writer connection.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the underlying database handle.
func (s *Store) Close() error { return s.db.Close() }

// Insert writes one event. If e.Timestamp is zero, the DB default (now) is used.
func (s *Store) Insert(e model.Event) error {
	if e.Timestamp.IsZero() {
		_, err := s.db.Exec(
			`INSERT INTO events (event_type, old_value, new_value, detail) VALUES (?, ?, ?, ?)`,
			e.EventType, e.OldValue, e.NewValue, e.Detail,
		)
		return err
	}
	_, err := s.db.Exec(
		`INSERT INTO events (timestamp, event_type, old_value, new_value, detail) VALUES (?, ?, ?, ?, ?)`,
		e.Timestamp.UTC().Format("2006-01-02 15:04:05"), e.EventType, e.OldValue, e.NewValue, e.Detail,
	)
	return err
}

// InsertMany writes a batch of events in a single transaction.
func (s *Store) InsertMany(events []model.Event) error {
	if len(events) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO events (timestamp, event_type, old_value, new_value, detail) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	for _, e := range events {
		ts := e.Timestamp
		if ts.IsZero() {
			ts = time.Now()
		}
		if _, err := stmt.Exec(ts.UTC().Format("2006-01-02 15:04:05"), e.EventType, e.OldValue, e.NewValue, e.Detail); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// Recent returns up to limit events, newest first.
func (s *Store) Recent(limit int) ([]model.Event, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(
		`SELECT id, timestamp, event_type, old_value, new_value, detail
		 FROM events ORDER BY id DESC LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []model.Event
	for rows.Next() {
		var (
			e     model.Event
			tsStr string
		)
		if err := rows.Scan(&e.ID, &tsStr, &e.EventType, &e.OldValue, &e.NewValue, &e.Detail); err != nil {
			return nil, err
		}
		// SQLite stores our timestamps as "2006-01-02 15:04:05" (UTC).
		if t, perr := time.Parse("2006-01-02 15:04:05", tsStr); perr == nil {
			e.Timestamp = t.UTC()
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
