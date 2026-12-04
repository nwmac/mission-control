package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"workbench/backend/internal/github"
)

// Project is the cached GitHub data of one SoftwareProject resource.
type Project struct {
	ID       int64
	UID      string // of the resource
	Name     string // of the resource
	Owner    string
	Repo     string
	BoardURL string // the board the cache was built from
	Token    string // name and revision of the GitHub token last synced with
	TokenRev int64
	// IssueRepo (owner/name) has the issues if they are not in the project's own repository;
	// they need one of IssueLabels, if there are any
	IssueRepo   string
	IssueLabels []string
	GitHub      *github.Repo
	Sync        SyncStatus
	Summary     Summary
	Board       *BoardSummary
}

// SyncStatus: never | running | ok | partial | error
type SyncStatus struct {
	Status     string     `json:"status"`
	Message    string     `json:"message,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
}

// Summary is computed from the caches. NextMilestone is filled in by the API, which knows
// the release dates.
type Summary struct {
	OpenIssues     int               `json:"openIssues"`
	OpenPRs        int               `json:"openPrs"`
	Labels         int               `json:"labels"`
	OpenMilestones int               `json:"openMilestones"`
	NextMilestone  *github.Milestone `json:"nextMilestone"`
}

type BoardSummary struct {
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Closed    bool      `json:"closed"`
	ItemCount int       `json:"itemCount"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const projectCols = `id, uid, name, owner, repo, board_url, github,
	sync_status, sync_message, sync_started_at, sync_finished_at, token_name, token_rev, issue_repo, issue_labels`

func (s *Store) GetProject(ctx context.Context, id int64) (Project, error) {
	return s.one(ctx, `id = ?`, id)
}

func (s *Store) GetByUID(ctx context.Context, uid string) (Project, error) {
	return s.one(ctx, `uid = ? AND uid <> ''`, uid)
}

func (s *Store) one(ctx context.Context, where string, arg any) (Project, error) {
	p, err := scanProject(s.db.QueryRowContext(ctx, `SELECT `+projectCols+` FROM projects WHERE `+where, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, err
	}
	return p, s.fillSummary(ctx, &p)
}

// EnsureProject returns the cache row of a SoftwareProject, creating it if needed. A
// project imported from the old database takes over its old row, so nothing is refetched.
func (s *Store) EnsureProject(ctx context.Context, uid, name, owner, repo, legacyID string) (Project, error) {
	p, err := s.GetByUID(ctx, uid)
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}
	if legacyID != "" {
		res, err := s.db.ExecContext(ctx, `UPDATE projects SET uid = ?, name = ?, release_plan_id = NULL
			WHERE id = ? AND uid = '' AND lower(owner) = lower(?) AND lower(repo) = lower(?)`, uid, name, legacyID, owner, repo)
		if err != nil {
			return Project{}, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return s.GetByUID(ctx, uid)
		}
	}
	gh := github.Repo{FullName: owner + "/" + repo, Name: repo, HTMLURL: "https://github.com/" + owner + "/" + repo, Topics: []string{}}
	n := now()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO projects (uid, name, owner, repo, github, synced_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, uid, name, owner, repo, mustJSON(gh), n, n, n); err != nil {
		return Project{}, err
	}
	return s.GetByUID(ctx, uid)
}

// SetIssueSource records where a project's issues come from. What was cached of them before
// is dropped, and read again.
func (s *Store) SetIssueSource(ctx context.Context, id int64, repo string, labels []string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		resources := []string{IssuePrefix + "history", IssuePrefix + "issues", IssuePrefix + "highest", "labels", "milestones"}
		if repo == "" { // they come with the pull requests again
			resources = append(resources, "history", "issues", "highest")
		}
		for _, r := range resources {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sync_state WHERE project_id = ? AND resource = ?`, id, r); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM issues WHERE project_id = ? AND is_pr = 0`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE projects SET issue_repo = ?, issue_labels = ? WHERE id = ?`, repo, mustJSON(append([]string{}, labels...)), id)
		return err
	})
}

// SetBoardURL records the board to cache and drops the previous board's cache.
func (s *Store) SetBoardURL(ctx context.Context, id int64, boardURL string) error {
	if err := s.ClearBoard(ctx, id); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET board_url = ? WHERE id = ?`, boardURL, id)
	return err
}

// PurgeExcept drops the cache of every resource that no longer exists. Rows waiting to be
// imported have no uid and are never touched.
func (s *Store) PurgeExcept(ctx context.Context, uids []string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM projects WHERE uid <> '' AND uid NOT IN (SELECT value FROM json_each(?))`, mustJSON(append([]string{}, uids...)))
	return err
}

func (s *Store) fillSummary(ctx context.Context, p *Project) error {
	q := s.db.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM issues WHERE project_id = ?1 AND is_pr = 0 AND state = 'open'),
		(SELECT count(*) FROM issues WHERE project_id = ?1 AND is_pr = 1 AND state = 'open'),
		(SELECT count(*) FROM labels WHERE project_id = ?1),
		(SELECT count(*) FROM milestones WHERE project_id = ?1 AND state = 'open')`, p.ID)
	if err := q.Scan(&p.Summary.OpenIssues, &p.Summary.OpenPRs, &p.Summary.Labels, &p.Summary.OpenMilestones); err != nil {
		return err
	}

	var b BoardSummary
	var closed int
	var updated int64
	err := s.db.QueryRowContext(ctx, `SELECT title, url, closed, gh_updated_at,
		(SELECT count(*) FROM board_items WHERE project_id = ?1 AND archived = 0)
		FROM boards WHERE project_id = ?1`, p.ID).Scan(&b.Title, &b.URL, &closed, &updated, &b.ItemCount)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	default:
		b.Closed, b.UpdatedAt = closed == 1, fromMS(updated)
		p.Board = &b
	}
	return nil
}

func (s *Store) SetGitHub(ctx context.Context, id int64, repo *github.Repo) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET github = ?, synced_at = ? WHERE id = ?`, mustJSON(repo), now(), id)
	return err
}

// SetSyncStatus records the outcome of a sync. started/finished may be zero.
func (s *Store) SetSyncStatus(ctx context.Context, id int64, status, message string, started, finished time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET sync_status = ?, sync_message = ?,
		sync_started_at = COALESCE(?, sync_started_at), sync_finished_at = ? WHERE id = ?`,
		status, message, msPtr(&started), msPtr(&finished), id)
	return err
}

// ResetRunningSyncs marks syncs interrupted by a restart as errors.
func (s *Store) ResetRunningSyncs(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE projects SET sync_status = 'error',
		sync_message = 'interrupted by a backend restart' WHERE sync_status = 'running'`)
	return err
}

type scanner interface{ Scan(dest ...any) error }

func scanProject(r scanner) (Project, error) {
	var p Project
	var gh string
	var started, finished sql.NullInt64
	var labels string
	if err := r.Scan(&p.ID, &p.UID, &p.Name, &p.Owner, &p.Repo, &p.BoardURL, &gh,
		&p.Sync.Status, &p.Sync.Message, &started, &finished, &p.Token, &p.TokenRev, &p.IssueRepo, &labels); err != nil {
		return Project{}, err
	}
	if err := jsonUnmarshal(labels, &p.IssueLabels); err != nil {
		return Project{}, err
	}
	p.GitHub = &github.Repo{}
	if err := jsonUnmarshal(gh, p.GitHub); err != nil {
		return Project{}, fmt.Errorf("decode github snapshot for project %d: %w", p.ID, err)
	}
	p.Sync.StartedAt, p.Sync.FinishedAt = fromNullMS(started), fromNullMS(finished)
	return p, nil
}
