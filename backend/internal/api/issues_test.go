package api

import (
	"slices"
	"strings"
	"testing"
	"time"

	"workbench/backend/internal/kube"
)

// Code and pull requests in one repository, issues in another, and only some of them.
func TestIssuesFromAnotherRepository(t *testing.T) {
	h := newHarness(t)
	now := time.Now().UTC().Truncate(time.Second)
	h.gh.tracker = []fakeIssue{
		{1, false, "open", now.Add(-5 * time.Hour)},          // area/ui; same number as an issue of acme/app
		{3, false, "open", now.Add(-4 * time.Hour)},          // area/ui; same number as a pull request of acme/app
		{8, false, "open", now.Add(-3 * time.Hour)},          // another area
		{9, true, "open", now.Add(-2 * time.Hour)},           // a pull request of the tracker: not ours
		{10, false, "closed", now.Add(-20 * 24 * time.Hour)}, // area/ui
	}
	h.gh.labels = map[int]string{1: "area/ui", 3: "area/ui", 8: "area/backend", 9: "area/ui", 10: "area/ui"}
	spec := kube.ProjectSpec{Repository: "acme/app", Issues: &kube.IssueSource{Repository: "acme/tracker", Labels: []string{"area/ui"}}}
	h.apply("app", spec)

	type item struct {
		Number int
		IsPR   bool
		Title  string
	}
	list := func() (issues, prs []int) {
		var v struct{ Issues []item }
		h.do("GET", "/projects/app/issues?limit=100", &v)
		for _, i := range v.Issues {
			if i.IsPR {
				prs = append(prs, i.Number)
			} else {
				issues = append(issues, i.Number)
			}
		}
		return issues, prs
	}
	same := func(a, b []int) bool { return slices.Equal(a, b) }
	issues, prs := list()
	if !same(sorted(issues), []int{1, 3, 10}) || !same(prs, []int{3}) {
		t.Fatalf("issues %v, pull requests %v", issues, prs)
	}
	v := h.project("app")
	if !v.Cache.Complete || v.Summary.OpenIssues != 2 || v.Summary.OpenPRs != 1 || v.Summary.Labels != 1 {
		t.Fatalf("view: %+v %+v", v.Cache, v.Summary)
	}
	// only one label: the full read asks GitHub for it
	var labelled bool
	for _, q := range h.gh.listings {
		labelled = labelled || strings.Contains(q, "labels=area%2Fui")
	}
	if !labelled {
		t.Error("full read without the label:", h.gh.listings)
	}
	// milestones are the tracker's, and counted from what belongs to the project
	var ms struct {
		Milestones []struct {
			Title                    string
			OpenIssues, ClosedIssues int
		}
	}
	h.do("GET", "/projects/app/milestones", &ms)
	// open: issues 1 and 3 and pull request 3; closed: issue 10. Not GitHub's 99s.
	if len(ms.Milestones) != 1 || ms.Milestones[0].Title != "v1.0" || ms.Milestones[0].OpenIssues != 3 || ms.Milestones[0].ClosedIssues != 1 {
		t.Fatalf("milestones: %+v", ms.Milestones)
	}
	var hist struct {
		Milestones []string
		Items      [][]any
	}
	h.do("GET", "/projects/app/history", &hist)
	if len(hist.Items) != 4 || len(hist.Milestones) != 1 || hist.Milestones[0] != "v1.0" {
		t.Fatalf("history: %+v", hist)
	}

	// The label is removed from issue 1 on GitHub: it no longer belongs to the project
	h.gh.labels[1] = "area/backend"
	h.gh.tracker[0].UpdatedAt = now.Add(time.Minute)
	h.do("POST", "/projects/app/sync", nil)
	h.syncer.Wait()
	if issues, _ = list(); !same(sorted(issues), []int{3, 10}) {
		t.Fatalf("after the label went: %v", issues)
	}

	// Another filter: read again
	spec.Issues.Labels = []string{"area/backend", "area/ui"}
	h.apply("app", spec)
	if issues, _ = list(); !same(sorted(issues), []int{1, 3, 8, 10}) {
		t.Fatalf("two labels: %v", issues)
	}
	// Back to the project's own repository
	spec.Issues = nil
	h.apply("app", spec)
	if issues, prs = list(); !same(sorted(issues), []int{1, 2, 4, 5}) || !same(prs, []int{3}) {
		t.Fatalf("own issues: %v %v", issues, prs)
	}
}

func sorted(a []int) []int {
	out := append([]int{}, a...)
	slices.Sort(out)
	return out
}

// The owner's picture is kept, also for projects that were cached before it was.
func TestAvatar(t *testing.T) {
	h := newHarness(t)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	if a := h.project("app").GitHub.AvatarURL; a != "https://avatars.example/acme" {
		t.Fatalf("avatar: %q", a)
	}
	row, _ := h.st.GetByUID(t.Context(), "uid-1")
	old := *row.GitHub
	old.AvatarURL = ""
	if err := h.st.SetGitHub(t.Context(), row.ID, &old); err != nil {
		t.Fatal(err)
	}
	// no need to wait for the next sync, or to ask for one
	h.settle()
	if a := h.project("app").GitHub.AvatarURL; a != "https://avatars.example/acme" {
		t.Fatalf("avatar after an older cache: %q", a)
	}
	// Once only: a repository whose owner has no picture is not synced again and again
	if err := h.st.SetGitHub(t.Context(), row.ID, &old); err != nil {
		t.Fatal(err)
	}
	h.gh.reset()
	h.settle()
	if reqs, _ := h.gh.reset(); len(reqs) != 0 {
		t.Fatalf("synced again: %v", reqs)
	}
}
