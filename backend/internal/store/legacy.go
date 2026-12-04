package store

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Projects, release plans and release dates used to live in this database. Until they are
// imported as custom resources (make import), they are kept and can be exported.

type LegacyProject struct {
	ID                          int64
	Slug                        string
	Name, Owner, Repo, BoardURL string
	PlanSlug                    string
	Dates                       map[string]string // milestone title -> YYYY-MM-DD
}

type LegacyPlan struct {
	ID                         int64
	Slug                       string
	Name, Description, Mode    string
	Feature, Bug, Code, Freeze int64
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugs makes resource names that are unique within one export.
type slugs map[string]bool

func (u slugs) get(s, fallback string) string {
	base := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(base) > 50 {
		base = strings.Trim(base[:50], "-")
	}
	if base == "" {
		base = fallback
	}
	name := base
	for i := 2; u[name]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	u[name] = true
	return name
}

func (s *Store) Legacy(ctx context.Context) ([]LegacyProject, []LegacyPlan, error) {
	plans, planSlug, used := []LegacyPlan{}, map[int64]string{}, slugs{}
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, description, mode, feature_complete_days, bug_complete_days,
		code_complete_days, code_freeze_days FROM release_plans ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var p LegacyPlan
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Mode, &p.Feature, &p.Bug, &p.Code, &p.Freeze); err != nil {
			rows.Close()
			return nil, nil, err
		}
		p.Slug = used.get(p.Name, "plan")
		planSlug[p.ID] = p.Slug
		plans = append(plans, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	projects, used := []LegacyProject{}, slugs{}
	rows, err = s.db.QueryContext(ctx, `SELECT id, name, owner, repo, board_url, release_plan_id FROM projects WHERE uid = '' ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var p LegacyProject
		var plan sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Name, &p.Owner, &p.Repo, &p.BoardURL, &plan); err != nil {
			rows.Close()
			return nil, nil, err
		}
		p.Slug, p.PlanSlug, p.Dates = used.get(p.Repo, "project"), planSlug[plan.Int64], map[string]string{}
		projects = append(projects, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	for _, p := range projects {
		rows, err := s.db.QueryContext(ctx, `SELECT m.title, rd.date FROM release_dates rd
			JOIN milestones m ON m.project_id = rd.project_id AND m.number = rd.number WHERE rd.project_id = ?`, p.ID)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var title string
			var date int64
			if err := rows.Scan(&title, &date); err != nil {
				rows.Close()
				return nil, nil, err
			}
			p.Dates[title] = fromMS(date).Format(time.DateOnly)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
	}
	return projects, plans, nil
}

// ForgetImportedPlans drops old plans that now exist as resources. Not while projects are
// still waiting for import, as their export refers to the plans.
func (s *Store) ForgetImportedPlans(ctx context.Context, names []string) error {
	projects, plans, err := s.Legacy(ctx)
	if err != nil || len(projects) > 0 {
		return err
	}
	exists := map[string]bool{}
	for _, n := range names {
		exists[n] = true
	}
	// Slugs are numbered in order, so only forget plans once all of them have arrived.
	for _, p := range plans {
		if !exists[p.Slug] {
			return nil
		}
	}
	if len(plans) > 0 {
		_, err = s.db.ExecContext(ctx, `DELETE FROM release_plans`)
	}
	return err
}
