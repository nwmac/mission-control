package store

import (
	"context"
	"database/sql"
	"time"

	"workbench/backend/internal/github"
)

// SetBases records the branch each pull request targets. missing counts those that are not
// cached yet.
func (s *Store) SetBases(ctx context.Context, projectID int64, pulls []github.Pull) (missing int, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		for _, p := range pulls {
			res, err := tx.ExecContext(ctx, `UPDATE issues SET base_ref = ? WHERE project_id = ? AND is_pr = 1 AND number = ?`, p.Base, projectID, p.Number)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				missing++
			}
		}
		return nil
	})
	return missing, err
}

func (s *Store) ReplaceReleases(ctx context.Context, projectID int64, releases []github.Release) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM releases WHERE project_id = ?`, projectID); err != nil {
			return err
		}
		for _, r := range releases {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO releases (project_id, tag, published_at) VALUES (?, ?, ?)`,
				projectID, r.Tag, ms(r.PublishedAt)); err != nil {
				return err
			}
		}
		return nil
	})
}

type ReleaseTag struct {
	Tag         string
	PublishedAt time.Time
}

func (s *Store) ListReleases(ctx context.Context, projectID int64) ([]ReleaseTag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT tag, published_at FROM releases WHERE project_id = ? ORDER BY published_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReleaseTag{}
	for rows.Next() {
		var r ReleaseTag
		var at int64
		if err := rows.Scan(&r.Tag, &at); err != nil {
			return nil, err
		}
		r.PublishedAt = fromMS(at)
		out = append(out, r)
	}
	return out, rows.Err()
}

// HistoryItem is an issue or pull request, reduced to what the reports use.
type HistoryItem struct {
	Number      int
	IsPR        bool
	Title       string
	State       string
	StateReason string
	Author      string
	ClosedBy    string
	Bot         bool
	Base        string
	Labels      []string
	Milestone   string
	CreatedAt   time.Time
	ClosedAt    *time.Time
	MergedAt    *time.Time
}

// EachHistoryItem calls fn for every cached issue and pull request, oldest first.
func (s *Store) EachHistoryItem(ctx context.Context, projectID int64, fn func(HistoryItem)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT i.number, i.is_pr, i.title, i.state, i.state_reason, i.author, i.closed_by, i.bot,
		i.base_ref, i.labels, COALESCE(m.title, i.milestone_title), i.created_at, i.closed_at, i.merged_at
		FROM issues i LEFT JOIN milestones m ON m.project_id = i.project_id AND m.number = i.milestone
		WHERE i.project_id = ? ORDER BY i.number`, projectID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var it HistoryItem
		var labels string
		var created int64
		var closed, merged sql.NullInt64
		if err := rows.Scan(&it.Number, &it.IsPR, &it.Title, &it.State, &it.StateReason, &it.Author, &it.ClosedBy, &it.Bot,
			&it.Base, &labels, &it.Milestone, &created, &closed, &merged); err != nil {
			return err
		}
		if err := jsonUnmarshal(labels, &it.Labels); err != nil {
			return err
		}
		it.CreatedAt, it.ClosedAt, it.MergedAt = fromMS(created), fromNullMS(closed), fromNullMS(merged)
		fn(it)
	}
	return rows.Err()
}

// HistoryState says whether a project is cached completely.
type HistoryState struct {
	Complete bool `json:"complete"`
	Progress int  `json:"progress"` // percent
}

// IssuePrefix names the sync state of issues that come from another repository.
const IssuePrefix = "issue-"

// GetHistoryState: sync_state of "history" and "bases" holds the last number read, and that
// of "highest" the highest number the repository had when reading began. The same with
// IssuePrefix for issues of another repository, if the project has one.
func (s *Store) GetHistoryState(ctx context.Context, p Project) (HistoryState, error) {
	st, err := s.ListSyncState(ctx, p.ID)
	if err != nil {
		return HistoryState{}, err
	}
	share := func(read, highest string) int {
		if x := st[read]; x.SyncedAt != nil {
			return 100
		} else {
			return min(99, x.Pages*100/max(1, st[highest].Pages))
		}
	}
	parts := []int{share("history", "highest"), share("history", "highest"), share("bases", "highest")}
	if p.IssueRepo != "" {
		parts = append(parts, share(IssuePrefix+"history", IssuePrefix+"highest"), share(IssuePrefix+"history", IssuePrefix+"highest"))
	}
	total := 0
	for _, n := range parts {
		total += n
	}
	if total == 100*len(parts) {
		return HistoryState{Complete: true, Progress: 100}, nil
	}
	return HistoryState{Progress: min(99, total/len(parts))}, nil
}
