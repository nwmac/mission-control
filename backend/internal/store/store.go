// Package store is the SQLite-backed store for the backend.
//
// Schema changes are numbered migrations tracked with PRAGMA user_version, so
// an existing database file is upgraded in place on startup.
package store

import (
	"context"
	"crypto/cipher"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver: no CGO, static binary
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("already exists")
	ErrInUse     = errors.New("in use")
)

type Store struct {
	db   *sql.DB
	aead cipher.AEAD // encrypts tokens
}

var migrations = []string{
	// 1: projects (first version)
	`DROP TABLE IF EXISTS items;
	CREATE TABLE IF NOT EXISTS projects (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		name       TEXT    NOT NULL,
		owner      TEXT    NOT NULL,
		repo       TEXT    NOT NULL,
		board_url  TEXT    NOT NULL DEFAULT '',
		github     TEXT    NOT NULL,
		synced_at  INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	CREATE UNIQUE INDEX IF NOT EXISTS projects_repo ON projects (lower(owner), lower(repo));`,

	// 2: release plans, issue/label/milestone/board caches, sync bookkeeping
	`CREATE TABLE release_plans (
		id                    INTEGER PRIMARY KEY AUTOINCREMENT,
		name                  TEXT    NOT NULL,
		description           TEXT    NOT NULL DEFAULT '',
		mode                  TEXT    NOT NULL,          -- 'separate' | 'combined'
		feature_complete_days INTEGER NOT NULL DEFAULT 0,
		bug_complete_days     INTEGER NOT NULL DEFAULT 0,
		code_complete_days    INTEGER NOT NULL DEFAULT 0,
		code_freeze_days      INTEGER NOT NULL,
		created_at            INTEGER NOT NULL,
		updated_at            INTEGER NOT NULL
	);
	CREATE UNIQUE INDEX release_plans_name ON release_plans (lower(name));

	ALTER TABLE projects ADD COLUMN release_plan_id INTEGER REFERENCES release_plans(id);
	ALTER TABLE projects ADD COLUMN sync_status TEXT NOT NULL DEFAULT 'never';
	ALTER TABLE projects ADD COLUMN sync_message TEXT NOT NULL DEFAULT '';
	ALTER TABLE projects ADD COLUMN sync_started_at INTEGER;
	ALTER TABLE projects ADD COLUMN sync_finished_at INTEGER;

	CREATE TABLE sync_state (
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		resource   TEXT    NOT NULL,   -- repo | labels | milestones | issues | board
		etag       TEXT    NOT NULL DEFAULT '',
		watermark  TEXT    NOT NULL DEFAULT '',
		pages      INTEGER NOT NULL DEFAULT 0,
		synced_at  INTEGER,
		PRIMARY KEY (project_id, resource)
	);

	CREATE TABLE issues (
		project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number       INTEGER NOT NULL,
		is_pr        INTEGER NOT NULL,
		title        TEXT    NOT NULL,
		state        TEXT    NOT NULL,
		state_reason TEXT    NOT NULL DEFAULT '',
		author       TEXT    NOT NULL DEFAULT '',
		assignees    TEXT    NOT NULL DEFAULT '[]',
		labels       TEXT    NOT NULL DEFAULT '[]',
		milestone    INTEGER,
		comments     INTEGER NOT NULL DEFAULT 0,
		html_url     TEXT    NOT NULL,
		created_at   INTEGER NOT NULL,
		updated_at   INTEGER NOT NULL,
		closed_at    INTEGER,
		PRIMARY KEY (project_id, number)
	);
	CREATE INDEX issues_state ON issues (project_id, is_pr, state);
	CREATE INDEX issues_milestone ON issues (project_id, milestone);

	CREATE TABLE labels (
		project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		name        TEXT    NOT NULL,
		color       TEXT    NOT NULL,
		description TEXT    NOT NULL DEFAULT '',
		PRIMARY KEY (project_id, name)
	);

	CREATE TABLE milestones (
		project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number        INTEGER NOT NULL,
		title         TEXT    NOT NULL,
		description   TEXT    NOT NULL DEFAULT '',
		state         TEXT    NOT NULL,
		due_on        INTEGER,
		open_issues   INTEGER NOT NULL,
		closed_issues INTEGER NOT NULL,
		html_url      TEXT    NOT NULL,
		updated_at    INTEGER NOT NULL,
		closed_at     INTEGER,
		PRIMARY KEY (project_id, number)
	);

	CREATE TABLE boards (
		project_id    INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
		gh_id         TEXT    NOT NULL,
		title         TEXT    NOT NULL,
		url           TEXT    NOT NULL,
		closed        INTEGER NOT NULL,
		gh_updated_at INTEGER NOT NULL,
		fields        TEXT    NOT NULL   -- JSON []github.BoardField (options carry colours)
	);

	CREATE TABLE board_items (
		project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		item_id      TEXT    NOT NULL,
		type         TEXT    NOT NULL,
		content_type TEXT    NOT NULL DEFAULT '',
		number       INTEGER,
		repo         TEXT    NOT NULL DEFAULT '',
		title        TEXT    NOT NULL,
		url          TEXT    NOT NULL DEFAULT '',
		state        TEXT    NOT NULL DEFAULT '',
		archived     INTEGER NOT NULL,
		updated_at   INTEGER NOT NULL,
		fields       TEXT    NOT NULL,   -- JSON map[name]github.FieldValue
		PRIMARY KEY (project_id, item_id)
	);`,

	// 3: release dates set in Workbench. Kept apart from milestones because that
	// table is replaced whenever GitHub reports a change.
	`CREATE TABLE release_dates (
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number     INTEGER NOT NULL,   -- milestone number
		date       INTEGER NOT NULL,   -- UTC midnight
		PRIMARY KEY (project_id, number)
	);`,

	// 4: projects and release plans became custom resources and this database a cache.
	// A row belongs to the SoftwareProject with its uid. Rows without one (and the
	// release_plans and release_dates tables) are data from before, kept for import.
	`ALTER TABLE projects ADD COLUMN uid TEXT NOT NULL DEFAULT '';
	DROP INDEX projects_repo;
	CREATE UNIQUE INDEX projects_uid ON projects (uid) WHERE uid <> '';`,

	// 5: what the issue reports need. The columns fill as the history is (re)read.
	`ALTER TABLE issues ADD COLUMN merged_at INTEGER;
	ALTER TABLE issues ADD COLUMN closed_by TEXT NOT NULL DEFAULT '';
	ALTER TABLE issues ADD COLUMN bot INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE issues ADD COLUMN base_ref TEXT NOT NULL DEFAULT '';
	CREATE TABLE releases (
		project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		tag          TEXT    NOT NULL,
		published_at INTEGER NOT NULL,
		PRIMARY KEY (project_id, tag)
	);`,

	// 6: GitHub tokens, per-item board sync, and noticing issues that no longer exist
	`CREATE TABLE tokens (
		name       TEXT    PRIMARY KEY COLLATE NOCASE,
		secret     BLOB    NOT NULL,   -- encrypted, see tokens.go
		login      TEXT    NOT NULL DEFAULT '',
		scopes     TEXT    NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);
	ALTER TABLE projects ADD COLUMN token_name TEXT NOT NULL DEFAULT '';
	ALTER TABLE projects ADD COLUMN token_rev INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE board_items ADD COLUMN version TEXT NOT NULL DEFAULT '';
	ALTER TABLE issues ADD COLUMN seen_at INTEGER NOT NULL DEFAULT 0;`,

	// 7: when board items changed status. Items are read again to learn since when they
	// have their current one. Not a cache: GitHub does not keep this.
	`CREATE TABLE board_changes (
		project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		board      TEXT    NOT NULL,   -- a project's board can be changed, and changed back
		item_id    TEXT    NOT NULL,
		number     INTEGER NOT NULL,
		repo       TEXT    NOT NULL,
		field      TEXT    NOT NULL,
		value      TEXT    NOT NULL,   -- as on the board; '' when it was cleared
		option_id  TEXT    NOT NULL,
		at         INTEGER NOT NULL,
		PRIMARY KEY (project_id, board, item_id, field, at)
	);
	CREATE INDEX board_items_number ON board_items (project_id, number);
	UPDATE board_items SET version = '';`,

	// 8: when a change was first read, which tells since when all changes are known
	`ALTER TABLE board_changes ADD COLUMN seen_at INTEGER NOT NULL DEFAULT 0;
	UPDATE board_changes SET seen_at = CAST(strftime('%s', 'now') AS INTEGER) * 1000;`,

	// 9: issues can come from another repository than pull requests, so their numbers can be
	// the same. Pull requests keep the title of their milestone, which can be of the other one.
	`CREATE TABLE issues_new (
		project_id      INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
		number          INTEGER NOT NULL,
		is_pr           INTEGER NOT NULL,
		title           TEXT    NOT NULL,
		state           TEXT    NOT NULL,
		state_reason    TEXT    NOT NULL DEFAULT '',
		author          TEXT    NOT NULL DEFAULT '',
		assignees       TEXT    NOT NULL DEFAULT '[]',
		labels          TEXT    NOT NULL DEFAULT '[]',
		milestone       INTEGER,            -- number, if it is one of the project's milestones
		milestone_title TEXT    NOT NULL DEFAULT '',
		comments        INTEGER NOT NULL DEFAULT 0,
		html_url        TEXT    NOT NULL,
		created_at      INTEGER NOT NULL,
		updated_at      INTEGER NOT NULL,
		closed_at       INTEGER,
		merged_at       INTEGER,
		closed_by       TEXT    NOT NULL DEFAULT '',
		bot             INTEGER NOT NULL DEFAULT 0,
		base_ref        TEXT    NOT NULL DEFAULT '',
		seen_at         INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (project_id, is_pr, number)
	);
	INSERT INTO issues_new (project_id, number, is_pr, title, state, state_reason, author, assignees, labels, milestone,
		milestone_title, comments, html_url, created_at, updated_at, closed_at, merged_at, closed_by, bot, base_ref, seen_at)
		SELECT i.project_id, i.number, i.is_pr, i.title, i.state, i.state_reason, i.author, i.assignees, i.labels, i.milestone,
			COALESCE((SELECT m.title FROM milestones m WHERE m.project_id = i.project_id AND m.number = i.milestone), ''),
			i.comments, i.html_url, i.created_at, i.updated_at, i.closed_at, i.merged_at, i.closed_by, i.bot, i.base_ref, i.seen_at
		FROM issues i;
	DROP TABLE issues;
	ALTER TABLE issues_new RENAME TO issues;
	CREATE INDEX issues_state ON issues (project_id, is_pr, state);
	CREATE INDEX issues_milestone ON issues (project_id, milestone);
	CREATE INDEX issues_number ON issues (project_id, number);
	ALTER TABLE projects ADD COLUMN issue_repo TEXT NOT NULL DEFAULT '';     -- owner/name; '' for the project's own
	ALTER TABLE projects ADD COLUMN issue_labels TEXT NOT NULL DEFAULT '[]'; -- issues need one of these; [] for all`,
}

// Open opens (or creates) the database at path and applies migrations.
// Use ":memory:" for tests.
func Open(ctx context.Context, path string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// SQLite allows one writer at a time; a single connection avoids
	// SQLITE_BUSY and is plenty for this workload.
	db.SetMaxOpenConns(1)

	s := &Store{db: db}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate(ctx context.Context) error {
	var v int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	for i := v; i < len(migrations); i++ {
		err := s.tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, i+1))
			return err
		})
		if err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ---- time helpers -------------------------------------------------------------

func ms(t time.Time) int64 { return t.UTC().UnixMilli() }

func msPtr(t *time.Time) any {
	if t == nil || t.IsZero() {
		return nil
	}
	return ms(*t)
}

func fromMS(v int64) time.Time { return time.UnixMilli(v).UTC() }

func fromNullMS(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := fromMS(v.Int64)
	return &t
}

func now() int64 { return ms(time.Now()) }

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
