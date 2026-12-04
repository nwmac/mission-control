package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
	"workbench/backend/internal/workflow"
)

// doneDays is how long completed issues stay in the workflow.
const doneDays = 14

// statuses of the workflow; the default ones if none have been configured.
func (s *Server) statuses() (list []kube.WorkflowStatus, generation int64) {
	if wf, ok := s.Catalog.Workflow(); ok && len(wf.Spec.Statuses) > 0 {
		return wf.Spec.Statuses, wf.Generation
	}
	return workflow.Default(), 0
}

// limited is the workflow with the limits of one project.
func (s *Server) limited(cr kube.SoftwareProject) []kube.WorkflowStatus {
	list, _ := s.statuses()
	list = append([]kube.WorkflowStatus{}, list...)
	if cr.Spec.Workflow != nil {
		for _, l := range cr.Spec.Workflow.Limits {
			for i := range list {
				if list[i].ID == l.Status {
					list[i].Limit = l.Limit
				}
			}
		}
	}
	return list
}

// getWorkflow returns the workflow. Generation 0 means it has not been configured.
func (s *Server) getWorkflow(w http.ResponseWriter, _ *http.Request) {
	list, gen := s.statuses()
	writeJSON(w, http.StatusOK, map[string]any{"statuses": list, "generation": gen, "defaults": workflow.Default(), "doneDays": doneDays})
}

// placed is a project's issues in the workflow.
type placed struct {
	// State: ok, noBoard (none, or not on GitHub), notCached (not read yet), noField (the
	// board has no such status field)
	State  string
	Fields []github.BoardField // those that could hold the status
	Mapper *workflow.Mapper
	Items  []store.WorkItem
	Places []workflow.Placement
	row    store.Project
	repos  []string
}

func (s *Server) place(ctx context.Context, cr kube.SoftwareProject, completedSince time.Time, milestones ...int) (placed, error) {
	list, _ := s.statuses()
	p := placed{State: "notCached", Fields: []github.BoardField{}, Mapper: workflow.New(list, cr.Spec.Workflow, nil)}
	if _, ok := github.ParseBoardURL(cr.Spec.BoardURL); !ok {
		p.State = "noBoard"
		return p, nil
	}
	row, err := s.Store.GetByUID(ctx, string(cr.UID))
	if errors.Is(err, store.ErrNotFound) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.row = row
	fields, err := s.Store.BoardFields(ctx, row.ID)
	// after the board was changed, the old one is still cached for a moment
	if errors.Is(err, store.ErrNotFound) || err == nil && row.BoardURL != cr.Spec.BoardURL {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	for _, f := range fields {
		if len(f.Options) > 0 {
			p.Fields = append(p.Fields, f)
		}
	}
	p.Mapper = workflow.New(list, cr.Spec.Workflow, fields)
	if !p.Mapper.HasField() {
		p.State = "noField"
		return p, nil
	}
	p.State = "ok"
	// Boards use the repository's current name, the resource may have an earlier one
	p.repos = []string{cr.Spec.Repository, row.GitHub.FullName}
	if r := cr.IssueRepo(); r != "" {
		p.repos = []string{r}
	}
	if p.Items, err = s.Store.WorkItems(ctx, row.ID, p.repos, p.Mapper.Field, completedSince, milestones...); err != nil {
		return p, err
	}
	for _, it := range p.Items {
		p.Places = append(p.Places, p.Mapper.Place(it))
	}
	return p, nil
}

type workIssue struct {
	Number    int        `json:"number"`
	Title     string     `json:"title"`
	State     string     `json:"state"`
	Author    string     `json:"author"`
	Assignees []string   `json:"assignees"`
	Labels    []string   `json:"labels"`
	Milestone string     `json:"milestone"`
	HTMLURL   string     `json:"htmlUrl"`
	CreatedAt time.Time  `json:"createdAt"`
	ClosedAt  *time.Time `json:"closedAt,omitempty"`
	workflow.Placement
}

type flow struct {
	State    string                `json:"state"`
	Statuses []kube.WorkflowStatus `json:"statuses"`
	DoneDays int                   `json:"doneDays"`
	Field    string                `json:"field"`
	Fields   []github.BoardField   `json:"fields"`
	Options  []workflow.Option     `json:"options"`
	Mapping  *kube.ProjectWorkflow `json:"mapping"`
	Issues   []workIssue           `json:"issues"`
}

func (s *Server) flow(ctx context.Context, cr kube.SoftwareProject) (flow, error) {
	p, err := s.place(ctx, cr, recently())
	if err != nil {
		return flow{}, err
	}
	titles, err := s.titles(ctx, p)
	if err != nil {
		return flow{}, err
	}
	issues := make([]workIssue, 0, len(p.Items))
	for i, it := range p.Items {
		issues = append(issues, workIssue{it.Number, it.Title, it.State, it.Author, append([]string{}, it.Assignees...), append([]string{}, it.Labels...),
			first(titles[it.MilestoneNumber], it.MilestoneTitle), it.HTMLURL, it.CreatedAt, it.ClosedAt, p.Places[i]})
	}
	return flow{p.State, s.limited(cr), doneDays, p.Mapper.Field, p.Fields, p.Mapper.Options, cr.Spec.Workflow, issues}, nil
}

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func recently() time.Time { return time.Now().AddDate(0, 0, -doneDays) }

// titles of the milestones by number.
func (s *Server) titles(ctx context.Context, p placed) (map[int]string, error) {
	out := map[int]string{}
	if p.row.ID == 0 {
		return out, nil
	}
	ms, err := s.Store.ListMilestones(ctx, p.row.ID)
	for _, m := range ms {
		out[m.Number] = m.Title
	}
	return out, err
}

// projectWorkflow returns a project's issues by status, and how its board is mapped.
func (s *Server) projectWorkflow(w http.ResponseWriter, r *http.Request) {
	if cr, ok := s.resource(w, r); ok {
		f, err := s.flow(r.Context(), cr)
		s.replyWith(w, f, err)
	}
}

// allWorkflows returns the same for every project.
func (s *Server) allWorkflows(w http.ResponseWriter, r *http.Request) {
	out := map[string]flow{}
	for _, cr := range s.Catalog.Projects() {
		f, err := s.flow(r.Context(), cr)
		if err != nil {
			s.serverError(w, err)
			return
		}
		out[cr.Name] = f
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

func (s *Server) replyWith(w http.ResponseWriter, v any, err error) {
	if err != nil {
		s.serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

type flowView struct {
	State    string           `json:"state"`
	Counts   map[string]int   `json:"counts"`   // by status
	Outside  map[string]int   `json:"outside"`  // not in the workflow, by reason
	Mismatch int              `json:"mismatch"` // board and issue contradict each other
	Unmapped int              `json:"unmapped"` // board statuses that are not mapped
	Limits   map[string]int64 `json:"limits"`   // by status
}

// workflowSummary returns how many issues of every project have which status.
func (s *Server) workflowSummary(w http.ResponseWriter, r *http.Request) {
	out := map[string]flowView{}
	for _, cr := range s.Catalog.Projects() {
		p, err := s.place(r.Context(), cr, recently())
		if err != nil {
			s.serverError(w, err)
			return
		}
		v := flowView{State: p.State, Counts: map[string]int{}, Outside: map[string]int{}, Limits: map[string]int64{}}
		for _, l := range s.limited(cr) {
			if l.Limit > 0 {
				v.Limits[l.ID] = l.Limit
			}
		}
		for _, pl := range p.Places {
			if pl.Status != "" {
				v.Counts[pl.Status]++
			} else {
				v.Outside[pl.Reason]++
			}
			if pl.Mismatch != "" {
				v.Mismatch++
			}
		}
		for _, o := range p.Mapper.Options {
			if o.Source == "" {
				v.Unmapped++
			}
		}
		out[cr.Name] = v
	}
	list, _ := s.statuses()
	writeJSON(w, http.StatusOK, map[string]any{"statuses": list, "doneDays": doneDays, "projects": out})
}

// workflowReleases returns, for every project, how many issues of each open milestone have
// which status. Completed issues count whenever they were completed. Issues left out of the
// workflow don't count.
func (s *Server) workflowReleases(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]map[string]map[string]int{}
	for _, cr := range s.Catalog.Projects() {
		row, err := s.Store.GetByUID(ctx, string(cr.UID))
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			s.serverError(w, err)
			return
		}
		ms, err := s.Store.ListMilestones(ctx, row.ID)
		if err != nil {
			s.serverError(w, err)
			return
		}
		titles := map[int]string{}
		var open []int
		for _, m := range ms {
			if m.State == "open" {
				titles[m.Number] = m.Title
				open = append(open, m.Number)
			}
		}
		p, err := s.place(ctx, cr, recently(), open...)
		if err != nil {
			s.serverError(w, err)
			return
		}
		if p.State != "ok" {
			continue
		}
		counts := map[string]map[string]int{}
		for i, it := range p.Items {
			title := titles[it.MilestoneNumber]
			if title == "" || p.Places[i].Status == "" {
				continue
			}
			if counts[title] == nil {
				counts[title] = map[string]int{}
			}
			counts[title][p.Places[i].Status]++
		}
		out[cr.Name] = counts
	}
	list, _ := s.statuses()
	writeJSON(w, http.StatusOK, map[string]any{"statuses": list, "projects": out})
}
