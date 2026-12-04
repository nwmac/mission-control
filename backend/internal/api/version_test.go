package api

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
)

func TestParseVersion(t *testing.T) {
	// as in the UI's releases.test.ts
	for title, want := range map[string]string{
		"v2.16.0": "2.16.0", "v2.16.1": "2.16.1", "v3": "3.0.0", "2.17": "2.17.0", "Rancher v2.15.4": "2.15.4", "v2.16.0-rc1": "2.16.0", "dashboard-v2.16.1": "2.16.1",
		"v2.16.10": "2.16.10", "Sprint 12": "", "Backlog": "", "Q3 2027": "", "2027": "", "2.x": "", "1.2.3.4": "",
	} {
		got := ""
		if v, ok := parseVersion(title); ok {
			got = fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
		}
		if got != want {
			t.Errorf("%s: %q, want %q", title, got, want)
		}
	}
}

func TestHighestVersionFirst(t *testing.T) {
	var ms []github.Milestone
	for i, s := range []string{"v2.9.10", "Sprint 12", "v2.16.0-rc2", "v2.16.0-rc10", "v2.16.0", "v2.15.5", "v2.15.10", "Other"} {
		ms = append(ms, github.Milestone{Number: i + 1, Title: s})
	}
	sort.SliceStable(ms, func(i, j int) bool { return higherVersion(ms[i], ms[j]) })
	var got []string
	for _, m := range ms {
		got = append(got, m.Title)
	}
	if s := strings.Join(got, " "); s != "v2.16.0 v2.16.0-rc10 v2.16.0-rc2 v2.15.10 v2.15.5 v2.9.10 Sprint 12 Other" {
		t.Error(s)
	}
}

func TestNextMilestoneOnASharedDay(t *testing.T) {
	h := newHarness(t)
	day := time.Now().UTC().AddDate(0, 0, 10).Format(time.DateOnly)
	h.apply("app", kube.ProjectSpec{Repository: "acme/app"})
	row, err := h.st.GetByUID(t.Context(), "uid-1")
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().UTC().AddDate(0, 0, 10).Truncate(24 * time.Hour)
	sooner, later := due.AddDate(0, 0, -1), due.Add(7*time.Hour) // later that day on GitHub
	set := func(ms ...github.Milestone) {
		if err := h.st.ReplaceMilestones(t.Context(), row.ID, ms); err != nil {
			t.Fatal(err)
		}
	}
	m := func(n int, title string, d time.Time) github.Milestone {
		return github.Milestone{Number: n, Title: title, State: "open", DueOn: &d, UpdatedAt: d}
	}
	next := func() string { return h.project("app").Summary.NextMilestone.Title }

	set(m(1, "v2.16.0", later), m(2, "v2.15.5", due), m(9, "v2.14.10", due))
	if next() != "v2.16.0" {
		t.Error(next())
	}
	set(m(1, "v2.16.0", due), m(2, "v2.15.5", sooner))
	if next() != "v2.15.5" {
		t.Error("sooner goes first:", next())
	}
	// a date set in Workbench counts, too
	h.apply("app", kube.ProjectSpec{Repository: "acme/app", ReleaseDates: []kube.ReleaseDate{{Milestone: "v2.15.5", Date: day}}})
	set(m(1, "v2.16.0", later), m(2, "v2.15.5", sooner))
	if next() != "v2.16.0" {
		t.Error("workbench date:", next())
	}
}
