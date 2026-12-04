package api

import (
	"regexp"
	"strconv"
	"strings"

	"workbench/backend/internal/github"
)

// The same rules as parseVersion and highestFirst in the UI's utils/releases.ts.
var (
	vVersion   = regexp.MustCompile(`(?i)(?:^|[^\w.])v(\d+)(?:\.(\d+))?(?:\.(\d+))?`)
	dotVersion = regexp.MustCompile(`(?:^|[^\w.])(\d+)\.(\d+)(?:\.(\d+))?`)
	notAfterV  = regexp.MustCompile(`^[\w.]*\d{4}`)
	notAfter   = regexp.MustCompile(`^[.\d]`)
	preRelease = regexp.MustCompile(`\d-([\w.-]+)`)
	chunks     = regexp.MustCompile(`\d+|\D+`)
)

// parseVersion finds the version in a milestone's title. It needs a "v" or a dot, so that
// "Sprint 12" and "Q3 2027" are not versions.
func parseVersion(title string) (v [3]int, ok bool) {
	for _, r := range []struct{ re, not *regexp.Regexp }{{vVersion, notAfterV}, {dotVersion, notAfter}} {
		for _, m := range r.re.FindAllStringSubmatchIndex(title, -1) {
			if r.not.MatchString(title[m[1]:]) {
				continue
			}
			for i := range v {
				if at := m[2+2*i]; at >= 0 {
					v[i], _ = strconv.Atoi(title[at:m[3+2*i]])
				}
			}
			return v, true
		}
	}
	return v, false
}

// higherVersion reports whether a comes before b: the highest version first, pre-releases
// below their release, titles without a version last.
func higherVersion(a, b github.Milestone) bool {
	x, okA := parseVersion(a.Title)
	y, okB := parseVersion(b.Title)
	if okA != okB {
		return okA
	}
	if okA {
		for i := range x {
			if x[i] != y[i] {
				return x[i] > y[i]
			}
		}
		p, q := preOf(a.Title), preOf(b.Title)
		if (p == "") != (q == "") {
			return p == ""
		}
		if c := compareNatural(p, q); c != 0 {
			return c > 0
		}
	}
	return a.Number < b.Number
}

func preOf(title string) string {
	if m := preRelease.FindStringSubmatch(title); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// compareNatural compares numbers within text by value: rc2 < rc10.
func compareNatural(a, b string) int {
	x, y := chunks.FindAllString(a, -1), chunks.FindAllString(b, -1)
	for i := 0; i < len(x) && i < len(y); i++ {
		m, errM := strconv.Atoi(x[i])
		n, errN := strconv.Atoi(y[i])
		if errM == nil && errN == nil {
			if m != n {
				return m - n
			}
		} else if c := strings.Compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return len(x) - len(y)
}
