package api

import (
	"testing"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
)

const boardURL = "https://github.com/orgs/acme/projects/1"

func boardItem(number int, repo, option, name, at string) map[string]any {
	values := []any{}
	if option != "" {
		values = append(values, map[string]any{"name": name, "optionId": option, "updatedAt": at, "field": map[string]any{"name": "Status"}})
	}
	return map[string]any{"id": "I" + repo + string(rune('0'+number)), "type": "ISSUE", "updatedAt": at, "isArchived": false,
		"content":     map[string]any{"__typename": "Issue", "number": number, "title": "t", "state": "OPEN", "updatedAt": at, "repository": map[string]any{"nameWithOwner": repo}},
		"fieldValues": map[string]any{"nodes": values}}
}

type workflowView struct {
	State   string
	Issues  []workIssue
	Options []struct{ Name, Status, Source string }
	Fields  []github.BoardField
}

func TestWorkflow(t *testing.T) {
	h := newHarness(t)
	h.gh.boardFields = []any{map[string]any{"id": "F", "name": "Status", "dataType": "SINGLE_SELECT", "options": []any{
		map[string]string{"id": "o1", "name": "Doing", "color": "RED"}, map[string]string{"id": "o2", "name": "QA", "color": "BLUE"}}}}
	h.gh.board = []map[string]any{boardItem(1, "Acme/App", "o1", "Doing", "2026-01-05T00:00:00Z"), boardItem(2, "acme/other", "o1", "Doing", "2026-01-05T00:00:00Z")}
	get := func() (v workflowView) {
		t.Helper()
		if c := h.do("GET", "/projects/app/workflow", &v); c != 200 {
			t.Fatal(c)
		}
		return v
	}
	status := func(v workflowView, n int) string {
		for _, i := range v.Issues {
			if i.Number == n {
				return i.Status + i.Reason
			}
		}
		return "absent"
	}

	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	if v := get(); v.State != "noBoard" || len(v.Issues) != 0 {
		t.Fatalf("no board: %+v", v)
	}
	spec := kube.ProjectSpec{Repository: "acme/app", BoardURL: boardURL}
	h.apply("app", spec)
	v := get()
	// 2 is on the board in another repository only; 3 is a pull request; 5 was closed long ago
	if v.State != "ok" || len(v.Fields) != 1 || status(v, 1) != "unmapped" || status(v, 2) != "notOnBoard" || status(v, 3) != "absent" || status(v, 4) != "done" || status(v, 5) != "absent" {
		t.Fatalf("by name: %+v", v)
	}
	spec.Workflow = &kube.ProjectWorkflow{Statuses: []kube.StatusMapping{{Option: "Doing", Status: "working"}}, NotOnBoard: "triage"}
	h.apply("app", spec)
	v = get()
	if status(v, 1) != "working" || status(v, 2) != "triage" || v.Issues[0].Since.Format(time.DateOnly) != "2026-01-05" || v.Issues[0].Milestone != "v1.0" {
		t.Fatalf("mapped: %+v", v)
	}
	var rel struct {
		Projects map[string]map[string]map[string]int
	}
	h.do("GET", "/workflow/releases", &rel)
	// 1 working, 2 triage (not on the board), and closed 4 and 5 done: 5 long ago, but in this open milestone
	if c := rel.Projects["app"]["v1.0"]; c["working"] != 1 || c["triage"] != 1 || c["done"] != 2 || len(rel.Projects["app"]) != 1 {
		t.Fatalf("releases: %+v", rel.Projects)
	}
	var sum struct{ Projects map[string]flowView }
	h.do("GET", "/workflow/summary", &sum)
	if s := sum.Projects["app"]; s.State != "ok" || s.Counts["working"] != 1 || s.Counts["triage"] != 1 || s.Counts["done"] != 1 || s.Unmapped != 0 {
		t.Fatalf("summary: %+v", s)
	}

	// Another workflow: what was mapped to its statuses no longer is
	h.cat.workflow = []kube.WorkflowStatus{{ID: "todo", Name: "Todo", Kind: "waiting"}, {ID: "x", Name: "doing", Kind: "active"}, {ID: "end", Name: "End", Kind: "done"}}
	if v = get(); status(v, 1) != "unmapped" || status(v, 4) != "end" {
		t.Fatalf("custom: %+v", v)
	}
	var wf struct {
		Generation int
		Statuses   []kube.WorkflowStatus
	}
	if h.do("GET", "/workflow", &wf); wf.Generation != 1 || len(wf.Statuses) != 3 {
		t.Fatalf("workflow: %+v", wf)
	}
	spec.Workflow = &kube.ProjectWorkflow{Field: "Nope"}
	h.apply("app", spec)
	if v = get(); v.State != "noField" || len(v.Fields) != 1 {
		t.Fatalf("no field: %+v", v)
	}
}

func TestBoardChangesAreKept(t *testing.T) {
	h := newHarness(t)
	sync := func(items ...map[string]any) {
		h.gh.board = items
		if c := h.do("POST", "/projects/app/sync", nil); c != 202 {
			t.Fatal(c)
		}
		h.syncer.Wait()
	}
	count := func(want int, what string) {
		t.Helper()
		if n, err := h.st.CountBoardChanges(t.Context(), 1); err != nil || n != want {
			t.Fatalf("%s: %d changes, want %d (%v)", what, n, want, err)
		}
	}
	h.gh.board = []map[string]any{boardItem(1, "acme/app", "o1", "Doing", "2026-01-05T00:00:00Z")}
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", BoardURL: boardURL})
	count(1, "first")
	sync(boardItem(1, "acme/app", "o2", "QA", "2026-01-06T00:00:00Z"))
	count(2, "moved")
	// The cache is thrown away and filled again: nothing is lost or counted twice
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", BoardURL: boardURL + "/views/1"})
	count(2, "reread")
	sync(boardItem(1, "acme/app", "", "", "2026-01-07T00:00:00Z"))
	count(3, "cleared")
	sync(boardItem(1, "acme/app", "o1", "Doing", "2026-01-08T00:00:00Z"))
	sync()
	count(5, "left the board")
}

func TestWorkflowHistoryAndMoves(t *testing.T) {
	h := newHarness(t)
	at := func(hours int) string {
		return time.Now().Add(-time.Duration(hours) * time.Hour).UTC().Format(time.RFC3339)
	}
	option := func(id, name string) map[string]string {
		return map[string]string{"id": id, "name": name, "color": "RED"}
	}
	h.gh.boardFields = []any{map[string]any{"id": "F", "name": "Status", "dataType": "SINGLE_SELECT", "options": []any{option("o1", "Doing"), option("o2", "QA"), option("o3", "Coding")}}}
	spec := kube.ProjectSpec{Repository: "acme/app", BoardURL: boardURL, Workflow: &kube.ProjectWorkflow{
		Statuses: []kube.StatusMapping{{Option: "Doing", Status: "working"}, {Option: "Coding", Status: "working"}}, Limits: []kube.StatusLimit{{Status: "qa", Limit: 3}, {Status: "review", Limit: 0}}}}
	h.cat.workflow = []kube.WorkflowStatus{{ID: "working", Name: "Working", Kind: "active", Limit: 5}, {ID: "review", Name: "Review", Kind: "active", Limit: 5}, {ID: "qa", Name: "QA", Kind: "active", Limit: 9}, {ID: "done", Name: "Done", Kind: "done"}}
	step := func(option, name string, hours int) {
		h.gh.board = []map[string]any{boardItem(1, "acme/app", option, name, at(hours))}
		h.do("POST", "/projects/app/sync", nil)
		h.syncer.Wait()
	}
	h.gh.board = []map[string]any{boardItem(1, "acme/app", "o1", "Doing", at(200))}
	h.apply("app", spec)
	step("o3", "Coding", 30) // the same status in the workflow
	step("o2", "QA", 20)

	var v struct {
		State         string
		Statuses      []kube.WorkflowStatus
		RecordedSince *time.Time
		Issues        [][6]int64
		Changes       [][3]int64
		OpenPrs       map[string]int
	}
	h.do("GET", "/projects/app/workflow/history", &v)
	if v.State != "ok" || v.RecordedSince == nil || time.Since(*v.RecordedSince) > time.Minute || len(v.Changes) != 3 || v.Changes[2][2] != 2 || v.OpenPrs["v1.0"] != 1 {
		t.Fatalf("history: %+v", v)
	}
	if v.Statuses[0].Limit != 5 || v.Statuses[1].Limit != 0 || v.Statuses[2].Limit != 3 || h.cat.workflow[2].Limit != 9 {
		t.Fatalf("limits: %+v", v.Statuses)
	}
	// 5 was completed long ago, but in a milestone that is still open
	if len(v.Issues) != 4 || v.Issues[0][4] != 2 || v.Issues[1][4] != -1 || v.Issues[3][0] != 5 || v.Issues[3][2] == 0 || v.Issues[3][4] != 3 {
		t.Fatalf("issues: %+v", v.Issues)
	}
	var m struct{ Moves []move }
	h.do("GET", "/workflow/moves?days=7", &m)
	if len(m.Moves) != 1 || m.Moves[0].From != "working" || m.Moves[0].To != "qa" || m.Moves[0].Project != "app" {
		t.Fatalf("moves: %+v", m.Moves)
	}
	// An option that was deleted on GitHub is still understood through the mapping
	h.gh.boardFields = []any{map[string]any{"id": "F", "name": "Status", "dataType": "SINGLE_SELECT", "options": []any{option("o2", "QA")}}}
	step("o2", "QA", 20)
	if h.do("GET", "/projects/app/workflow/history", &v); v.Changes[0][2] != 0 {
		t.Fatalf("deleted option: %+v", v.Changes)
	}
	var all struct{ Projects map[string]workflowView }
	if h.do("GET", "/workflow/issues", &all); len(all.Projects["app"].Issues) != 3 {
		t.Fatalf("all: %+v", all)
	}
}
