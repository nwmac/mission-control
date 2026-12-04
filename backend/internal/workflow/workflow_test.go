package workflow

import (
	"testing"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
)

var board = []github.BoardField{{Name: "Size", Options: []github.BoardOption{{ID: "s", Name: "S"}}}, {Name: "Status", Options: []github.BoardOption{
	{ID: "1", Name: "To triage"}, {ID: "2", Name: " backlog"}, {ID: "3", Name: "Renamed"}, {ID: "4", Name: "Shipped"}, {ID: "5", Name: "Epics"}, {ID: "6", Name: "New one"}, {ID: "7", Name: "QA"},
}}}

func mapping() *kube.ProjectWorkflow {
	return &kube.ProjectWorkflow{Statuses: []kube.StatusMapping{
		{Option: "to triage", Status: "triage"}, {Option: "In progress", OptionID: "3", Status: "working"}, {Option: "Shipped", Status: "done"},
		{Option: "Epics"}, {Option: "QA", Status: "was-removed"},
	}}
}

func TestMapping(t *testing.T) {
	want := []Option{{Status: "triage", Source: "saved"}, {Status: "backlog", Source: "name"}, {Status: "working", Source: "saved"},
		{Status: "done", Source: "saved"}, {LeftOut: true, Source: "saved"}, {}, {}}
	for i, o := range New(Default(), mapping(), board).Options {
		if o.Status != want[i].Status || o.Source != want[i].Source || o.LeftOut != want[i].LeftOut {
			t.Errorf("%s: %+v", o.Name, o)
		}
	}
	if m := New(Default(), &kube.ProjectWorkflow{Field: "Gone"}, board); m.HasField() {
		t.Error("has a field that does not exist")
	}
	if m := New(Default(), &kube.ProjectWorkflow{Field: "Size"}, board); len(m.Options) != 1 {
		t.Error("other field")
	}
}

func TestPlace(t *testing.T) {
	created, set, closed := time.Unix(1, 0), time.Unix(2, 0), time.Unix(3, 0)
	item := func(state, option, value string) store.WorkItem {
		it := store.WorkItem{Issue: github.Issue{State: state, CreatedAt: created}, OnBoard: true, OptionID: option, Value: value}
		if value != "" {
			it.ValueAt = &set
		}
		if state == "closed" {
			it.ClosedAt = &closed
		}
		return it
	}
	off := func(state string) store.WorkItem {
		it := item(state, "", "")
		it.OnBoard = false
		return it
	}
	extra := mapping()
	extra.NoStatus, extra.NotOnBoard = "triage", "backlog"
	stale := &kube.ProjectWorkflow{NoStatus: "was-removed", NotOnBoard: "was-removed"}
	for name, c := range map[string]struct {
		m                        *kube.ProjectWorkflow
		it                       store.WorkItem
		status, reason, mismatch string
		since                    time.Time
	}{
		"mapped":               {mapping(), item("open", "1", "To triage"), "triage", "", "", set},
		"same name":            {nil, item("open", "2", "backlog"), "backlog", "", "", set},
		"read before a rename": {mapping(), item("open", "3", "In progress"), "working", "", "", set},
		"unmapped":             {mapping(), item("open", "6", "New one"), "", Unmapped, "", set},
		"removed status":       {mapping(), item("open", "7", "QA"), "", Unmapped, "", set},
		"left out":             {mapping(), item("open", "5", "Epics"), "", LeftOut, "", set},
		"left out, closed":     {mapping(), item("closed", "5", "Epics"), "", LeftOut, "", set},
		"no status":            {mapping(), item("open", "", ""), "", NoStatus, "", created},
		"no status, mapped":    {extra, item("open", "", ""), "triage", "", "", created},
		"not on board":         {mapping(), off("open"), "", NotOnBoard, "", created},
		"not on board, mapped": {extra, off("open"), "backlog", "", "", created},
		"stale defaults":       {stale, off("open"), "", NotOnBoard, "", created},
		"done":                 {mapping(), item("closed", "4", "Shipped"), "done", "", "", set},
		"done but open":        {mapping(), item("open", "4", "Shipped"), "done", "", "open", set},
		"closed but working":   {mapping(), item("closed", "3", "Renamed"), "done", "", "closed", closed},
		"closed, unmapped":     {mapping(), item("closed", "6", "New one"), "done", "", "", closed},
		"closed, archived":     {extra, off("closed"), "done", "", "", closed},
	} {
		p := New(Default(), c.m, board).Place(c.it)
		if p.Status != c.status || p.Reason != c.reason || p.Mismatch != c.mismatch || !p.Since.Equal(c.since) {
			t.Errorf("%s: %+v", name, p)
		}
	}
}
