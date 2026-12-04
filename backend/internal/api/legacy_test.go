package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
)

// A database written by the previous version (schema 3) must survive the upgrade, export
// as manifests, and hand its cache over to the imported resources.
func TestImportFromOldDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	schema, err := os.ReadFile("testdata/schema3.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	db.Close()

	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	h := harnessWith(t, st)
	h.settle() // no resources exist: the old rows must not be purged

	var version struct{ LegacyPending int }
	h.do("GET", "/version", &version)
	if version.LegacyPending != 3 {
		t.Fatalf("pending: %d", version.LegacyPending)
	}
	var list struct {
		Items []struct {
			Kind     string
			Metadata struct {
				Name        string
				Annotations map[string]string
			}
			Spec json.RawMessage
		}
	}
	h.cat.err = kube.ErrNotReady // export has to work without access to the cluster
	h.do("GET", "/legacy", &list)
	h.cat.err = nil
	if len(list.Items) != 3 || list.Items[0].Kind != "ReleasePlan" || list.Items[0].Metadata.Name != "minor-release" {
		t.Fatalf("export: %+v", list)
	}
	var spec kube.ProjectSpec
	p := list.Items[2]
	json.Unmarshal(p.Spec, &spec)
	if p.Metadata.Name != "app" || spec.Repository != "acme/app" || spec.DisplayName != "My App" || spec.ReleasePlan != "patch" ||
		spec.BoardURL != "https://jira.example.com/1" || len(spec.ReleaseDates) != 1 || spec.ReleaseDates[0] != (kube.ReleaseDate{Milestone: "v1.0", Date: "2026-12-16"}) {
		t.Fatalf("project: %+v %+v", p.Metadata, spec)
	}

	h.gh.reset()
	spec.GitHubToken = noToken // the old database knows nothing about tokens
	h.apply("app", spec, p.Metadata.Annotations[kube.LegacyIDAnnotation])
	if reqs, _ := h.gh.reset(); len(reqs) != 0 {
		t.Errorf("cache not taken over, refetched: %v", reqs)
	}
	if v := h.project("app"); v.Summary.OpenIssues != 1 || v.Sync.Status != "error" || v.Sync.FinishedAt == nil {
		t.Fatalf("after import: %+v", v)
	}
	h.do("GET", "/version", &version)
	if version.LegacyPending != 2 {
		t.Fatalf("plans must stay until they exist as resources: %d", version.LegacyPending)
	}
	for _, i := range list.Items[:2] {
		pl := kube.ReleasePlan{}
		pl.Name = i.Metadata.Name
		h.cat.plans = append(h.cat.plans, pl)
	}
	h.settle()
	h.do("GET", "/version", &version)
	if version.LegacyPending != 0 {
		t.Fatalf("pending after import: %d", version.LegacyPending)
	}
}
