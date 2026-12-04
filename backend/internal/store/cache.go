package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"workbench/backend/internal/github"
)

// ---- Sync bookkeeping --------------------------------------------------------

// SyncState is what we remember per project and resource between syncs.
type SyncState struct {
	ETag      string     `json:"etag,omitempty"`
	Watermark string     `json:"watermark,omitempty"` // resource-specific, e.g. issues "updated since"
	Pages     int        `json:"pages"`
	SyncedAt  *time.Time `json:"syncedAt,omitempty"`
}

func (s *Store) GetSyncState(ctx context.Context, projectID int64, resource string) (SyncState, error) {
	var st SyncState
	var synced sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT etag, watermark, pages, synced_at FROM sync_state
		WHERE project_id = ? AND resource = ?`, projectID, resource).Scan(&st.ETag, &st.Watermark, &st.Pages, &synced)
	if errors.Is(err, sql.ErrNoRows) {
		return SyncState{}, nil
	}
	st.SyncedAt = fromNullMS(synced)
	return st, err
}

func (s *Store) PutSyncState(ctx context.Context, projectID int64, resource string, st SyncState) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sync_state (project_id, resource, etag, watermark, pages, synced_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (project_id, resource) DO UPDATE SET
			etag = excluded.etag, watermark = excluded.watermark, pages = excluded.pages, synced_at = excluded.synced_at`,
		projectID, resource, st.ETag, st.Watermark, st.Pages, msPtr(st.SyncedAt))
	return err
}

func (s *Store) ListSyncState(ctx context.Context, projectID int64) (map[string]SyncState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT resource, etag, watermark, pages, synced_at FROM sync_state WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]SyncState{}
	for rows.Next() {
		var r string
		var st SyncState
		var synced sql.NullInt64
		if err := rows.Scan(&r, &st.ETag, &st.Watermark, &st.Pages, &synced); err != nil {
			return nil, err
		}
		st.SyncedAt = fromNullMS(synced)
		out[r] = st
	}
	return out, rows.Err()
}

// ResetSync forgets sync state (for a full resync), optionally for one resource.
func (s *Store) ResetSync(ctx context.Context, projectID int64, resource string) error {
	q, args := `DELETE FROM sync_state WHERE project_id = ?`, []any{projectID}
	if resource != "" {
		q, args = q+` AND resource = ?`, append(args, resource)
	}
	_, err := s.db.ExecContext(ctx, q, args...)
	return err
}

// ---- Issues --------------------------------------------------------------------

func (s *Store) UpsertIssues(ctx context.Context, projectID int64, issues []github.Issue) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO issues
			(project_id, number, is_pr, title, state, state_reason, author, assignees, labels, milestone, milestone_title,
			 comments, html_url, created_at, updated_at, closed_at, merged_at, closed_by, bot, seen_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (project_id, is_pr, number) DO UPDATE SET
				title = excluded.title, state = excluded.state,
				state_reason = excluded.state_reason, author = excluded.author, assignees = excluded.assignees,
				labels = excluded.labels, milestone = excluded.milestone, milestone_title = excluded.milestone_title, comments = excluded.comments,
				html_url = excluded.html_url, created_at = excluded.created_at,
				updated_at = excluded.updated_at, closed_at = excluded.closed_at, merged_at = excluded.merged_at,
				closed_by = excluded.closed_by, bot = excluded.bot, seen_at = excluded.seen_at`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, is := range issues {
			var milestone any
			if is.MilestoneNumber != 0 {
				milestone = is.MilestoneNumber
			}
			if _, err := stmt.ExecContext(ctx, projectID, is.Number, is.IsPR, is.Title, is.State, is.StateReason,
				is.Author, mustJSON(is.Assignees), mustJSON(is.Labels), milestone, is.MilestoneTitle, is.Comments, is.HTMLURL,
				ms(is.CreatedAt), ms(is.UpdatedAt), msPtr(is.ClosedAt), msPtr(is.MergedAt), is.ClosedBy, is.Bot, now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// Kinds of items.
const (
	IssuesAndPRs = -1
	OnlyIssues   = 0
	OnlyPRs      = 1
)

// DeleteUnseen drops items of a kind that were not read since a full read began: they have
// been deleted, moved to another repository or no longer match the project's filter.
func (s *Store) DeleteUnseen(ctx context.Context, projectID int64, kind int, since time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM issues WHERE project_id = ? AND (? < 0 OR is_pr = ?) AND seen_at < ?`, projectID, kind, kind, ms(since))
	return err
}

// DeleteIssues drops issues (not pull requests), e.g. those that no longer match the filter.
func (s *Store) DeleteIssues(ctx context.Context, projectID int64, numbers []int) error {
	if len(numbers) == 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM issues WHERE project_id = ? AND is_pr = 0 AND number IN (SELECT value FROM json_each(?))`,
		projectID, mustJSON(numbers))
	return err
}

// MilestoneCounts returns how many open and closed issues and pull requests the cache has in
// each milestone, by title.
func (s *Store) MilestoneCounts(ctx context.Context, projectID int64) (map[string][2]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(m.title, i.milestone_title) AS t, sum(i.state = 'open'), sum(i.state <> 'open')
		FROM issues i LEFT JOIN milestones m ON m.project_id = i.project_id AND m.number = i.milestone
		WHERE i.project_id = ? AND t <> '' GROUP BY t`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]int{}
	for rows.Next() {
		var t string
		var c [2]int
		if err := rows.Scan(&t, &c[0], &c[1]); err != nil {
			return nil, err
		}
		out[t] = c
	}
	return out, rows.Err()
}

type IssueFilter struct {
	State     string // open | closed | "" (all)
	Kind      string // issue | pr | "" (both)
	Milestone int    // 0 = any
	Label     string
	Limit     int
}

func (s *Store) ListIssues(ctx context.Context, projectID int64, f IssueFilter) ([]github.Issue, error) {
	where, args := []string{"project_id = ?"}, []any{projectID}
	if f.State != "" {
		where, args = append(where, "state = ?"), append(args, f.State)
	}
	switch f.Kind {
	case "issue":
		where = append(where, "is_pr = 0")
	case "pr":
		where = append(where, "is_pr = 1")
	}
	if f.Milestone != 0 {
		where, args = append(where, "milestone = ?"), append(args, f.Milestone)
	}
	if f.Label != "" {
		where, args = append(where, "EXISTS (SELECT 1 FROM json_each(labels) WHERE value = ?)"), append(args, f.Label)
	}
	if f.Limit <= 0 || f.Limit > 20000 {
		f.Limit = 200
	}
	args = append(args, f.Limit)

	rows, err := s.db.QueryContext(ctx, `SELECT number, is_pr, title, state, state_reason, author, assignees, labels,
		milestone, comments, html_url, created_at, updated_at, closed_at FROM issues
		WHERE `+strings.Join(where, " AND ")+` ORDER BY updated_at DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []github.Issue{}
	for rows.Next() {
		var is github.Issue
		var assignees, labels string
		var milestone, closed sql.NullInt64
		var created, updated int64
		if err := rows.Scan(&is.Number, &is.IsPR, &is.Title, &is.State, &is.StateReason, &is.Author, &assignees,
			&labels, &milestone, &is.Comments, &is.HTMLURL, &created, &updated, &closed); err != nil {
			return nil, err
		}
		jsonUnmarshal(assignees, &is.Assignees)
		jsonUnmarshal(labels, &is.Labels)
		is.MilestoneNumber = int(milestone.Int64)
		is.CreatedAt, is.UpdatedAt, is.ClosedAt = fromMS(created), fromMS(updated), fromNullMS(closed)
		out = append(out, is)
	}
	return out, rows.Err()
}

// ---- Labels & milestones (replaced wholesale when GitHub reports a change) ----

func (s *Store) ReplaceLabels(ctx context.Context, projectID int64, labels []github.Label) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM labels WHERE project_id = ?`, projectID); err != nil {
			return err
		}
		for _, l := range labels {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO labels (project_id, name, color, description) VALUES (?, ?, ?, ?)`,
				projectID, l.Name, l.Color, l.Description); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListLabels(ctx context.Context, projectID int64) ([]github.Label, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, color, description FROM labels WHERE project_id = ? ORDER BY lower(name)`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []github.Label{}
	for rows.Next() {
		var l github.Label
		if err := rows.Scan(&l.Name, &l.Color, &l.Description); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) ReplaceMilestones(ctx context.Context, projectID int64, milestones []github.Milestone) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM milestones WHERE project_id = ?`, projectID); err != nil {
			return err
		}
		for _, m := range milestones {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO milestones
				(project_id, number, title, description, state, due_on, open_issues, closed_issues, html_url, updated_at, closed_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				projectID, m.Number, m.Title, m.Description, m.State, msPtr(m.DueOn), m.OpenIssues, m.ClosedIssues,
				m.HTMLURL, ms(m.UpdatedAt), msPtr(m.ClosedAt)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListMilestones(ctx context.Context, projectID int64) ([]github.Milestone, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT number, title, description, state, due_on, open_issues, closed_issues,
		html_url, updated_at, closed_at FROM milestones WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []github.Milestone{}
	for rows.Next() {
		var m github.Milestone
		var due, closed sql.NullInt64
		var updated int64
		if err := rows.Scan(&m.Number, &m.Title, &m.Description, &m.State, &due, &m.OpenIssues, &m.ClosedIssues,
			&m.HTMLURL, &updated, &closed); err != nil {
			return nil, err
		}
		m.DueOn, m.UpdatedAt, m.ClosedAt = fromNullMS(due), fromMS(updated), fromNullMS(closed)
		out = append(out, m)
	}
	return out, rows.Err()
}

// ---- Project board ---------------------------------------------------------------

// SaveBoard stores board metadata. If the fields changed (e.g. the colour of an option), the
// cached items are out of date, too.
func (s *Store) SaveBoard(ctx context.Context, projectID int64, b *github.Board) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE board_items SET version = '' WHERE project_id = ?1
			AND EXISTS (SELECT 1 FROM boards WHERE project_id = ?1 AND fields <> ?2)`, projectID, mustJSON(b.Fields)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO boards (project_id, gh_id, title, url, closed, gh_updated_at, fields)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (project_id) DO UPDATE SET gh_id = excluded.gh_id, title = excluded.title, url = excluded.url,
				closed = excluded.closed, gh_updated_at = excluded.gh_updated_at, fields = excluded.fields`,
			projectID, b.ID, b.Title, b.URL, b.Closed, ms(b.UpdatedAt), mustJSON(b.Fields))
		return err
	})
}

// BoardVersions returns the version of every cached board item.
func (s *Store) BoardVersions(ctx context.Context, projectID int64) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT item_id, version FROM board_items WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, v string
		if err := rows.Scan(&id, &v); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}

func (s *Store) UpsertBoardItems(ctx context.Context, projectID int64, items []github.BoardItem) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, it := range items {
			if err := recordChanges(ctx, tx, projectID, it); err != nil {
				return err
			}
			var number any
			if it.Number != 0 {
				number = it.Number
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO board_items
				(project_id, item_id, type, content_type, number, repo, title, url, state, archived, updated_at, fields, version)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				projectID, it.ID, it.Type, it.ContentType, number, it.Repo, it.Title, it.URL, it.State, it.Archived,
				ms(it.UpdatedAt), mustJSON(it.Fields), it.Version); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeleteBoardItems(ctx context.Context, projectID int64, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		gone := mustJSON(ids)
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO board_changes (project_id, board, item_id, number, repo, field, value, option_id, at, seen_at)
			SELECT i.project_id, b.gh_id, i.item_id, i.number, i.repo, f.key, '', '', ?3, ?3
			FROM board_items i JOIN boards b ON b.project_id = i.project_id, json_each(i.fields) f
			WHERE i.project_id = ?1 AND i.item_id IN (SELECT value FROM json_each(?2)) AND i.content_type = 'Issue' AND i.number > 0
				AND json_extract(f.value, '$.optionId') <> ''`, projectID, gone, now()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM board_items WHERE project_id = ? AND item_id IN (SELECT value FROM json_each(?))`, projectID, gone)
		return err
	})
}

// ClearBoard removes the cached board (e.g. when the board URL changes).
func (s *Store) ClearBoard(ctx context.Context, projectID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, q := range []string{
			`DELETE FROM board_items WHERE project_id = ?`,
			`DELETE FROM boards WHERE project_id = ?`,
			`DELETE FROM sync_state WHERE project_id = ? AND resource = 'board'`,
		} {
			if _, err := tx.ExecContext(ctx, q, projectID); err != nil {
				return err
			}
		}
		return nil
	})
}

// GetBoard returns the cached board, or ErrNotFound.
func (s *Store) GetBoard(ctx context.Context, projectID int64) (*github.Board, []github.BoardItem, error) {
	var b github.Board
	var closed int
	var updated int64
	var fields string
	err := s.db.QueryRowContext(ctx, `SELECT gh_id, title, url, closed, gh_updated_at, fields FROM boards WHERE project_id = ?`,
		projectID).Scan(&b.ID, &b.Title, &b.URL, &closed, &updated, &fields)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	b.Closed, b.UpdatedAt = closed == 1, fromMS(updated)
	jsonUnmarshal(fields, &b.Fields)

	rows, err := s.db.QueryContext(ctx, `SELECT item_id, type, content_type, number, repo, title, url, state, archived,
		updated_at, fields FROM board_items WHERE project_id = ? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	items := []github.BoardItem{}
	for rows.Next() {
		var it github.BoardItem
		var number sql.NullInt64
		var archived int
		var updated int64
		var f string
		if err := rows.Scan(&it.ID, &it.Type, &it.ContentType, &number, &it.Repo, &it.Title, &it.URL, &it.State,
			&archived, &updated, &f); err != nil {
			return nil, nil, err
		}
		it.Number, it.Archived, it.UpdatedAt = int(number.Int64), archived == 1, fromMS(updated)
		jsonUnmarshal(f, &it.Fields)
		items = append(items, it)
	}
	return &b, items, rows.Err()
}

func jsonUnmarshal(s string, v any) error { return json.Unmarshal([]byte(s), v) }
