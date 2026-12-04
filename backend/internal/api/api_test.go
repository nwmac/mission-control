package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	gosync "sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"workbench/backend/internal/controller"
	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
	"workbench/backend/internal/sync"
)

// ---- fake GitHub --------------------------------------------------------------

type fakeIssue struct {
	Number    int
	PR        bool
	State     string
	UpdatedAt time.Time
}

type fakeGH struct {
	mu          gosync.Mutex
	issues      []fakeIssue
	labelsV     int // bump to change the labels ETag
	requests    []string
	notMod      int
	auth        []string // Authorization of every request
	bad         string   // a token that is not accepted
	down        bool
	board       []map[string]any
	boardFields []any
	boardReads  []string // board item IDs that were read
	pullPages   []string // "ASC" or "DESC" and the cursor
	failPulls   string   // cursor that answers "rate limited"
	onIssues    func()
	fail        string         // path that answers "rate limited"
	tracker     []fakeIssue    // issues of acme/tracker
	labels      map[int]string // label of an issue, instead of bug
	listings    []string       // queries of issue lists
}

func (f *fakeGH) handler(t *testing.T) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests = append(f.requests, r.URL.RequestURI())
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		if f.down {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		if f.bad != "" && r.Header.Get("Authorization") == "Bearer "+f.bad {
			http.Error(w, "{}", http.StatusUnauthorized)
			return
		}
		if f.fail != "" && strings.Contains(r.URL.RequestURI(), f.fail) {
			w.Header().Set("X-RateLimit-Remaining", "0")
			http.Error(w, "{}", http.StatusForbidden)
			return
		}

		etagged := func(etag string, body any) {
			if r.Header.Get("If-None-Match") == etag {
				f.notMod++
				w.Header().Set("ETag", etag)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			json.NewEncoder(w).Encode(body)
		}

		switch r.URL.Path {
		case "/user":
			w.Header().Set("X-OAuth-Scopes", "repo, read:project")
			json.NewEncoder(w).Encode(map[string]string{"login": "octo"})
		case "/graphql":
			f.serveBoard(w, r)
		case "/repos/acme/app":
			etagged(`"repo1"`, map[string]any{"full_name": "acme/app", "name": "app", "description": "An app",
				"html_url": "https://github.com/acme/app", "pushed_at": time.Now(), "default_branch": "main",
				"owner": map[string]string{"avatar_url": "https://avatars.example/acme"}})
		case "/repos/acme/app/releases/latest":
			http.NotFound(w, r)
		case "/repos/acme/app/labels":
			etagged(fmt.Sprintf(`"labels%d"`, f.labelsV), []map[string]string{
				{"name": "bug", "color": "d73a4a"}, {"name": "kind/feature", "color": "0e8a16"},
			})
		case "/repos/acme/app/milestones":
			etagged(`"ms1"`, []map[string]any{
				{"number": 1, "title": "v1.0", "state": "open", "due_on": time.Now().Add(30 * 24 * time.Hour),
					"open_issues": 2, "closed_issues": 1, "html_url": "x", "updated_at": time.Now()},
				{"number": 2, "title": "v0.9", "state": "closed", "open_issues": 0, "closed_issues": 5,
					"html_url": "y", "updated_at": time.Now()},
			})
		case "/repos/acme/app/releases":
			etagged(`"rel1"`, []map[string]any{{"tag_name": "v1.0.0", "published_at": "2026-01-02T03:04:05Z"}, {"tag_name": "pkg-v3.0.0", "published_at": "2026-01-03T00:00:00Z"},
				{"tag_name": "v1.1.0", "published_at": "2026-02-02T03:04:05Z", "draft": true}})
		case "/repos/acme/app/issues":
			f.serveIssues(w, r, f.issues)
		case "/repos/acme/tracker/issues":
			f.serveIssues(w, r, f.tracker)
		case "/repos/acme/tracker/labels":
			etagged(`"tl"`, []map[string]string{{"name": "area/ui", "color": "000000"}})
		case "/repos/acme/tracker/milestones":
			etagged(`"tm"`, []map[string]any{{"number": 7, "title": "v1.0", "state": "open", "due_on": time.Now().Add(30 * 24 * time.Hour),
				"open_issues": 99, "closed_issues": 99, "html_url": "t", "updated_at": time.Now()}})
		default:
			http.NotFound(w, r)
		}
	})
}

// serveIssues supports state, since, sort=updated asc and pages of 2.
func (f *fakeGH) serveIssues(w http.ResponseWriter, r *http.Request, issues []fakeIssue) {
	label := func(n int) string {
		if l, ok := f.labels[n]; ok {
			return l
		}
		return "bug"
	}
	f.listings = append(f.listings, r.URL.RawQuery)
	q := r.URL.Query()
	if q.Get("per_page") == "1" { // the newest
		hi := issues[0]
		for _, is := range issues {
			if is.Number > hi.Number {
				hi = is
			}
		}
		json.NewEncoder(w).Encode([]map[string]any{{"number": hi.Number}})
		return
	}
	var since time.Time
	if s := q.Get("since"); s != "" {
		since, _ = time.Parse(time.RFC3339, s)
	}
	var match []fakeIssue
	for _, is := range issues {
		if (q.Get("state") == "all" || q.Get("state") == is.State) && !is.UpdatedAt.Before(since) && (q.Get("labels") == "" || q.Get("labels") == label(is.Number)) {
			match = append(match, is)
		}
	}
	if q.Get("sort") == "created" && q.Get("state") == "all" {
		sort.Slice(match, func(i, j int) bool { return match[i].Number < match[j].Number })
	} else {
		sort.Slice(match, func(i, j int) bool { return match[i].UpdatedAt.Before(match[j].UpdatedAt) })
	}

	page, _ := strconv.Atoi(q.Get("page"))
	if page < 1 {
		page = 1
	}
	start, end := (page-1)*2, page*2
	if start > len(match) {
		start = len(match)
	}
	if end > len(match) {
		end = len(match)
	}
	if end < len(match) {
		q.Set("page", strconv.Itoa(page+1))
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?%s>; rel="next"`, r.Host, r.URL.Path, q.Encode()))
	}
	if f.onIssues != nil {
		f.onIssues()
	}
	out := []map[string]any{}
	for _, is := range match[start:end] {
		m := map[string]any{"number": is.Number, "title": fmt.Sprint("issue ", is.Number), "state": is.State,
			"html_url": "u", "created_at": is.UpdatedAt, "updated_at": is.UpdatedAt,
			"user": map[string]string{"login": "dev", "type": "User"}, "labels": []map[string]string{{"name": label(is.Number)}},
			"milestone": map[string]any{"number": 1, "title": "v1.0"}}
		if is.State == "closed" {
			m["closed_at"], m["closed_by"], m["state_reason"] = is.UpdatedAt, map[string]string{"login": "closer"}, "completed"
		}
		if is.PR {
			m["pull_request"] = map[string]any{"merged_at": nil}
			if is.State == "closed" {
				m["pull_request"] = map[string]any{"merged_at": is.UpdatedAt}
			}
		}
		out = append(out, m)
	}
	json.NewEncoder(w).Encode(out)
}

// servePulls answers the GraphQL query, two at a time.
func (f *fakeGH) servePulls(w http.ResponseWriter, order github.PullOrder, cursor string) {
	f.pullPages = append(f.pullPages, order.Direction+cursor)
	if f.failPulls != "" && f.failPulls == cursor {
		json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"type": "RATE_LIMITED", "message": "x"}}})
		return
	}
	var prs []fakeIssue
	for _, is := range f.issues {
		if is.PR {
			prs = append(prs, is)
		}
	}
	sort.Slice(prs, func(i, j int) bool {
		if order == github.RecentlyUpdatedFirst {
			return prs[i].UpdatedAt.After(prs[j].UpdatedAt)
		}
		return prs[i].Number < prs[j].Number
	})
	start, _ := strconv.Atoi(strings.TrimPrefix(cursor, "c"))
	end := min(start+2, len(prs))
	nodes := []any{}
	for _, is := range prs[min(start, end):end] {
		base := "main"
		if is.Number%2 == 0 {
			base = "release-1.0"
		}
		nodes = append(nodes, map[string]any{"number": is.Number, "baseRefName": base, "updatedAt": is.UpdatedAt})
	}
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequests": map[string]any{
		"pageInfo": map[string]any{"hasNextPage": end < len(prs), "endCursor": fmt.Sprint("c", end)}, "nodes": nodes}}}})
}

func (f *fakeGH) serveBoard(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Query     string
		Variables struct {
			IDs    []string
			Order  github.PullOrder
			Cursor string
		}
	}
	json.NewDecoder(r.Body).Decode(&q)
	if strings.Contains(q.Query, "pullRequests(") {
		f.servePulls(w, q.Variables.Order, q.Variables.Cursor)
		return
	}
	if strings.Contains(q.Query, "nodes(ids") {
		nodes := []any{}
		for _, id := range q.Variables.IDs {
			f.boardReads = append(f.boardReads, id)
			for _, it := range f.board {
				if it["id"] == id {
					nodes = append(nodes, it)
				}
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"nodes": nodes}})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"owner": map[string]any{"projectV2": map[string]any{
		"id": "B", "title": "Board", "url": "u", "updatedAt": "2026-01-01T00:00:00Z", "fields": map[string]any{"nodes": f.boardFields},
		"items": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": f.board}}}}})
}

func (f *fakeGH) reset() ([]string, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, n := f.requests, f.notMod
	f.requests, f.notMod, f.auth, f.boardReads, f.pullPages = nil, 0, nil, nil, nil
	return r, n
}

// ---- harness --------------------------------------------------------------------

// fakeCatalog stands in for the watched custom resources.
type fakeCatalog struct {
	mu       gosync.Mutex
	err      error
	projects map[string]kube.SoftwareProject
	plans    []kube.ReleasePlan
	workflow []kube.WorkflowStatus
	writes   int
	uids     int
}

func (f *fakeCatalog) Ready() error { return f.err }
func (f *fakeCatalog) Plans() []kube.ReleasePlan {
	return f.plans
}
func (f *fakeCatalog) Workflow() (kube.DevelopmentWorkflow, bool) {
	w := kube.DevelopmentWorkflow{Spec: kube.WorkflowSpec{Statuses: f.workflow}}
	w.Generation = 1
	return w, f.workflow != nil
}
func (f *fakeCatalog) Projects() []kube.SoftwareProject {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []kube.SoftwareProject{}
	for _, p := range f.projects {
		out = append(out, p)
	}
	return out
}
func (f *fakeCatalog) Project(name string) (kube.SoftwareProject, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.projects[name]
	return p, ok
}
func (f *fakeCatalog) UpdateStatus(_ context.Context, p kube.SoftwareProject, st kube.ProjectStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes++
	p.Status = st
	f.projects[p.Name] = p
	return nil
}

type harness struct {
	t      *testing.T
	url    string
	gh     *fakeGH
	cat    *fakeCatalog
	st     *store.Store
	syncer *sync.Syncer
	ctl    *controller.Controller
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	return harnessWith(t, st)
}

func harnessWith(t *testing.T, st *store.Store) *harness {
	t.Helper()
	t.Cleanup(func() { st.Close() })
	now := time.Now().UTC().Truncate(time.Second)
	fake := &fakeGH{issues: []fakeIssue{
		{1, false, "open", now.Add(-400 * 24 * time.Hour)}, // old but open: must be cached
		{2, false, "open", now.Add(-2 * time.Hour)},
		{3, true, "open", now.Add(-1 * time.Hour)},
		{4, false, "closed", now.Add(-10 * 24 * time.Hour)},  // recently closed: cached
		{5, false, "closed", now.Add(-200 * 24 * time.Hour)}, // closed long ago: cached, too
	}}
	ghSrv := httptest.NewServer(fake.handler(t))
	t.Cleanup(ghSrv.Close)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := st.SetTokenKey([]byte("test key")); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateToken(context.Background(), "main", "ghp_mainmainmain", "", ""); err != nil {
		t.Fatal(err)
	}
	syncer := sync.New(st, func(token string) sync.GitHub { return github.New(ghSrv.URL, token) }, log)
	cat := &fakeCatalog{projects: map[string]kube.SoftwareProject{}}
	s := &Server{Store: st, Catalog: cat, Sync: syncer, CheckToken: func(ctx context.Context, token string) (github.Account, error) {
		return github.New(ghSrv.URL, token).Account(ctx)
	}, Changed: func() {}, Version: "test", Build: "20261120.120000", Log: log}
	ts := httptest.NewServer(s.Routes())
	t.Cleanup(ts.Close)
	t.Cleanup(syncer.Wait)
	return &harness{t, ts.URL + "/api", fake, cat, st, syncer, controller.New(cat, st, syncer, log)}
}

// noToken: apply gives every project the token "main" unless it has this one.
const noToken = "-"

// apply creates or changes a resource, as kubectl would, and lets everything settle.
func (h *harness) apply(name string, spec kube.ProjectSpec, annotations ...string) {
	p, ok := h.cat.Project(name)
	if !ok {
		h.cat.uids++
		p.Name, p.UID = name, types.UID(fmt.Sprint("uid-", h.cat.uids))
		p.CreationTimestamp = metav1.Now()
		if len(annotations) == 1 {
			p.Annotations = map[string]string{kube.LegacyIDAnnotation: annotations[0]}
		}
	}
	if spec.GitHubToken == "" {
		spec.GitHubToken = "main"
	} else if spec.GitHubToken == noToken {
		spec.GitHubToken = ""
	}
	p.Generation++
	p.Spec = spec
	h.cat.mu.Lock()
	h.cat.projects[name] = p
	h.cat.mu.Unlock()
	h.settle()
}

func (h *harness) settle() {
	for range 3 {
		h.ctl.Reconcile(context.Background())
		h.syncer.Wait()
	}
}

func (h *harness) send(method, path, body string) (int, string) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.url+path, strings.NewReader(body))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (h *harness) do(method, path string, out any) int {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.url+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func (h *harness) project(name string) (v projectView) {
	h.do("GET", "/projects/"+name, &v)
	return v
}

// ---- tests ------------------------------------------------------------------------

func TestResourceLifecycle(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", DisplayName: "My App"})

	v := h.project("app")
	if v.Name != "My App" || v.Sync.Status != "ok" || v.Summary.OpenIssues != 2 || v.Summary.OpenPRs != 1 || v.Summary.NextMilestone == nil {
		t.Fatalf("view: %+v", v)
	}
	cr, _ := h.cat.Project("app")
	if c := cr.Status.Conditions; cr.Status.OpenIssues != 2 || cr.Status.OpenPullRequests != 1 || len(c) != 1 || c[0].Status != "True" {
		t.Fatalf("status: %+v", cr.Status)
	}
	// Writing status must not cause another write, or the controller would loop.
	before := h.cat.writes
	h.settle()
	if h.cat.writes != before {
		t.Fatalf("status written again without a change")
	}

	// Deleting the resource drops its cache; recreating it under the same name starts afresh.
	uid := string(cr.UID)
	delete(h.cat.projects, "app")
	h.settle()
	if _, err := h.st.GetByUID(context.Background(), uid); err != store.ErrNotFound {
		t.Fatalf("cache kept after delete: %v", err)
	}
	if h.do("GET", "/projects/app", nil) != http.StatusNotFound {
		t.Fatal("deleted project still served")
	}
	h.apply("app", kube.ProjectSpec{Repository: "acme/missing"})
	cr, _ = h.cat.Project("app")
	if v = h.project("app"); v.Sync.Status != "error" || v.Summary.OpenIssues != 0 || cr.Status.Conditions[0].Reason != "Failed" {
		t.Fatalf("missing repository: %+v %+v", v, cr.Status)
	}
}

func TestIncompleteSyncIsRetried(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/missing"})
	h.gh.reset()
	h.settle()
	if reqs, _ := h.gh.reset(); len(reqs) != 0 {
		t.Fatalf("retried immediately: %v", reqs)
	}
	h.ctl.RetryAfter = 0
	h.settle()
	if reqs, _ := h.gh.reset(); len(reqs) == 0 {
		t.Fatal("never retried")
	}
}

func TestIncompleteListNeverPurges(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	cr, _ := h.cat.Project("app")
	h.cat.err = kube.ErrNotReady
	saved := h.cat.projects
	h.cat.projects = map[string]kube.SoftwareProject{}
	h.settle()
	if _, err := h.st.GetByUID(context.Background(), string(cr.UID)); err != nil {
		t.Fatalf("cache purged while not ready: %v", err)
	}
	if code := h.do("GET", "/projects", nil); code != http.StatusServiceUnavailable {
		t.Fatalf("not ready: %d", code)
	}
	if code := h.do("GET", "/version", nil); code != http.StatusOK {
		t.Fatalf("version while not ready: %d", code)
	}
	h.cat.err, h.cat.projects = nil, saved
}

func TestSyncIsIncremental(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	h.gh.reset()
	h.gh.mu.Lock()
	h.gh.issues[1].State, h.gh.issues[1].UpdatedAt = "closed", time.Now().UTC().Truncate(time.Second)
	h.gh.mu.Unlock()
	if code := h.do("POST", "/projects/app/sync", nil); code != http.StatusAccepted {
		t.Fatalf("sync: %d", code)
	}
	h.settle()
	reqs, notMod := h.gh.reset()
	if notMod != 4 { // repo, labels, milestones, releases
		t.Errorf("expected 4 not-modified responses, got %d (%v)", notMod, reqs)
	}
	for _, r := range reqs {
		if strings.Contains(r, "/issues") && (!strings.Contains(r, "since=") || strings.Contains(r, "state=open")) {
			t.Errorf("second sync should only ask for changed issues, got %s", r)
		}
	}
	cr, _ := h.cat.Project("app")
	if h.project("app").Summary.OpenIssues != 1 || cr.Status.OpenIssues != 1 {
		t.Fatal("change not picked up")
	}
}

func TestReleaseDatesAndPlans(t *testing.T) {
	h := newHarness(t)
	day := time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly)
	n := int64(10)
	h.cat.plans = []kube.ReleasePlan{{ObjectMeta: metav1.ObjectMeta{Name: "patch"}, Spec: kube.PlanSpec{PlanSchedule: kube.PlanSchedule{Mode: "combined", CodeCompleteDays: &n, CodeFreezeDays: 3}, Overrides: map[string]kube.PlanSchedule{"patch": {Mode: "combined", CodeCompleteDays: &n, CodeFreezeDays: 1}}}}}
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", ReleasePlan: "patch", ReleaseDates: []kube.ReleaseDate{{Milestone: "v1.0", Date: day}}})
	v := h.project("app")
	if m := v.Summary.NextMilestone; m == nil || m.DueSource != "workbench" || m.DueOn.Format(time.DateOnly) != day || *v.ReleasePlanID != "patch" {
		t.Fatalf("date set: %+v", v)
	}
	var sched struct{ Milestones map[string][]github.Milestone }
	h.do("GET", "/schedule", &sched)
	if ms := sched.Milestones["app"]; len(ms) != 1 || ms[0].DueSource != "workbench" || ms[0].DueOn.Format(time.DateOnly) != day {
		t.Fatalf("schedule: %+v", sched)
	}
	var plans struct{ ReleasePlans []planView }
	h.do("GET", "/release-plans", &plans)
	if p := plans.ReleasePlans[0]; p.CodeCompleteDays != 10 || p.Name != "patch" || p.Overrides["patch"].CodeFreezeDays != 1 || p.CodeFreezeDays != 3 {
		t.Fatalf("plans: %+v", p)
	}
	// Key dates: with the release date, or with GitHub's
	freeze := time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", ReleaseDates: []kube.ReleaseDate{{Milestone: "v1.0", Date: day, CodeFreeze: freeze, CodeComplete: "nonsense"}}})
	if m := h.project("app").Summary.NextMilestone; len(m.Steps) != 1 || m.Steps["codeFreeze"].Format(time.DateOnly) != freeze || m.DueSource != "workbench" {
		t.Fatalf("key dates: %+v", m)
	}
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", ReleaseDates: []kube.ReleaseDate{{Milestone: "v1.0", BugComplete: freeze}}})
	if m := h.project("app").Summary.NextMilestone; len(m.Steps) != 1 || m.DueSource != "github" {
		t.Fatalf("key dates without a release date: %+v", m)
	}
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	if v = h.project("app"); v.Summary.NextMilestone.DueSource != "github" || v.ReleasePlanID != nil || v.Summary.NextMilestone.Steps != nil {
		t.Fatalf("date cleared: %+v", v)
	}
}

func TestBoardURLChange(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", BoardURL: "https://jira.example.com/board/1"})
	if v := h.project("app"); v.BoardURL == "" || v.Board != nil || v.Sync.Message != "" {
		t.Fatalf("jira board: %+v", v)
	}
	h.gh.board = []map[string]any{item("I1", "2026-01-01T00:00:00Z", false), item("I2", "2026-01-01T00:00:00Z", true), item("I3", "2026-01-01T00:00:00Z", false)}
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", BoardURL: "https://github.com/orgs/acme/projects/7"})
	if v := h.project("app"); v.Sync.Status != "ok" || v.Board == nil || v.Board.ItemCount != 2 { // I2 is archived
		t.Fatalf("github board: %+v %+v", v.Sync, v.Board)
	}
	var b struct{ Items []github.BoardItem }
	if h.do("GET", "/projects/app/board", &b); len(b.Items) != 3 {
		t.Fatalf("items: %+v", b)
	}
	// Only what changed is read again; what is gone is dropped.
	h.gh.reset()
	h.gh.board = []map[string]any{item("I1", "2026-01-01T00:00:00Z", false), item("I3", "2026-02-02T00:00:00Z", false), item("I4", "2026-01-01T00:00:00Z", false)}
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	sort.Strings(h.gh.boardReads)
	if got := strings.Join(h.gh.boardReads, " "); got != "I3 I4" {
		t.Fatalf("read: %s", got)
	}
	if h.do("GET", "/projects/app/board", &b); len(b.Items) != 3 || b.Items[0].ID == "I2" || b.Items[1].ID == "I2" || b.Items[2].ID == "I2" {
		t.Fatalf("items: %+v", b)
	}
}

func item(id, updated string, archived bool) map[string]any {
	return map[string]any{"id": id, "type": "ISSUE", "updatedAt": updated, "isArchived": archived, "content": map[string]any{"title": id, "updatedAt": updated}}
}

func TestHistory(t *testing.T) {
	h := newHarness(t)
	n := time.Now().UTC().Truncate(time.Second)
	h.gh.issues = append(h.gh.issues, fakeIssue{6, true, "closed", n.Add(-300 * 24 * time.Hour)}, fakeIssue{7, true, "closed", n.Add(-3 * time.Hour)})
	h.gh.fail = "page=3" // of 4
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", Reports: &kube.Reports{BugLabels: []string{"bug"}}})

	get := func() (v struct {
		DefaultBranch   string
		Releases, Items [][]any
		Labels, People  []string
	}) {
		if code := h.do("GET", "/projects/app/history", &v); code != http.StatusOK {
			t.Fatalf("history: %d", code)
		}
		return v
	}
	if p := h.project("app"); p.Cache.Complete || p.Cache.Progress < 30 || p.Cache.Progress > 60 || p.Sync.Status != "partial" {
		t.Fatalf("interrupted: %+v %+v", p.Cache, p.Sync)
	}
	h.gh.reset()
	h.gh.fail = ""
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	reqs, _ := h.gh.reset()
	for _, r := range reqs {
		if strings.Contains(r, "/issues") && strings.Contains(r, "sort=created&direction=asc") && !strings.Contains(r, "page=3") && !strings.Contains(r, "page=4") {
			t.Errorf("did not resume: %s", r)
		}
	}
	v := get()
	if p := h.project("app"); !p.Cache.Complete || p.Cache.Progress != 100 || len(v.Items) != 7 || p.Sync.Status != "ok" {
		t.Fatalf("complete: %+v %+v", p.Cache, p.Sync)
	}
	if len(v.Releases) != 1 || v.Releases[0][0] != "v1.0.0" || v.DefaultBranch != "main" || h.project("app").Reports.BugLabels[0] != "bug" {
		t.Fatalf("releases: %+v", v.Releases)
	}
	// 5: closed long ago, only known from the history. 6: merged into a release branch. 7: into main.
	if it := v.Items[4]; it[4] != "c" || v.People[int(it[11].(float64))] != "closer" || it[3] == nil || v.People[int(it[7].(float64))] != "dev" {
		t.Errorf("issue 5: %v", it)
	}
	if it := v.Items[5]; it[4] != "m" || it[9] != 0.0 || it[10] != 0.0 {
		t.Errorf("pr 6: %v", it)
	}
	if it := v.Items[6]; it[4] != "m" || it[9] != 1.0 {
		t.Errorf("pr 7: %v", it)
	}

	// From now on only changes are read, and a known base is kept when an item changes.
	h.gh.mu.Lock()
	h.gh.issues[5].UpdatedAt = n
	h.gh.mu.Unlock()
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	reqs, _ = h.gh.reset()
	for _, r := range reqs {
		if strings.Contains(r, "sort=created") {
			t.Errorf("history read again: %s", r)
		}
	}
	if it := get().Items[5]; it[9] != 0.0 {
		t.Errorf("base lost: %v", it)
	}
}

// An item updated while the pages are read moves the others: none may be missed.
func TestUpdatesWhilePaging(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	n := time.Now().UTC().Truncate(time.Second)
	h.gh.mu.Lock()
	for i := range h.gh.issues {
		h.gh.issues[i].State, h.gh.issues[i].UpdatedAt = "closed", n.Add(time.Duration(i-60)*time.Second)
	}
	first := true
	h.gh.onIssues = func() { // after the first page was put together, its first item changes
		if first {
			first = false
			h.gh.issues[0].UpdatedAt = n
		}
	}
	h.gh.mu.Unlock()
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	if s := h.project("app").Summary; s.OpenIssues+s.OpenPRs != 0 {
		t.Fatalf("missed an update: %+v", s)
	}
}

func TestFullSyncDropsWhatIsGone(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	h.gh.mu.Lock()
	h.gh.issues = h.gh.issues[1:]
	h.gh.mu.Unlock()
	time.Sleep(2 * time.Millisecond)
	h.do("POST", "/projects/app/sync?full=true", nil)
	h.settle()
	if v := h.project("app"); v.Summary.OpenIssues != 1 || !v.Cache.Complete {
		t.Fatalf("deleted issue kept: %+v", v)
	}
}

// A pull request opened between two steps must not stay without a branch.
func TestPullRequestOpenedDuringSync(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	n := time.Now().UTC().Truncate(time.Second)
	h.gh.mu.Lock()
	first := true
	h.gh.onIssues = func() {
		if first {
			first = false
			h.gh.issues = append(h.gh.issues, fakeIssue{9, true, "open", n})
		}
	}
	h.gh.mu.Unlock()
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	var v struct{ Items [][]any }
	h.do("GET", "/projects/app/history", &v)
	if it := v.Items[len(v.Items)-1]; it[1] != 9.0 || it[9] != 1.0 {
		t.Fatalf("no branch: %v", it)
	}
}

func TestRefreshesByItself(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	h.gh.reset()
	h.settle()
	if reqs, _ := h.gh.reset(); len(reqs) != 0 {
		t.Fatalf("too early: %v", reqs)
	}
	h.ctl.RefreshAfter = time.Nanosecond
	h.ctl.Reconcile(context.Background())
	h.syncer.Wait()
	if reqs, _ := h.gh.reset(); len(reqs) == 0 {
		t.Fatal("never refreshed")
	}
}

func TestTokens(t *testing.T) {
	const secret, second = "ghp_verysecretvalue111", "ghp_anothersecret22222"
	h := newHarness(t)
	everything := ""
	send := func(method, path, body string, want int) {
		t.Helper()
		code, out := h.send(method, path, body)
		everything += out
		if code != want {
			t.Fatalf("%s %s: %d %s", method, path, code, out)
		}
	}

	// Without a token nothing is asked of GitHub, and the project says what is missing.
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", GitHubToken: noToken})
	v := h.project("app")
	cr, _ := h.cat.Project("app")
	if reqs, _ := h.gh.reset(); len(reqs) != 0 || v.Token != "" || v.TokenOK || v.Sync.Status != "error" || !strings.Contains(cr.Status.Conditions[0].Message, "no GitHub token") {
		t.Fatalf("without token: %v %+v", reqs, v.Sync)
	}
	writes := h.cat.writes
	h.settle()
	if h.cat.writes != writes {
		t.Fatal("status written again without a change")
	}
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", GitHubToken: "team"})
	if v = h.project("app"); v.TokenOK || !strings.Contains(v.Sync.Message, `"team" does not exist`) {
		t.Fatalf("unknown token: %+v", v)
	}

	// Not stored: rejected by GitHub, GitHub unreachable, or nonsense.
	h.gh.bad = "ghp_revokedrevoked"
	send("POST", "/tokens", `{"name":"team","token":"ghp_revokedrevoked"}`, 400)
	h.gh.down = true
	send("POST", "/tokens", `{"name":"team","token":"`+secret+`"}`, 502)
	h.gh.down = false
	send("POST", "/tokens", `{"name":"team","token":"has a space in it"}`, 400)
	send("POST", "/tokens", `{"name":"a/b","token":"`+secret+`"}`, 400)
	send("POST", "/tokens", `{"token":"`+secret+`"}`, 400)
	send("POST", "/tokens", `"`+secret+`"`, 400)
	if l, _ := h.st.ListTokens(context.Background()); len(l) != 1 {
		t.Fatalf("stored: %+v", l)
	}

	// Creating it makes the waiting project sync, with that token.
	h.gh.reset()
	send("POST", "/tokens", `{"name":" team ","token":"`+secret+`\n"}`, 204)
	send("POST", "/tokens", `{"name":"TEAM","token":"`+secret+`"}`, 409)
	h.gh.reset()
	h.settle()
	if v = h.project("app"); v.Sync.Status != "ok" || !v.TokenOK || !v.Cache.Complete {
		t.Fatalf("with token: %+v", v)
	}
	for _, a := range h.gh.auth {
		if a != "Bearer "+secret {
			t.Fatalf("wrong token used: %s", a)
		}
	}

	// Replacing it syncs again with the new one.
	h.gh.reset()
	send("PUT", "/tokens/team", `{"token":"`+second+`"}`, 204)
	send("PUT", "/tokens/nope", `{"token":"`+second+`"}`, 404)
	h.gh.reset()
	h.settle()
	if len(h.gh.auth) == 0 || h.gh.auth[0] != "Bearer "+second {
		t.Fatalf("replaced token not used: %v", h.gh.auth)
	}
	// A revoked token is reported, and the cache is kept.
	h.gh.bad = second
	h.do("POST", "/projects/app/sync", nil)
	h.settle()
	if v = h.project("app"); v.Sync.Status != "error" || !strings.Contains(v.Sync.Message, "does not accept") || v.Summary.OpenIssues != 2 {
		t.Fatalf("revoked: %+v", v)
	}

	// It cannot be read back, by any route or method, nor found in the database.
	for _, p := range []string{"/tokens", "/tokens/team", "/projects", "/projects/app", "/projects/app/sync", "/legacy", "/version", "/projects/app/history"} {
		for _, m := range []string{"GET", "HEAD", "OPTIONS", "PATCH"} {
			_, out := h.send(m, p, "")
			everything += out
		}
	}
	if strings.Contains(everything, secret) || strings.Contains(everything, second) || !strings.Contains(everything, `"login":"octo"`) {
		t.Fatal("secret leaked (or the list is missing): " + everything)
	}

	send("DELETE", "/tokens/Team", "", 409)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	send("DELETE", "/tokens/team", "", 204)
	send("DELETE", "/tokens/team", "", 404)
}

func TestTokensAreEncrypted(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateToken(ctx, "a", "ghp_plaintextsecret", "", ""); err != store.ErrNoKey {
		t.Fatalf("stored without a key: %v", err)
	}
	st.SetTokenKey([]byte("k1"))
	for _, n := range []string{"a", "b"} {
		if err := st.CreateToken(ctx, n, "ghp_plaintextsecret-"+n, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if s, err := st.TokenSecret(ctx, "A"); err != nil || s != "ghp_plaintextsecret-a" {
		t.Fatal(s, err)
	}
	st.SetTokenKey([]byte("k2"))
	if _, err := st.TokenSecret(ctx, "a"); err != store.ErrUnreadable {
		t.Fatalf("read with another key: %v", err)
	}
	if l, _ := st.ListTokens(ctx); len(l) != 2 || l[0].Readable {
		t.Fatalf("list: %+v", l)
	}
	st.Close()
	files, _ := filepath.Glob(path + "*")
	for _, f := range files {
		if b, _ := os.ReadFile(f); strings.Contains(string(b), "plaintextsecret") {
			t.Fatalf("plain text in %s", f)
		}
	}
	// A secret copied to another token's row does not decrypt.
	db, _ := sql.Open("sqlite", path)
	db.Exec(`UPDATE tokens SET secret = (SELECT secret FROM tokens WHERE name = 'a') WHERE name = 'b'`)
	db.Close()
	st, _ = store.Open(ctx, path)
	defer st.Close()
	st.SetTokenKey([]byte("k1"))
	if _, err := st.TokenSecret(ctx, "b"); err != store.ErrUnreadable {
		t.Fatalf("moved secret: %v", err)
	}
}

// The token only ever goes to the configured API.
func TestTokenStaysWithGitHub(t *testing.T) {
	c := github.New("https://api.github.com", "ghp_x")
	for _, u := range []string{"https://evil.example/x", "https://api.github.com.evil.example/x", "http://api.github.com/x"} {
		if _, err := c.GetPage(context.Background(), u, ""); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s: %v", u, err)
		}
	}
}

func TestPullRequestBranches(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	n := time.Now().UTC().Truncate(time.Second)
	for i := 10; i < 15; i++ { // with #3 that is 6: three pages
		h.gh.issues = append(h.gh.issues, fakeIssue{i, true, "closed", n.Add(time.Duration(i-100) * 24 * time.Hour)})
	}
	pages := func() string { return strings.Join(h.gh.pullPages, " ") }
	sync := func() {
		h.gh.reset()
		h.do("POST", "/projects/app/sync", nil)
		h.settle()
	}

	h.gh.failPulls = "c2"
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	if v := h.project("app"); v.Cache.Complete || v.Sync.Status != "partial" || !strings.Contains(v.Sync.Message, "rate limit") {
		t.Fatalf("interrupted: %+v %+v", v.Cache, v.Sync)
	}
	h.gh.failPulls = ""
	if sync(); pages() != "ASCc2 ASCc4" || !h.project("app").Cache.Complete {
		t.Fatalf("did not resume: %s", pages())
	}
	sync() // the first incremental one looks back to when reading began
	if sync(); pages() != "DESC" {
		t.Fatalf("more than changes read: %s", pages())
	}
	for _, r := range h.gh.requests {
		if strings.Contains(r, "/pulls") {
			t.Errorf("REST list still used: %s", r)
		}
	}
	var v struct{ Items [][]any }
	h.do("GET", "/projects/app/history", &v)
	for _, it := range v.Items {
		if want := 1 - int(it[1].(float64))%2; it[0] == 1.0 && int(it[9].(float64)) == want {
			t.Errorf("branch of %v: %v", it[1], it[9])
		}
	}

	// Begun by the version that used the REST list: start over with cursors.
	cr, _ := h.cat.Project("app")
	row, _ := h.st.GetByUID(ctx, string(cr.UID))
	h.st.PutSyncState(ctx, row.ID, "bases", store.SyncState{Watermark: "https://api.github.com/repositories/1/pulls?page=2", Pages: 3, ETag: n.Format(time.RFC3339Nano)})
	if sync(); pages() != "ASC ASCc2 ASCc4" || h.project("app").Sync.Status != "ok" {
		t.Fatalf("after an upgrade: %s %+v", pages(), h.project("app").Sync)
	}
}
