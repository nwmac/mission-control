// Package sync keeps each project's GitHub caches complete and up to date. The first sync
// reads everything; later ones only what changed:
//
//   - repo, latest release, releases, labels, milestones: conditional requests (ETag).
//     A 304 costs nothing against the rate limit and skips the write.
//   - issues + PRs: every one there ever was, oldest first, once. Issues can come from another
//     repository, and only those with certain labels. The next page is saved
//     after each page, so a sync cut short resumes where it stopped. Afterwards only
//     items updated since the stored watermark.
//   - the branch each PR targets (GraphQL): likewise, all of them once, then the recently
//     updated ones.
//   - project board (GraphQL): the versions of all items are listed (100 per request), and
//     only new and changed items are read. Items that are gone are dropped.
//
// GitHub is called with the token chosen for the project; without one nothing is synced.
package sync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	gosync "sync"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/store"
)

// GitHub is the subset of *github.Client the syncer needs (fakeable in tests).
type GitHub interface {
	GetPage(ctx context.Context, pathOrURL, etag string) (*github.Page, error)
	FetchPulls(ctx context.Context, owner, repo string, order github.PullOrder, cursor string) ([]github.Pull, *github.Page, error)
	FetchBoardIndex(ctx context.Context, ref github.BoardRef, onPage func(listed, of int)) (*github.Board, []github.BoardIndexItem, error)
	FetchBoardItems(ctx context.Context, b *github.Board, ids []string) ([]github.BoardItem, error)
}

type Syncer struct {
	Store   *store.Store
	Connect func(token string) GitHub
	Log     *slog.Logger

	OnDone func() // called after every background sync

	mu      gosync.Mutex
	running map[int64]bool
	wg      gosync.WaitGroup
}

func New(st *store.Store, connect func(token string) GitHub, log *slog.Logger) *Syncer {
	return &Syncer{Store: st, Connect: connect, Log: log, running: map[int64]bool{}}
}

// run is one sync of one project.
type run struct {
	*Syncer
	GitHub *meter
}

// Start begins a background sync. It returns false if one is already running
// for the project. full=true forgets ETags and watermarks first.
func (s *Syncer) Start(projectID int64, full bool) bool {
	s.mu.Lock()
	if s.running[projectID] {
		s.mu.Unlock()
		return false
	}
	s.running[projectID] = true
	s.mu.Unlock()

	started := time.Now()
	if err := s.Store.SetSyncStatus(context.Background(), projectID, "running", "", started, time.Time{}); err != nil {
		s.Log.Error("set sync status", "project", projectID, "err", err)
	}

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.running, projectID)
			s.mu.Unlock()
			if s.OnDone != nil {
				s.OnDone()
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		s.Run(ctx, projectID, full, started)
	}()
	return true
}

// Running reports whether a sync of the project is in progress.
func (s *Syncer) Running(projectID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running[projectID]
}

// Wait blocks until all background syncs have finished (tests, shutdown).
func (s *Syncer) Wait() { s.wg.Wait() }

// Run performs a sync synchronously and records the outcome on the project.
func (s *Syncer) Run(ctx context.Context, projectID int64, full bool, started time.Time) {
	log := s.Log.With("projectID", projectID)
	var m *meter
	status, message := "ok", ""

	defer func() {
		if err := s.Store.SetSyncStatus(context.Background(), projectID, status, message, started, time.Now()); err != nil {
			log.Error("set sync status", "err", err)
		}
		a := []any{"status", status, "message", message}
		if m != nil {
			a = append(append(a, m.usage.attrs(time.Since(started))...), "rateLeft", m.remaining)
		}
		log.Info("sync finished", a...)
	}()

	p, err := s.Store.GetProject(ctx, projectID)
	if err != nil {
		status, message = "error", err.Error()
		return
	}
	log = s.Log.With("project", p.Name)
	if full {
		if err := s.Store.ResetSync(ctx, projectID, ""); err != nil {
			status, message = "error", err.Error()
			return
		}
	}

	secret, err := s.Store.TokenSecret(ctx, p.Token)
	if err != nil {
		status, message = "error", TokenProblem(p.Token, err)
		return
	}
	m = &meter{GitHub: s.Connect(secret), log: log}
	r := &run{s, m}
	if h, err := s.Store.GetHistoryState(ctx, p); err == nil {
		log.Info("sync started", "repository", p.Owner+"/"+p.Repo, "everything", !h.Complete, "done", fmt.Sprintf("%d%%", h.Progress))
	}
	steps := []struct {
		name string
		fn   func(context.Context, store.Project) error
	}{
		{"repository", r.syncRepo},
		{"labels", r.syncLabels},
		{"milestones", r.syncMilestones},
		{"releases", r.syncReleases},
		{"all issues", r.syncHistory},
		{"changed issues", r.syncIssues},
		{"pull requests", r.syncBases},
		{"project board", r.syncBoard},
	}
	var problems []string
	for _, step := range steps {
		began, before := time.Now(), m.usage
		log.Info("sync step started", "step", step.name)
		err := step.fn(ctx, p)
		log.Info("sync step", append([]any{"step", step.name, "ok", err == nil}, m.usage.minus(before).attrs(time.Since(began))...)...)
		if errors.Is(err, github.ErrBadToken) || step.name == "repository" && errors.Is(err, github.ErrNotFound) {
			status, message = "error", err.Error()
			return
		}
		switch {
		case err == nil:
		case errors.Is(err, github.ErrTokenRequired):
			problems = append(problems, "board not cached: "+err.Error())
		case errors.Is(err, github.ErrRateLimited):
			status = "partial"
			problems = append(problems, "GitHub rate limit reached during "+step.name+"; this continues by itself")
		default:
			status = "partial"
			problems = append(problems, step.name+": "+err.Error())
			log.Warn("sync step failed", "step", step.name, "err", err)
		}
		if errors.Is(err, github.ErrRateLimited) || ctx.Err() != nil {
			break // everything after this would fail too
		}
	}
	message = strings.Join(problems, "; ")
}

// TokenProblem says, for the user, why a project's token cannot be used.
func TokenProblem(name string, err error) string {
	switch {
	case name == "":
		return "no GitHub token has been chosen for this project"
	case errors.Is(err, store.ErrNotFound):
		return fmt.Sprintf("the GitHub token %q does not exist", name)
	case errors.Is(err, store.ErrUnreadable):
		return fmt.Sprintf("the GitHub token %q cannot be decrypted; enter it again in the settings", name)
	}
	return err.Error()
}

// ---- steps --------------------------------------------------------------------

// issuePath is in the repository the project's issues are in.
func issuePath(p store.Project, suffix string) string {
	if p.IssueRepo != "" {
		return source{repo: p.IssueRepo}.path(suffix)
	}
	return repoPath(p, suffix)
}

func repoPath(p store.Project, suffix string) string {
	return fmt.Sprintf("/repos/%s/%s%s", url.PathEscape(p.Owner), url.PathEscape(p.Repo), suffix)
}

func (s *run) syncRepo(ctx context.Context, p store.Project) error {
	repoState, err := s.Store.GetSyncState(ctx, p.ID, "repo")
	if err != nil {
		return err
	}
	relState, err := s.Store.GetSyncState(ctx, p.ID, "release")
	if err != nil {
		return err
	}

	info, changed := p.GitHub, false
	etag := repoState.ETag
	if info.AvatarURL == "" { // cached before avatars were: "not modified" would not bring it
		etag = ""
	}
	page, err := s.GitHub.GetPage(ctx, repoPath(p, ""), etag)
	if err != nil {
		return err
	}
	if !page.NotModified {
		fresh, err := github.DecodeRepo(page.Body)
		if err != nil {
			return err
		}
		fresh.LatestRelease = info.LatestRelease
		info, changed = fresh, true
	}

	relPage, err := s.GitHub.GetPage(ctx, repoPath(p, "/releases/latest"), relState.ETag)
	switch {
	case errors.Is(err, github.ErrNotFound):
		if info.LatestRelease != nil {
			info.LatestRelease, changed = nil, true
		}
		relPage = &github.Page{}
	case err != nil:
		return err
	case !relPage.NotModified:
		var rel struct {
			TagName     string    `json:"tag_name"`
			Name        string    `json:"name"`
			HTMLURL     string    `json:"html_url"`
			PublishedAt time.Time `json:"published_at"`
		}
		if err := jsonDecode(relPage.Body, &rel); err != nil {
			return err
		}
		info.LatestRelease = &github.Release{Tag: rel.TagName, Name: rel.Name, URL: rel.HTMLURL, PublishedAt: rel.PublishedAt}
		changed = true
	}

	if changed {
		if err := s.Store.SetGitHub(ctx, p.ID, info); err != nil {
			return err
		}
	}
	t := time.Now()
	if err := s.Store.PutSyncState(ctx, p.ID, "repo", store.SyncState{ETag: page.ETag, Pages: 1, SyncedAt: &t}); err != nil {
		return err
	}
	return s.Store.PutSyncState(ctx, p.ID, "release", store.SyncState{ETag: relPage.ETag, Pages: 1, SyncedAt: &t})
}

// fetchAll reads every page of a list endpoint. If the first page is "not
// modified" and the list previously fit on one page, nothing changed.
func (s *run) fetchAll(ctx context.Context, path string, prev store.SyncState) (bodies [][]byte, etag string, unchanged bool, err error) {
	etagIn := ""
	if prev.Pages == 1 {
		etagIn = prev.ETag // only trustworthy when page 1 is the whole list
	}
	next := path
	for next != "" {
		page, err := s.GitHub.GetPage(ctx, next, etagIn)
		if err != nil {
			return nil, "", false, err
		}
		if page.NotModified {
			return nil, prev.ETag, true, nil
		}
		if etag == "" {
			etag = page.ETag
		}
		etagIn = ""
		bodies = append(bodies, page.Body)
		next = page.Next
	}
	return bodies, etag, false, nil
}

func (s *run) syncLabels(ctx context.Context, p store.Project) error {
	prev, err := s.Store.GetSyncState(ctx, p.ID, "labels")
	if err != nil {
		return err
	}
	bodies, etag, unchanged, err := s.fetchAll(ctx, issuePath(p, "/labels?per_page=100"), prev)
	if err != nil {
		return err
	}
	t := time.Now()
	if unchanged {
		prev.SyncedAt = &t
		return s.Store.PutSyncState(ctx, p.ID, "labels", prev)
	}
	var all []github.Label
	for _, b := range bodies {
		ls, err := github.DecodeLabels(b)
		if err != nil {
			return err
		}
		all = append(all, ls...)
	}
	if err := s.Store.ReplaceLabels(ctx, p.ID, all); err != nil {
		return err
	}
	return s.Store.PutSyncState(ctx, p.ID, "labels", store.SyncState{ETag: etag, Pages: len(bodies), SyncedAt: &t})
}

func (s *run) syncMilestones(ctx context.Context, p store.Project) error {
	prev, err := s.Store.GetSyncState(ctx, p.ID, "milestones")
	if err != nil {
		return err
	}
	bodies, etag, unchanged, err := s.fetchAll(ctx, issuePath(p, "/milestones?state=all&per_page=100"), prev)
	if err != nil {
		return err
	}
	t := time.Now()
	if unchanged {
		prev.SyncedAt = &t
		return s.Store.PutSyncState(ctx, p.ID, "milestones", prev)
	}
	var all []github.Milestone
	for _, b := range bodies {
		ms, err := github.DecodeMilestones(b)
		if err != nil {
			return err
		}
		all = append(all, ms...)
	}
	if err := s.Store.ReplaceMilestones(ctx, p.ID, all); err != nil {
		return err
	}
	return s.Store.PutSyncState(ctx, p.ID, "milestones", store.SyncState{ETag: etag, Pages: len(bodies), SyncedAt: &t})
}

// skew allows for GitHub's clock differing from ours.
const skew = 5 * time.Minute

// readChanged reads what was updated since the watermark, oldest update first. Issues that
// lost the label they were kept for are dropped.
func (s *run) readChanged(ctx context.Context, p store.Project, src source) error {
	h, err := s.Store.GetSyncState(ctx, p.ID, src.prefix+"history")
	if err != nil || h.SyncedAt == nil {
		return err // everything is being read anyway
	}
	st, err := s.Store.GetSyncState(ctx, p.ID, src.prefix+"issues")
	if err != nil {
		return err
	}
	if st.Watermark == "" {
		began, err := time.Parse(time.RFC3339Nano, h.ETag)
		if err != nil {
			began = h.SyncedAt.Add(-24 * time.Hour)
		}
		st.Watermark = began.Add(-skew).UTC().Format(time.RFC3339)
	}
	updatedSince := func(w string) string {
		return src.path("/issues?state=all&per_page=100&sort=updated&direction=asc&since=" + url.QueryEscape(w))
	}
	for next := updatedSince(st.Watermark); next != ""; {
		page, err := s.GitHub.GetPage(ctx, next, "")
		if err != nil {
			return err
		}
		issues, err := github.DecodeIssues(page.Body)
		if err != nil {
			return err
		}
		kept, dropped := src.keep(issues)
		if err := s.Store.UpsertIssues(ctx, p.ID, kept); err != nil {
			return err
		}
		if err := s.Store.DeleteIssues(ctx, p.ID, dropped); err != nil {
			return err
		}
		next = page.Next
		if len(issues) > 0 {
			// Not simply the next page: an item that is updated meanwhile moves to the end,
			// the others move up, and one would slip through between two pages.
			if w := issues[len(issues)-1].UpdatedAt.UTC().Format(time.RFC3339); w != st.Watermark {
				st.Watermark = w
				if next != "" {
					next = updatedSince(w)
				}
			}
		}
		if err := s.Store.PutSyncState(ctx, p.ID, src.prefix+"issues", st); err != nil {
			return err
		}
	}
	t := time.Now()
	st.SyncedAt = &t
	return s.Store.PutSyncState(ctx, p.ID, src.prefix+"issues", st)
}

func (s *run) syncBoard(ctx context.Context, p store.Project) error {
	ref, ok := github.ParseBoardURL(p.BoardURL)
	if !ok {
		// No board, or a non-GitHub link (Jira, ...): nothing to cache.
		if p.Board != nil {
			return s.Store.ClearBoard(ctx, p.ID)
		}
		return nil
	}
	listing := &progress{m: s.GitHub, what: "board item list", last: time.Now(), before: s.GitHub.usage}
	board, index, err := s.GitHub.FetchBoardIndex(ctx, ref, func(listed, of int) {
		listing.end = of
		listing.add(listed-listing.pos, listed)
	})
	if err != nil {
		return err
	}
	if err := s.Store.SaveBoard(ctx, p.ID, board); err != nil {
		return err
	}
	cached, err := s.Store.BoardVersions(ctx, p.ID)
	if err != nil {
		return err
	}
	var changed, gone []string
	for _, it := range index {
		if v, ok := cached[it.ID]; !ok || v != it.Version {
			changed = append(changed, it.ID)
		}
		delete(cached, it.ID)
	}
	for id := range cached {
		gone = append(gone, id)
	}
	if err := s.Store.DeleteBoardItems(ctx, p.ID, gone); err != nil {
		return err
	}
	s.GitHub.log.Info("sync board", "items", len(index), "toRead", len(changed), "gone", len(gone))
	reading := &progress{m: s.GitHub, what: "board items", last: time.Now(), before: s.GitHub.usage, end: len(changed)}
	read := 0
	for len(changed) > 0 {
		n := min(len(changed), github.BoardItemsPage)
		items, err := s.GitHub.FetchBoardItems(ctx, board, changed[:n])
		if err != nil {
			return err
		}
		if err := s.Store.UpsertBoardItems(ctx, p.ID, items); err != nil {
			return err
		}
		changed = changed[n:]
		read += n
		reading.add(n, read)
	}
	t := time.Now()
	return s.Store.PutSyncState(ctx, p.ID, "board", store.SyncState{Pages: 1, SyncedAt: &t})
}

func (s *run) syncReleases(ctx context.Context, p store.Project) error {
	prev, err := s.Store.GetSyncState(ctx, p.ID, "releases")
	if err != nil {
		return err
	}
	bodies, etag, unchanged, err := s.fetchAll(ctx, repoPath(p, "/releases?per_page=100"), prev)
	if err != nil {
		return err
	}
	t := time.Now()
	if unchanged {
		prev.SyncedAt = &t
		return s.Store.PutSyncState(ctx, p.ID, "releases", prev)
	}
	var all []github.Release
	for _, b := range bodies {
		rs, err := github.DecodeReleases(b)
		if err != nil {
			return err
		}
		all = append(all, rs...)
	}
	if err := s.Store.ReplaceReleases(ctx, p.ID, all); err != nil {
		return err
	}
	return s.Store.PutSyncState(ctx, p.ID, "releases", store.SyncState{ETag: etag, Pages: len(bodies), SyncedAt: &t})
}

// backfill reads a list once, oldest first, over as many syncs as it takes. Where the next
// page is gets saved after each page. Oldest first means pages don't shift meanwhile. read
// saves the page at `at` ("" for the first) and returns where the next one is.
func (s *run) backfill(ctx context.Context, p store.Project, resource, prefix string, read func(at string) (last, n int, next string, err error)) (done bool, err error) {
	st, err := s.Store.GetSyncState(ctx, p.ID, resource)
	if err != nil || st.SyncedAt != nil {
		return st.SyncedAt != nil, err
	}
	at := st.Watermark
	if at == "" {
		st.ETag = time.Now().UTC().Format(time.RFC3339Nano) // when reading began
	}
	highest, err := s.Store.GetSyncState(ctx, p.ID, prefix+"highest")
	if err != nil {
		return false, err
	}
	pr := &progress{m: s.GitHub, what: "issues", last: time.Now(), before: s.GitHub.usage, at: st.Pages, pos: st.Pages, end: highest.Pages}
	if resource == "bases" {
		pr.what = "pull requests"
	} else if prefix != "" {
		pr.what = "issues of " + p.IssueRepo
	}
	for {
		last, n, next, err := read(at)
		if err != nil {
			return false, err
		}
		pr.add(n, last)
		if next == "" {
			break
		}
		at, st.Watermark, st.Pages = next, next, max(st.Pages, last)
		if err := s.Store.PutSyncState(ctx, p.ID, resource, st); err != nil {
			return false, err
		}
	}
	t := time.Now()
	st.Watermark, st.SyncedAt = "", &t
	return true, s.Store.PutSyncState(ctx, p.ID, resource, st)
}

// source is a repository that issues or pull requests (or both) are read from.
type source struct {
	repo   string // owner/name
	prefix string // of its sync state
	kind   int    // what is kept of it: store.OnlyIssues, OnlyPRs or IssuesAndPRs
	labels []string
	// its pull requests' milestones are not the project's
	foreignMilestones bool
}

// sources: the project's repository, and the one its issues are in if that is another.
func sources(p store.Project) []source {
	own := source{repo: p.Owner + "/" + p.Repo, kind: store.IssuesAndPRs, labels: p.IssueLabels}
	if p.IssueRepo == "" {
		return []source{own}
	}
	own.kind, own.foreignMilestones = store.OnlyPRs, true
	return []source{own, {repo: p.IssueRepo, prefix: store.IssuePrefix, kind: store.OnlyIssues, labels: p.IssueLabels}}
}

func (src source) path(suffix string) string {
	owner, repo, _ := strings.Cut(src.repo, "/")
	return fmt.Sprintf("/repos/%s/%s%s", url.PathEscape(owner), url.PathEscape(repo), suffix)
}

// wanted reports whether an item is kept. Of issues, only those with one of the labels.
func (src source) wanted(is github.Issue) bool {
	if src.kind != store.IssuesAndPRs && is.IsPR != (src.kind == store.OnlyPRs) {
		return false
	}
	if is.IsPR || len(src.labels) == 0 {
		return true
	}
	for _, l := range is.Labels {
		for _, want := range src.labels {
			if strings.EqualFold(l, want) {
				return true
			}
		}
	}
	return false
}

// keep returns what is kept of a page, and the issues that are not (any more).
func (src source) keep(issues []github.Issue) (kept []github.Issue, dropped []int) {
	for _, is := range issues {
		switch {
		case src.wanted(is):
			if src.foreignMilestones {
				is.MilestoneNumber = 0 // the title is kept
			}
			kept = append(kept, is)
		case !is.IsPR && src.kind != store.OnlyPRs:
			dropped = append(dropped, is.Number)
		}
	}
	return kept, dropped
}

// listQuery narrows a full read to the label, if there is only one: much less to read.
func (src source) listQuery() string {
	if src.kind == store.OnlyIssues && len(src.labels) == 1 {
		return "&labels=" + url.QueryEscape(src.labels[0])
	}
	return ""
}

func (s *run) syncHistory(ctx context.Context, p store.Project) error {
	for _, src := range sources(p) {
		if err := s.readAll(ctx, p, src); err != nil {
			return err
		}
	}
	return nil
}

func (s *run) syncIssues(ctx context.Context, p store.Project) error {
	for _, src := range sources(p) {
		if err := s.readChanged(ctx, p, src); err != nil {
			return err
		}
	}
	return nil
}

// readAll loads every issue and pull request there ever was, once. Afterwards readChanged
// keeps them current.
func (s *run) readAll(ctx context.Context, p store.Project, src source) error {
	st, err := s.Store.GetSyncState(ctx, p.ID, src.prefix+"history")
	if err != nil || st.SyncedAt != nil {
		return err
	}
	// Only to show the progress
	if page, err := s.GitHub.GetPage(ctx, src.path("/issues?state=all&per_page=1&sort=created&direction=desc"+src.listQuery()), ""); err != nil {
		return err
	} else if latest, err := github.DecodeIssues(page.Body); err != nil {
		return err
	} else if len(latest) > 0 {
		if err := s.Store.PutSyncState(ctx, p.ID, src.prefix+"highest", store.SyncState{Pages: latest[0].Number}); err != nil {
			return err
		}
	}
	done, err := s.backfill(ctx, p, src.prefix+"history", src.prefix, func(at string) (int, int, string, error) {
		if at == "" {
			at = src.path("/issues?state=all&per_page=100&sort=created&direction=asc" + src.listQuery())
		}
		page, err := s.GitHub.GetPage(ctx, at, "")
		if err != nil {
			return 0, 0, "", err
		}
		issues, err := github.DecodeIssues(page.Body)
		if err != nil || len(issues) == 0 {
			return 0, 0, "", err
		}
		kept, _ := src.keep(issues)
		return issues[len(issues)-1].Number, len(issues), page.Next, s.Store.UpsertIssues(ctx, p.ID, kept)
	})
	if err != nil || !done {
		return err
	}
	st, err = s.Store.GetSyncState(ctx, p.ID, src.prefix+"history")
	if err != nil {
		return err
	}
	if began, e := time.Parse(time.RFC3339Nano, st.ETag); e == nil {
		return s.Store.DeleteUnseen(ctx, p.ID, src.kind, began)
	}
	return nil
}

// syncBases learns which branch each pull request targets: all of them once, then the
// ones that changed.
func (s *run) syncBases(ctx context.Context, p store.Project) error {
	h, err := s.Store.GetSyncState(ctx, p.ID, "history")
	if err != nil || h.SyncedAt == nil {
		return err // the pull requests have to be cached first
	}
	before, err := s.Store.GetSyncState(ctx, p.ID, "bases")
	if err != nil {
		return err
	}
	if before.SyncedAt == nil {
		_, err := s.backfill(ctx, p, "bases", "", func(at string) (int, int, string, error) {
			if strings.HasPrefix(at, "http") { // begun by a version that used the REST list
				at = ""
			}
			pulls, page, err := s.GitHub.FetchPulls(ctx, p.Owner, p.Repo, github.OldestFirst, at)
			if err != nil || len(pulls) == 0 {
				return 0, 0, "", err
			}
			_, err = s.Store.SetBases(ctx, p.ID, pulls)
			return pulls[len(pulls)-1].Number, len(pulls), page.Next, err
		})
		return err
	}

	// Most recently updated first, back to a day before the last time (or before the
	// backfill started). The newest update seen is only saved once everything was read.
	st, err := s.Store.GetSyncState(ctx, p.ID, "pulls")
	if err != nil {
		return err
	}
	cutoff := before.SyncedAt.Add(-24 * time.Hour)
	if began, err := time.Parse(time.RFC3339Nano, before.ETag); err == nil {
		cutoff = began.Add(-skew)
	}
	if st.Watermark != "" {
		if t, err := time.Parse(time.RFC3339, st.Watermark); err == nil {
			cutoff = t
		}
	}
	newest, missing := cutoff, 0
	for cursor := ""; ; {
		pulls, page, err := s.GitHub.FetchPulls(ctx, p.Owner, p.Repo, github.RecentlyUpdatedFirst, cursor)
		if err != nil {
			return err
		}
		n, err := s.Store.SetBases(ctx, p.ID, pulls)
		if err != nil {
			return err
		}
		missing += n
		cursor = page.Next
		for _, pr := range pulls {
			if pr.UpdatedAt.After(newest) {
				newest = pr.UpdatedAt
			}
			if pr.UpdatedAt.Before(cutoff) {
				cursor = ""
			}
		}
		if cursor == "" {
			break
		}
	}
	if missing > 0 {
		return nil // opened since the issues were read: look again next time
	}
	t := time.Now()
	return s.Store.PutSyncState(ctx, p.ID, "pulls", store.SyncState{Watermark: newest.UTC().Format(time.RFC3339), Pages: 1, SyncedAt: &t})
}
