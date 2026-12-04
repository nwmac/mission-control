package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"workbench/backend/internal/github"
)

// WorkItem is an issue with its status on the project's board.
type WorkItem struct {
	github.Issue
	OnBoard  bool // and not archived there
	Value    string
	OptionID string
	ValueAt  *time.Time // when it got that status
}

// BoardFields returns the fields of the cached board, or ErrNotFound.
func (s *Store) BoardFields(ctx context.Context, projectID int64) ([]github.BoardField, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT fields FROM boards WHERE project_id = ?`, projectID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	fields := []github.BoardField{}
	return fields, jsonUnmarshal(raw, &fields)
}

// WorkItems returns the issues that are open, were completed since then, or were completed in
// one of the milestones at any time, with the value of a field of the board. A board can have items of many repositories: those of others, and
// pull requests, are left out.
func (s *Store) WorkItems(ctx context.Context, projectID int64, repos []string, field string, completedSince time.Time, milestones ...int) ([]WorkItem, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.number, i.title, i.state, i.author, i.assignees, i.labels, i.milestone, i.milestone_title,
			i.html_url, i.created_at, i.updated_at, i.closed_at,
			b.item_id IS NOT NULL, COALESCE((SELECT f.value FROM json_each(b.fields) f WHERE f.key = ?2), '{}')
		FROM issues i LEFT JOIN board_items b ON b.project_id = i.project_id AND b.number = i.number AND b.archived = 0
			AND b.content_type = 'Issue' AND lower(b.repo) IN (SELECT lower(value) FROM json_each(?3))
		WHERE i.project_id = ?1 AND i.is_pr = 0
			AND (i.state = 'open' OR (i.closed_at >= ?4 OR i.milestone IN (SELECT value FROM json_each(?5))) AND i.state_reason NOT IN ('not_planned', 'duplicate'))
		ORDER BY i.number`, projectID, field, mustJSON(repos), ms(completedSince), mustJSON(append([]int{}, milestones...)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkItem{}
	for rows.Next() {
		var it WorkItem
		var assignees, labels, value string
		var milestone, closed sql.NullInt64
		var created, updated int64
		if err := rows.Scan(&it.Number, &it.Title, &it.State, &it.Author, &assignees, &labels, &milestone, &it.MilestoneTitle,
			&it.HTMLURL, &created, &updated, &closed, &it.OnBoard, &value); err != nil {
			return nil, err
		}
		jsonUnmarshal(assignees, &it.Assignees)
		jsonUnmarshal(labels, &it.Labels)
		it.MilestoneNumber = int(milestone.Int64)
		it.CreatedAt, it.UpdatedAt, it.ClosedAt = fromMS(created), fromMS(updated), fromNullMS(closed)
		var v github.FieldValue
		if err := jsonUnmarshal(value, &v); err != nil {
			return nil, err
		}
		it.Value, it.OptionID, it.ValueAt = v.Value, v.Option, v.UpdatedAt
		out = append(out, it)
	}
	return out, rows.Err()
}

// recordChanges keeps which single-select values an item has had, and since when: GitHub
// only knows the current ones. The same state is only recorded once, however often it is read.
func recordChanges(ctx context.Context, tx *sql.Tx, projectID int64, it github.BoardItem) error {
	if it.ContentType != "Issue" || it.Number == 0 {
		return nil
	}
	insert := func(field string, v github.FieldValue, at time.Time) error {
		_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO board_changes (project_id, board, item_id, number, repo, field, value, option_id, at, seen_at)
			SELECT ?1, gh_id, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9 FROM boards WHERE project_id = ?1`,
			projectID, it.ID, it.Number, it.Repo, field, v.Value, v.Option, ms(at), now())
		return err
	}
	for name, v := range it.Fields {
		if v.Option != "" && v.UpdatedAt != nil {
			if err := insert(name, v, *v.UpdatedAt); err != nil {
				return err
			}
		}
	}
	// A value that was cleared is just missing now
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT fields FROM board_items WHERE project_id = ? AND item_id = ?`, projectID, it.ID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	before := map[string]github.FieldValue{}
	if err := jsonUnmarshal(raw, &before); err != nil {
		return err
	}
	for name, v := range before {
		if _, still := it.Fields[name]; v.Option != "" && !still {
			if err := insert(name, github.FieldValue{}, it.UpdatedAt); err != nil {
				return err
			}
		}
	}
	return nil
}

// CountBoardChanges returns how many status changes have been recorded for a project.
func (s *Store) CountBoardChanges(ctx context.Context, projectID int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM board_changes WHERE project_id = ?`, projectID).Scan(&n)
	return n, err
}

// BoardChange is a value an issue got on the project's board; "" when it lost its value or
// left the board.
type BoardChange struct {
	Number   int
	Value    string
	OptionID string
	At       time.Time
}

// BoardChanges returns the recorded changes of a field of the cached board, by issue and time,
// and since when they are complete: nil if nothing has been recorded.
func (s *Store) BoardChanges(ctx context.Context, projectID int64, repos []string, field string) (out []BoardChange, since *time.Time, err error) {
	const of = ` FROM board_changes WHERE project_id = ?1 AND board = (SELECT gh_id FROM boards WHERE project_id = ?1)`
	var first sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT min(seen_at)`+of, projectID).Scan(&first); err != nil {
		return nil, nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT number, value, option_id, at`+of+`
		AND field = ?2 AND lower(repo) IN (SELECT lower(value) FROM json_each(?3)) ORDER BY number, at, seen_at`, projectID, field, mustJSON(repos))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out = []BoardChange{}
	for rows.Next() {
		var c BoardChange
		var at int64
		if err := rows.Scan(&c.Number, &c.Value, &c.OptionID, &at); err != nil {
			return nil, nil, err
		}
		c.At = fromMS(at)
		out = append(out, c)
	}
	return out, fromNullMS(first), rows.Err()
}

// OpenPRs returns how many open pull requests each milestone has, by title.
func (s *Store) OpenPRs(ctx context.Context, projectID int64) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(m.title, i.milestone_title) AS t, count(*)
		FROM issues i LEFT JOIN milestones m ON m.project_id = i.project_id AND m.number = i.milestone
		WHERE i.project_id = ? AND i.is_pr = 1 AND i.state = 'open' AND t <> '' GROUP BY t`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var m string
		var n int
		if err := rows.Scan(&m, &n); err != nil {
			return nil, err
		}
		out[m] = n
	}
	return out, rows.Err()
}
