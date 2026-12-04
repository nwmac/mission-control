// Package workflow translates the statuses of a project's GitHub board into those of the
// one development workflow that the UI is built around.
package workflow

import (
	"strings"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
)

// DefaultField is the board field that holds the status, unless the project names another.
const DefaultField = "Status"

// Kinds of statuses. They say what a status means, whatever it is called.
const (
	Waiting = "waiting" // not started
	Active  = "active"  // being worked on
	Done    = "done"
)

// Default is the workflow used until one has been configured.
func Default() []kube.WorkflowStatus {
	return []kube.WorkflowStatus{
		{ID: "triage", Name: "Triage", Kind: Waiting},
		{ID: "backlog", Name: "Backlog", Kind: Waiting},
		{ID: "working", Name: "Working", Kind: Active},
		{ID: "review", Name: "Review", Kind: Active},
		{ID: "qa", Name: "QA", Kind: Active},
		{ID: "done", Name: "Done", Kind: Done},
	}
}

// Why an open issue has no status in the workflow.
const (
	Unmapped   = "unmapped"   // its board status has not been mapped
	LeftOut    = "leftOut"    // its board status is deliberately not part of the workflow
	NoStatus   = "noStatus"   // it is on the board, without a status
	NotOnBoard = "notOnBoard" // it is not on the board, or archived there
)

// Option is a status of the board and what it is in the workflow.
type Option struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
	Status  string `json:"status"`  // "" if none
	LeftOut bool   `json:"leftOut"` // deliberately none
	// Source: saved, name (the names are the same), or "" if it is not mapped
	Source string `json:"source"`
}

// Placement is where an issue is in the workflow.
type Placement struct {
	Status string    `json:"status"` // "" if it is not in the workflow, see Reason
	Reason string    `json:"reason,omitempty"`
	Board  string    `json:"board,omitempty"` // its status on the board
	Since  time.Time `json:"since"`
	// Mismatch: the board and the issue contradict each other. closed: closed, but the board
	// says it is not done. open: the board says it is done, but it is open.
	Mismatch string `json:"mismatch,omitempty"`
}

// Mapper places the issues of one project.
type Mapper struct {
	Field   string
	Options []Option

	kinds      map[string]string
	done       string // what closed issues are
	noStatus   string
	notOnBoard string
	saved      []kube.StatusMapping
	byName     map[string]string
}

// New combines the workflow, a project's mapping (may be nil) and its board's fields.
func New(statuses []kube.WorkflowStatus, pw *kube.ProjectWorkflow, fields []github.BoardField) *Mapper {
	m := &Mapper{Field: DefaultField, Options: []Option{}, kinds: map[string]string{}}
	m.byName = map[string]string{}
	for _, s := range statuses {
		m.kinds[s.ID] = s.Kind
		m.byName[key(s.Name)] = s.ID
		if s.Kind == Done && m.done == "" {
			m.done = s.ID
		}
	}
	if pw != nil {
		if pw.Field != "" {
			m.Field = pw.Field
		}
		m.saved = pw.Statuses
		// A status that has been removed from the workflow does not count
		if m.kinds[pw.NoStatus] != "" {
			m.noStatus = pw.NoStatus
		}
		if m.kinds[pw.NotOnBoard] != "" {
			m.notOnBoard = pw.NotOnBoard
		}
	}
	for _, f := range fields {
		if f.Name != m.Field {
			continue
		}
		for _, o := range f.Options {
			opt := Option{ID: o.ID, Name: o.Name, Color: o.Color}
			if s := find(m.saved, o); s != nil && s.Status == "" {
				opt.LeftOut, opt.Source = true, "saved"
			} else if s != nil && m.kinds[s.Status] != "" {
				opt.Status, opt.Source = s.Status, "saved"
			} else if id := m.byName[key(o.Name)]; s == nil && id != "" {
				opt.Status, opt.Source = id, "name"
			}
			m.Options = append(m.Options, opt)
		}
	}
	return m
}

func key(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// find matches by name first: it is what people edit. The ID finds options renamed on GitHub.
func find(saved []kube.StatusMapping, o github.BoardOption) *kube.StatusMapping {
	for i := range saved {
		if key(saved[i].Option) == key(o.Name) {
			return &saved[i]
		}
	}
	for i := range saved {
		if saved[i].OptionID != "" && saved[i].OptionID == o.ID {
			return &saved[i]
		}
	}
	return nil
}

// HasField reports whether the board has the status field.
func (m *Mapper) HasField() bool { return len(m.Options) > 0 }

// StatusOf translates a value of the board. Options that have been deleted from it since are
// still found in the project's mapping.
func (m *Mapper) StatusOf(value, optionID string) (status string, leftOut bool) {
	for _, o := range m.Options {
		// by ID, as the value is the option's name when the item was last read
		if o.ID == optionID || optionID == "" && o.Name == value {
			return o.Status, o.LeftOut
		}
	}
	if s := find(m.saved, github.BoardOption{ID: optionID, Name: value}); s != nil && m.kinds[s.Status] != "" {
		return s.Status, false
	} else if s != nil {
		return "", s.Status == ""
	}
	return m.byName[key(value)], false
}

// NoStatus is what issues without a status on the board are, NotOnBoard those not on it.
func (m *Mapper) NoStatus() string { return m.noStatus }

func (m *Mapper) NotOnBoard() string { return m.notOnBoard }

// Place says where an issue is.
func (m *Mapper) Place(it store.WorkItem) Placement {
	p := Placement{Since: it.CreatedAt}
	if it.OnBoard {
		p.Board = it.Value
		if it.ValueAt != nil {
			p.Since = *it.ValueAt
		}
	}
	switch {
	case !it.OnBoard:
		p.Status, p.Reason = m.notOnBoard, NotOnBoard
	case it.Value == "":
		p.Status, p.Reason = m.noStatus, NoStatus
	default:
		p.Reason = Unmapped
		var leftOut bool
		if p.Status, leftOut = m.StatusOf(it.Value, it.OptionID); leftOut {
			p.Reason = LeftOut
		}
	}
	closed := it.State == "closed"
	if p.Reason == LeftOut {
		return p
	}
	if closed && m.kinds[p.Status] != Done {
		// Whatever the board says, a closed issue is not being worked on
		if it.OnBoard && p.Status != "" && p.Reason == Unmapped {
			p.Mismatch = "closed"
		}
		p.Status = m.done
		if it.ClosedAt != nil {
			p.Since = *it.ClosedAt
		}
	} else if !closed && m.kinds[p.Status] == Done {
		p.Mismatch = "open"
	}
	if p.Status != "" {
		p.Reason = ""
	}
	return p
}
