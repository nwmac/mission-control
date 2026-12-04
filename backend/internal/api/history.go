package api

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"workbench/backend/internal/store"
)

// Product releases only (v2.15.0), not package tags such as shell-pkg-v3.0.14. Pre-release
// flags are not looked at: v2.11.0 of rancher/dashboard was published as one by mistake.
var releaseTag = regexp.MustCompile(`^v?\d+\.\d+\.\d+$`)

func day(t time.Time) int64 { return int64(math.Floor(float64(t.UnixMilli()) / 86400000)) }

// history returns every cached issue and pull request in a compact form, for the reports,
// which are computed in the browser. Days are days since 1970 (UTC). Each item is
//
//	[type, number, created, closed|null, status, milestone|-1, [labels], author|-1, bot,
//	 default branch, merge days|null, closer|-1, title]
//
// type: 0 issue, 1 pull request. status: o open, c completed (issue) or closed unmerged
// (PR), n not planned, m merged. default branch: 1 yes, 0 no, -1 not known yet.
// Milestones, labels and people are indexes into lists.
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	_, id, ok := s.cached(w, r)
	if !ok {
		return
	}
	if id == 0 {
		writeError(w, http.StatusNotFound, "project is not cached yet")
		return
	}
	ctx := r.Context()
	row, err := s.Store.GetProject(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	if err != nil {
		s.serverError(w, err)
		return
	}
	tags, err := s.Store.ListReleases(ctx, id)
	if err != nil {
		s.serverError(w, err)
		return
	}

	milestones, labels, people := newTable(), newTable(), newTable()
	items := [][]any{}
	err = s.Store.EachHistoryItem(ctx, id, func(it store.HistoryItem) {
		kind, status, base := 0, "o", -1
		ended := it.ClosedAt
		var mergeDays any
		if it.IsPR {
			kind = 1
			if it.Base != "" {
				base = 0
				if it.Base == row.GitHub.DefaultBranch {
					base = 1
				}
			}
		}
		switch {
		case it.MergedAt != nil:
			status, ended = "m", it.MergedAt
			// to 0.1 day: whole days are too coarse for pull requests
			mergeDays = math.Floor(float64(it.MergedAt.Sub(it.CreatedAt).Milliseconds())/8640000+0.5) / 10
		case it.State != "open" && it.IsPR:
			status = "c"
		case it.State != "open" && (it.StateReason == "" || it.StateReason == "completed"):
			status = "c"
		case it.State != "open":
			status = "n"
		}
		var closed any
		if ended != nil {
			closed = day(*ended)
		}
		bot := 0
		if it.Bot {
			bot = 1
		}
		ls := make([]int, 0, len(it.Labels))
		for _, l := range it.Labels {
			ls = append(ls, labels.index(l))
		}
		items = append(items, []any{kind, it.Number, day(it.CreatedAt), closed, status, milestones.index(it.Milestone), ls,
			people.index(it.Author), bot, base, mergeDays, people.index(it.ClosedBy), it.Title})
	})
	if err != nil {
		s.serverError(w, err)
		return
	}
	releases := [][]any{}
	for _, t := range tags {
		if releaseTag.MatchString(t.Tag) {
			releases = append(releases, []any{t.Tag, day(t.PublishedAt)})
		}
	}
	today := time.Now()
	if row.Sync.FinishedAt != nil {
		today = *row.Sync.FinishedAt
	}

	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		enc = json.NewEncoder(gz)
	}
	enc.Encode(map[string]any{
		"today": day(today), "defaultBranch": row.GitHub.DefaultBranch,
		"releases": releases, "labels": labels.names,
		"people": people.names, "milestones": milestones.names, "items": items,
	})
}

// table numbers distinct strings.
type table struct {
	names []string
	ids   map[string]int
}

func newTable() *table { return &table{names: []string{}, ids: map[string]int{}} }

func (t *table) index(s string) int {
	if s == "" {
		return -1
	}
	i, ok := t.ids[s]
	if !ok {
		i = len(t.names)
		t.names = append(t.names, s)
		t.ids[s] = i
	}
	return i
}
