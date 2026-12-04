package store

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

// The issues table was replaced in migration 9: nothing that was cached may be lost.
func TestIssuesSurviveMigration9(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for i, m := range migrations[:8] {
		if _, err := db.Exec(m); err != nil {
			t.Fatalf("migration %d: %v", i+1, err)
		}
	}
	for _, q := range []string{
		`PRAGMA user_version = 8`,
		`INSERT INTO projects (id, name, owner, repo, github, synced_at, created_at, updated_at, uid) VALUES (1, 'a', 'o', 'r', '{}', 0, 0, 0, 'u')`,
		`INSERT INTO milestones (project_id, number, title, state, open_issues, closed_issues, html_url, updated_at) VALUES (1, 5, 'v1.0', 'open', 1, 0, 'x', 0)`,
		`INSERT INTO issues (project_id, number, is_pr, title, state, milestone, html_url, created_at, updated_at, base_ref, seen_at) VALUES
			(1, 1, 0, 'an issue', 'open', 5, 'u1', 1, 2, '', 3), (1, 2, 1, 'a pull request', 'closed', NULL, 'u2', 1, 2, 'main', 3)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got string
	rows, _ := s.db.Query(`SELECT number, is_pr, title, milestone_title, base_ref, seen_at FROM issues ORDER BY number`)
	for rows.Next() {
		var n, pr, seen int
		var title, ms, base string
		rows.Scan(&n, &pr, &title, &ms, &base, &seen)
		got += fmt.Sprintf("%d %d %s %s %s %d; ", n, pr, title, ms, base, seen)
	}
	rows.Close()
	if got != "1 0 an issue v1.0  3; 2 1 a pull request  main 3; " {
		t.Error(got)
	}
	p, err := s.GetProject(ctx, 1)
	if err != nil || p.IssueRepo != "" || len(p.IssueLabels) != 0 || p.Summary.OpenIssues != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	// an issue and a pull request with the same number can now both be kept
	if _, err := s.db.Exec(`INSERT INTO issues (project_id, number, is_pr, title, state, html_url, created_at, updated_at) VALUES (1, 1, 1, 'pr', 'open', 'u', 1, 1)`); err != nil {
		t.Fatal(err)
	}
}
