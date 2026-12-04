package github

import "testing"

func TestParseRepoURL(t *testing.T) {
	ok := map[string][2]string{
		"https://github.com/rancher/dashboard":                   {"rancher", "dashboard"},
		"https://github.com/rancher/dashboard/":                  {"rancher", "dashboard"},
		"https://github.com/rancher/dashboard.git":               {"rancher", "dashboard"},
		"https://github.com/rancher/dashboard/tree/master/shell": {"rancher", "dashboard"},
		"https://www.github.com/rancher/dashboard":               {"rancher", "dashboard"},
		"github.com/rancher/dashboard":                           {"rancher", "dashboard"},
		"git@github.com:rancher/dashboard.git":                   {"rancher", "dashboard"},
		"rancher/dashboard":                                      {"rancher", "dashboard"},
		"  rancher/ui-plugin-examples  ":                         {"rancher", "ui-plugin-examples"},
	}
	for in, want := range ok {
		o, r, err := ParseRepoURL(in)
		if err != nil || o != want[0] || r != want[1] {
			t.Errorf("%q: got %q/%q err=%v, want %q/%q", in, o, r, err, want[0], want[1])
		}
	}

	bad := []string{"", "rancher", "https://gitlab.com/a/b", "https://github.com/rancher", "a b/c", "https://github.com/a/<x>"}
	for _, in := range bad {
		if _, _, err := ParseRepoURL(in); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}

func TestParseBoardURL(t *testing.T) {
	ok := map[string]BoardRef{
		"https://github.com/orgs/rancher/projects/12":             {"organization", "rancher", 12},
		"https://github.com/orgs/rancher/projects/12/views/3?q=x": {"organization", "rancher", 12},
		"https://github.com/users/nwmac/projects/1":               {"user", "nwmac", 1},
	}
	for in, want := range ok {
		if got, ok := ParseBoardURL(in); !ok || got != want {
			t.Errorf("%q: got %+v ok=%v", in, got, ok)
		}
	}
	for _, in := range []string{"", "https://jira.example.com/board/1", "https://github.com/rancher/dashboard/projects/1", "https://github.com/orgs/rancher/projects/x"} {
		if _, ok := ParseBoardURL(in); ok {
			t.Errorf("%q: expected not a GitHub board", in)
		}
	}
}
