package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
)

// projectView is a SoftwareProject together with its cached GitHub data.
type projectView struct {
	ID            string                `json:"id"` // resource name
	Generation    int64                 `json:"generation"`
	Name          string                `json:"name"`
	Owner         string                `json:"owner"`
	Repo          string                `json:"repo"`
	BoardURL      string                `json:"boardUrl"`
	ReleasePlanID *string               `json:"releasePlanId"`
	Token         string                `json:"token"`   // name of the GitHub token, "" if none is chosen
	TokenOK       bool                  `json:"tokenOk"` // it exists
	Cache         store.HistoryState    `json:"cache"`
	GitHub        *github.Repo          `json:"github"`
	Sync          store.SyncStatus      `json:"sync"`
	Summary       store.Summary         `json:"summary"`
	Board         *store.BoardSummary   `json:"board"`
	Reports       *kube.Reports         `json:"reports,omitempty"`
	Workflow      *kube.ProjectWorkflow `json:"workflow,omitempty"`
	Issues        *kube.IssueSource     `json:"issues,omitempty"`
	CreatedAt     time.Time             `json:"createdAt"`
}

func (s *Server) view(ctx context.Context, cr kube.SoftwareProject) (projectView, error) {
	owner, repo := cr.OwnerRepo()
	v := projectView{
		ID: cr.Name, Generation: cr.Generation, Name: cr.Title(), Owner: owner, Repo: repo, BoardURL: cr.Spec.BoardURL,
		GitHub:    &github.Repo{FullName: cr.Spec.Repository, Name: repo, HTMLURL: "https://github.com/" + cr.Spec.Repository, Topics: []string{}},
		Sync:      store.SyncStatus{Status: "never"},
		CreatedAt: cr.CreationTimestamp.UTC(),
		Reports:   cr.Spec.Reports,
		Workflow:  cr.Spec.Workflow,
		Issues:    cr.Spec.Issues,
	}
	if cr.Spec.ReleasePlan != "" {
		v.ReleasePlanID = &cr.Spec.ReleasePlan
	}
	v.Token = cr.Spec.GitHubToken
	_, err := s.Store.TokenRevision(ctx, v.Token)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return v, err
	}
	v.TokenOK = err == nil
	row, err := s.Store.GetByUID(ctx, string(cr.UID))
	if errors.Is(err, store.ErrNotFound) {
		return v, nil // just created: the controller is about to cache it
	}
	if err != nil {
		return v, err
	}
	v.GitHub, v.Sync, v.Summary, v.Board = row.GitHub, row.Sync, row.Summary, row.Board
	if v.Cache, err = s.Store.GetHistoryState(ctx, row); err != nil {
		return v, err
	}
	ms, err := s.milestones(ctx, cr, row.ID)
	if err != nil {
		return v, err
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for i := range ms {
		if ms[i].State == "open" && ms[i].DueOn != nil && !ms[i].DueOn.Before(today) {
			v.Summary.NextMilestone = &ms[i]
			break
		}
	}
	return v, nil
}

// milestones returns the cached milestones with the project's release dates applied:
// open ones first, by date and on the same day the highest version first, undated last.
func (s *Server) milestones(ctx context.Context, cr kube.SoftwareProject, id int64) ([]github.Milestone, error) {
	ms, err := s.Store.ListMilestones(ctx, id)
	if err != nil {
		return nil, err
	}
	dates, steps := cr.Dates(), cr.Steps()
	// GitHub's counts are of all issues and pull requests of the repository with the milestones
	var counts map[string][2]int
	if cr.Spec.Issues != nil {
		if counts, err = s.Store.MilestoneCounts(ctx, id); err != nil {
			return nil, err
		}
	}
	for i := range ms {
		if counts != nil {
			ms[i].OpenIssues, ms[i].ClosedIssues = counts[ms[i].Title][0], counts[ms[i].Title][1]
		}
		ms[i].Steps, ms[i].GitHubDueOn = steps[ms[i].Title], ms[i].DueOn
		if d, ok := dates[ms[i].Title]; ok {
			ms[i].DueOn, ms[i].DueSource = &d, "workbench"
		} else if ms[i].DueOn != nil {
			ms[i].DueSource = "github"
		}
	}
	sort.SliceStable(ms, func(i, j int) bool {
		a, b := ms[i], ms[j]
		switch {
		case a.State != b.State:
			return a.State == "open"
		case (a.DueOn == nil) != (b.DueOn == nil):
			return a.DueOn != nil
		case a.DueOn != nil && !dateOf(*a.DueOn).Equal(dateOf(*b.DueOn)):
			return a.DueOn.Before(*b.DueOn)
		case a.DueOn != nil:
			return higherVersion(a, b)
		}
		return a.Number > b.Number
	})
	return ms, nil
}

// dateOf drops the time: releases have dates only.
func dateOf(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	out := []projectView{}
	for _, cr := range s.Catalog.Projects() {
		v, err := s.view(r.Context(), cr)
		if err != nil {
			s.serverError(w, err)
			return
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

// resource finds the SoftwareProject named in the path.
func (s *Server) resource(w http.ResponseWriter, r *http.Request) (kube.SoftwareProject, bool) {
	cr, ok := s.Catalog.Project(r.PathValue("name"))
	if !ok {
		writeError(w, http.StatusNotFound, "project not found")
	}
	return cr, ok
}

// cached finds the project and its cache row; id is 0 if it is not cached yet.
func (s *Server) cached(w http.ResponseWriter, r *http.Request) (cr kube.SoftwareProject, id int64, ok bool) {
	if cr, ok = s.resource(w, r); !ok {
		return
	}
	row, err := s.Store.GetByUID(r.Context(), string(cr.UID))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, err)
		return cr, 0, false
	}
	return cr, row.ID, true
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	if cr, ok := s.resource(w, r); ok {
		s.writeProject(w, r, http.StatusOK, cr)
	}
}

func (s *Server) writeProject(w http.ResponseWriter, r *http.Request, code int, cr kube.SoftwareProject) {
	v, err := s.view(r.Context(), cr)
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, code, v)
}

// syncProject starts a background sync. ?full=true re-reads everything.
func (s *Server) syncProject(w http.ResponseWriter, r *http.Request) {
	cr, id, ok := s.cached(w, r)
	if !ok {
		return
	}
	if id == 0 || !s.Sync.Start(id, r.URL.Query().Get("full") == "true") {
		writeError(w, http.StatusConflict, "a sync is already running")
		return
	}
	s.writeProject(w, r, http.StatusAccepted, cr)
}

func (s *Server) syncState(w http.ResponseWriter, r *http.Request) {
	if _, id, ok := s.cached(w, r); ok {
		st, err := s.Store.ListSyncState(r.Context(), id)
		s.reply(w, "resources", st, err)
	}
}

func (s *Server) listIssues(w http.ResponseWriter, r *http.Request) {
	if _, id, ok := s.cached(w, r); ok {
		q := r.URL.Query()
		f := store.IssueFilter{State: q.Get("state"), Kind: q.Get("kind"), Label: q.Get("label")}
		f.Milestone, _ = strconv.Atoi(q.Get("milestone"))
		f.Limit, _ = strconv.Atoi(q.Get("limit"))
		issues, err := s.Store.ListIssues(r.Context(), id, f)
		s.reply(w, "issues", issues, err)
	}
}

func (s *Server) listLabels(w http.ResponseWriter, r *http.Request) {
	if _, id, ok := s.cached(w, r); ok {
		labels, err := s.Store.ListLabels(r.Context(), id)
		s.reply(w, "labels", labels, err)
	}
}

func (s *Server) listMilestones(w http.ResponseWriter, r *http.Request) {
	if cr, id, ok := s.cached(w, r); ok {
		ms, err := s.milestones(r.Context(), cr, id)
		s.reply(w, "milestones", ms, err)
	}
}

// schedule returns the open milestones of every project, by project.
func (s *Server) schedule(w http.ResponseWriter, r *http.Request) {
	out := map[string][]github.Milestone{}
	for _, cr := range s.Catalog.Projects() {
		out[cr.Name] = []github.Milestone{}
		row, err := s.Store.GetByUID(r.Context(), string(cr.UID))
		if errors.Is(err, store.ErrNotFound) {
			continue // not cached yet
		}
		if err != nil {
			s.serverError(w, err)
			return
		}
		ms, err := s.milestones(r.Context(), cr, row.ID)
		if err != nil {
			s.serverError(w, err)
			return
		}
		for _, m := range ms {
			if m.State == "open" {
				out[cr.Name] = append(out[cr.Name], m)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"milestones": out})
}

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) {
	if _, id, ok := s.cached(w, r); ok {
		board, items, err := s.Store.GetBoard(r.Context(), id)
		if s.storeError(w, err, "cached board") {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"board": board, "items": items})
	}
}

func (s *Server) reply(w http.ResponseWriter, key string, v any, err error) {
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{key: v})
}

type scheduleView struct {
	Mode                string `json:"mode"`
	FeatureCompleteDays int64  `json:"featureCompleteDays"`
	BugCompleteDays     int64  `json:"bugCompleteDays"`
	CodeCompleteDays    int64  `json:"codeCompleteDays"`
	CodeFreezeDays      int64  `json:"codeFreezeDays"`
}

func viewSchedule(s kube.PlanSchedule) scheduleView {
	val := func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	}
	return scheduleView{s.Mode, val(s.FeatureCompleteDays), val(s.BugCompleteDays), val(s.CodeCompleteDays), s.CodeFreezeDays}
}

type planView struct {
	ID          string `json:"id"` // resource name
	Generation  int64  `json:"generation"`
	Name        string `json:"name"`
	Description string `json:"description"`
	scheduleView
	Overrides map[string]scheduleView `json:"overrides"` // by kind of release
	CreatedAt time.Time               `json:"createdAt"`
}

func (s *Server) listPlans(w http.ResponseWriter, _ *http.Request) {
	out := []planView{}
	for _, p := range s.Catalog.Plans() {
		v := planView{
			ID: p.Name, Generation: p.Generation, Name: p.Title(), Description: p.Spec.Description, scheduleView: viewSchedule(p.Spec.PlanSchedule),
			Overrides: map[string]scheduleView{}, CreatedAt: p.CreationTimestamp.UTC(),
		}
		for kind, o := range p.Spec.Overrides {
			v.Overrides[kind] = viewSchedule(o)
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, map[string]any{"releasePlans": out})
}

// legacy returns a List manifest of everything still waiting for import. Plans come first.
func (s *Server) legacy(w http.ResponseWriter, r *http.Request) {
	projects, plans, err := s.Store.Legacy(r.Context())
	if err != nil {
		s.serverError(w, err)
		return
	}
	type object struct {
		APIVersion string         `json:"apiVersion"`
		Kind       string         `json:"kind"`
		Metadata   map[string]any `json:"metadata"`
		Spec       any            `json:"spec"`
	}
	items := []object{}
	for _, p := range plans {
		spec := kube.PlanSpec{DisplayName: p.Name, Description: p.Description, PlanSchedule: kube.PlanSchedule{Mode: p.Mode, CodeFreezeDays: p.Freeze}}
		if p.Mode == "combined" {
			spec.CodeCompleteDays = &p.Code
		} else {
			spec.FeatureCompleteDays, spec.BugCompleteDays = &p.Feature, &p.Bug
		}
		items = append(items, object{kube.APIVersion, "ReleasePlan", map[string]any{"name": p.Slug}, spec})
	}
	for _, p := range projects {
		spec := kube.ProjectSpec{Repository: p.Owner + "/" + p.Repo, DisplayName: p.Name, BoardURL: p.BoardURL, ReleasePlan: p.PlanSlug}
		for title, date := range p.Dates {
			spec.ReleaseDates = append(spec.ReleaseDates, kube.ReleaseDate{Milestone: title, Date: date})
		}
		sort.Slice(spec.ReleaseDates, func(i, j int) bool { return spec.ReleaseDates[i].Milestone < spec.ReleaseDates[j].Milestone })
		items = append(items, object{kube.APIVersion, "SoftwareProject", map[string]any{
			"name": p.Slug, "annotations": map[string]string{kube.LegacyIDAnnotation: strconv.FormatInt(p.ID, 10)},
		}, spec})
	}
	writeJSON(w, http.StatusOK, map[string]any{"apiVersion": "v1", "kind": "List", "items": items})
}
