package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
)

// historyDays is how far back completed issues are returned.
const historyDays = 365

// Positions in the list of statuses, for none of them.
const (
	noPosition = -1
	isOutside  = -2 // deliberately left out
)

// workflowHistory returns what forecasts and flow charts are computed from: open and completed
// issues, and the recorded changes of status. Arrays, as it can be a lot:
//
//	issues:  [number, created, closed (0: open), milestone, status, contradicts the board (0/1)]
//	changes: [number, at, status], by number and time
//
// Times are Unix seconds. Milestones and statuses are positions in their lists; a status is -1
// for none and -2 if left out of the workflow.
func (s *Server) workflowHistory(w http.ResponseWriter, r *http.Request) {
	cr, id, ok := s.cached(w, r)
	if !ok {
		return
	}
	v, err := s.historyOf(r.Context(), cr, id)
	s.replyWith(w, v, err)
}

func (s *Server) historyOf(ctx context.Context, cr kube.SoftwareProject, id int64) (map[string]any, error) {
	list := s.limited(cr)
	position := map[string]int{"": noPosition}
	for i, st := range list {
		position[st.ID] = i
	}
	out := map[string]any{"state": "notCached", "statuses": list, "milestones": []string{}, "openPrs": map[string]int{}, "recordedSince": nil,
		"days": historyDays, "issues": [][6]int64{}, "changes": [][3]int64{}, "notOnBoard": noPosition}
	if id == 0 {
		return out, nil
	}
	ms, err := s.Store.ListMilestones(ctx, id)
	if err != nil {
		return nil, err
	}
	var open []int
	milestones, index, byTitle := []string{}, map[int]int64{}, map[string]int64{}
	for i, m := range ms {
		milestones = append(milestones, m.Title)
		index[m.Number], byTitle[m.Title] = int64(i), int64(i)
		if m.State == "open" {
			open = append(open, m.Number)
		}
	}
	p, err := s.place(ctx, cr, time.Now().AddDate(0, 0, -historyDays), open...)
	if err != nil {
		return nil, err
	}
	out["state"], out["milestones"] = p.State, milestones
	prs, err := s.Store.OpenPRs(ctx, id)
	if err != nil {
		return nil, err
	}
	out["openPrs"] = prs
	if p.State != "ok" {
		return out, nil
	}
	out["notOnBoard"] = position[p.Mapper.NotOnBoard()]
	issues := make([][6]int64, 0, len(p.Items))
	for i, it := range p.Items {
		row := [6]int64{int64(it.Number), it.CreatedAt.Unix(), 0, -1, int64(position[p.Places[i].Status]), 0}
		if it.State == "closed" && it.ClosedAt != nil {
			row[2] = it.ClosedAt.Unix()
		}
		if m, ok := index[it.MilestoneNumber]; ok {
			row[3] = m
		} else if m, ok := byTitle[it.MilestoneTitle]; ok {
			row[3] = m
		}
		if p.Places[i].Reason == "leftOut" {
			row[4] = isOutside
		}
		if p.Places[i].Mismatch != "" {
			row[5] = 1
		}
		issues = append(issues, row)
	}
	changes, since, err := s.Store.BoardChanges(ctx, id, p.repos, p.Mapper.Field)
	if err != nil {
		return nil, err
	}
	rows := make([][3]int64, 0, len(changes))
	for _, c := range changes {
		rows = append(rows, [3]int64{int64(c.Number), c.At.Unix(), int64(changePosition(p, position, c))})
	}
	out["issues"], out["changes"], out["recordedSince"] = issues, rows, since
	return out, nil
}

func changePosition(p placed, position map[string]int, c store.BoardChange) int {
	if c.Value == "" {
		return position[p.Mapper.NoStatus()]
	}
	status, leftOut := p.Mapper.StatusOf(c.Value, c.OptionID)
	if leftOut {
		return isOutside
	}
	return position[status]
}

type move struct {
	Project string    `json:"project"`
	Number  int       `json:"number"`
	From    string    `json:"from"` // status, "" if none or not known
	To      string    `json:"to"`
	Board   string    `json:"board"`
	At      time.Time `json:"at"`
}

// workflowMoves returns the changes of status of the last ?days= days, of all projects.
func (s *Server) workflowMoves(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	days = min(max(days, 1), doneDays)
	from := time.Now().AddDate(0, 0, -days)
	out := []move{}
	for _, cr := range s.Catalog.Projects() {
		p, err := s.place(r.Context(), cr, recently())
		if err != nil {
			s.serverError(w, err)
			return
		}
		if p.State != "ok" {
			continue
		}
		changes, _, err := s.Store.BoardChanges(r.Context(), p.row.ID, p.repos, p.Mapper.Field)
		if err != nil {
			s.serverError(w, err)
			return
		}
		for i, c := range changes {
			if c.At.Before(from) {
				continue
			}
			m := move{Project: cr.Name, Number: c.Number, Board: c.Value, At: c.At}
			m.To, _ = p.Mapper.StatusOf(c.Value, c.OptionID)
			if i > 0 && changes[i-1].Number == c.Number {
				m.From, _ = p.Mapper.StatusOf(changes[i-1].Value, changes[i-1].OptionID)
			}
			if m.To != "" && m.To != m.From { // e.g. between two board statuses that are the same here
				out = append(out, m)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"moves": out})
}
