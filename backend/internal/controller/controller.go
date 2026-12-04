// Package controller keeps the SQLite cache in line with the SoftwareProject resources:
// caches new projects, drops deleted ones, and reports sync results in their status.
package controller

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	gosync "sync"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
	"workbench/backend/internal/sync"
)

type Catalog interface {
	Ready() error
	Projects() []kube.SoftwareProject
	Plans() []kube.ReleasePlan
	UpdateStatus(ctx context.Context, p kube.SoftwareProject, st kube.ProjectStatus) error
}

type Syncer interface {
	Start(projectID int64, full bool) bool
	Running(projectID int64) bool
}

type Controller struct {
	Catalog Catalog
	Store   *store.Store
	Sync    Syncer
	Log     *slog.Logger
	// RetryAfter is how long to wait before repeating a sync that did not complete.
	RetryAfter time.Duration
	// RefreshAfter is how often complete projects are brought up to date; 0 for never.
	RefreshAfter time.Duration
	kick         chan struct{}
	// pictured: projects synced once since start because they had no avatar
	pictured   map[int64]bool
	picturedMu gosync.Mutex
}

func New(c Catalog, st *store.Store, sy Syncer, log *slog.Logger) *Controller {
	return &Controller{Catalog: c, Store: st, Sync: sy, Log: log, RetryAfter: 15 * time.Minute, RefreshAfter: 15 * time.Minute, kick: make(chan struct{}, 1), pictured: map[int64]bool{}}
}

// Kick asks for a reconcile soon. Never blocks.
func (c *Controller) Kick() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// Run reconciles on every kick, and periodically so that a failed step is retried.
func (c *Controller) Run(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
		case <-tick.C:
		}
		c.Reconcile(ctx)
	}
}

// Reconcile compares everything. It does nothing until the resources have been read
// completely: an incomplete list must not look like deleted projects.
func (c *Controller) Reconcile(ctx context.Context) {
	if c.Catalog.Ready() != nil {
		return
	}
	var uids []string
	for _, p := range c.Catalog.Projects() {
		uids = append(uids, string(p.UID))
		if err := c.project(ctx, p); err != nil {
			c.Log.Warn("reconcile", "project", p.Name, "err", err)
		}
	}
	if err := c.Store.PurgeExcept(ctx, uids); err != nil {
		c.Log.Error("purge cache", "err", err)
	}
	var plans []string
	for _, p := range c.Catalog.Plans() {
		plans = append(plans, p.Name)
	}
	if err := c.Store.ForgetImportedPlans(ctx, plans); err != nil {
		c.Log.Error("forget imported plans", "err", err)
	}
}

func (c *Controller) project(ctx context.Context, p kube.SoftwareProject) error {
	owner, repo := p.OwnerRepo()
	row, err := c.Store.EnsureProject(ctx, string(p.UID), p.Name, owner, repo, p.Annotations[kube.LegacyIDAnnotation])
	if err != nil {
		return err
	}
	if c.Sync.Running(row.ID) {
		return nil // reconciled again when it finishes
	}
	rev, err := c.Store.TokenRevision(ctx, p.Spec.GitHubToken)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err != nil { // none chosen, or it does not exist: keep what is cached, but say so
		if msg := sync.TokenProblem(p.Spec.GitHubToken, err); row.Token != "" || row.Sync.Status != "error" || row.Sync.Message != msg {
			if err := c.Store.SetProjectToken(ctx, row.ID, "", 0); err != nil {
				return err
			}
			var finished time.Time
			if f := row.Sync.FinishedAt; f != nil {
				finished = *f
			}
			if err := c.Store.SetSyncStatus(ctx, row.ID, "error", msg, time.Time{}, finished); err != nil {
				return err
			}
			if row, err = c.Store.GetProject(ctx, row.ID); err != nil {
				return err
			}
		}
		return c.writeStatus(ctx, p, row)
	}
	if row.BoardURL != p.Spec.BoardURL {
		if err := c.Store.SetBoardURL(ctx, row.ID, p.Spec.BoardURL); err != nil {
			return err
		}
		row.TokenRev = -1 // sync below
	}
	if repo, labels := p.IssueRepo(), p.IssueLabels(); !strings.EqualFold(row.IssueRepo, repo) || !slices.Equal(row.IssueLabels, labels) {
		if err := c.Store.SetIssueSource(ctx, row.ID, repo, labels); err != nil {
			return err
		}
		row.TokenRev = -1 // sync below
	}
	if row.Token != p.Spec.GitHubToken || row.TokenRev != rev {
		if err := c.Store.SetProjectToken(ctx, row.ID, p.Spec.GitHubToken, rev); err != nil {
			return err
		}
		c.Sync.Start(row.ID, false)
		return nil
	}
	if row.Sync.Status == "never" || c.needsAvatar(row) {
		c.Sync.Start(row.ID, false)
		return nil
	}
	// Incomplete syncs (rate limit, network, restart) carry on by themselves after a while.
	if f := row.Sync.FinishedAt; row.Sync.Status != "ok" && (f == nil || time.Since(*f) > c.RetryAfter) {
		c.Sync.Start(row.ID, false)
		return nil
	}
	if f := row.Sync.FinishedAt; f != nil && row.Sync.Status == "ok" && c.RefreshAfter > 0 && time.Since(*f) > c.RefreshAfter {
		c.Sync.Start(row.ID, false)
		return nil
	}
	return c.writeStatus(ctx, p, row)
}

// needsAvatar: projects cached before avatars were get theirs now, not at their next sync.
// Once per project, so that one without an avatar on GitHub is not synced again and again.
func (c *Controller) needsAvatar(row store.Project) bool {
	if row.GitHub == nil || row.GitHub.AvatarURL != "" || row.Sync.Status != "ok" {
		return false
	}
	c.picturedMu.Lock()
	defer c.picturedMu.Unlock()
	if c.pictured[row.ID] {
		return false
	}
	c.pictured[row.ID] = true
	return true
}

func (c *Controller) writeStatus(ctx context.Context, p kube.SoftwareProject, row store.Project) error {
	st := status(p, row)
	if same(st, p.Status) {
		return nil
	}
	return c.Catalog.UpdateStatus(ctx, p, st)
}

func status(p kube.SoftwareProject, row store.Project) kube.ProjectStatus {
	st := kube.ProjectStatus{
		ObservedGeneration: p.Generation,
		OpenIssues:         int64(row.Summary.OpenIssues),
		OpenPullRequests:   int64(row.Summary.OpenPRs),
		Conditions:         append([]metav1.Condition(nil), p.Status.Conditions...),
	}
	if t := row.Sync.FinishedAt; t != nil {
		m := metav1.NewTime(t.Truncate(time.Second))
		st.LastSyncTime = &m
	}
	cond := metav1.Condition{Type: kube.ConditionSynced, ObservedGeneration: p.Generation, Message: row.Sync.Message}
	switch row.Sync.Status {
	case "ok":
		cond.Status, cond.Reason = metav1.ConditionTrue, "Synced"
	case "partial":
		cond.Status, cond.Reason = metav1.ConditionFalse, "Incomplete"
	default:
		cond.Status, cond.Reason = metav1.ConditionFalse, "Failed"
	}
	meta.SetStatusCondition(&st.Conditions, cond)
	return st
}

func same(a, b kube.ProjectStatus) bool {
	if a.ObservedGeneration != b.ObservedGeneration || a.OpenIssues != b.OpenIssues || a.OpenPullRequests != b.OpenPullRequests ||
		(a.LastSyncTime == nil) != (b.LastSyncTime == nil) || a.LastSyncTime != nil && !a.LastSyncTime.Equal(b.LastSyncTime) {
		return false
	}
	x, y := meta.FindStatusCondition(a.Conditions, kube.ConditionSynced), meta.FindStatusCondition(b.Conditions, kube.ConditionSynced)
	return y != nil && x.Status == y.Status && x.Reason == y.Reason && strings.TrimSpace(x.Message) == strings.TrimSpace(y.Message) &&
		x.ObservedGeneration == y.ObservedGeneration
}
