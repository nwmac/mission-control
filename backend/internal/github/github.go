// Package github talks to the GitHub REST and GraphQL APIs. Calls are made
// server-side so the browser never talks to GitHub and tokens never leave the
// backend.
package github

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidURL    = errors.New("not a GitHub repository URL")
	ErrNotFound      = errors.New("repository not found, or the token has no access to it")
	ErrRateLimited   = errors.New("GitHub rate limit reached; try again later")
	ErrBadToken      = errors.New("GitHub does not accept the token (it may have expired or been revoked)")
	ErrTokenRequired = errors.New("the token needs the read:project scope (or, if fine-grained, read access to Projects) to read project boards")
)

// Repo is the subset of repository data shown on a project card.
type Repo struct {
	FullName      string    `json:"fullName"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	HTMLURL       string    `json:"htmlUrl"`
	Homepage      string    `json:"homepage"`
	Language      string    `json:"language"`
	Topics        []string  `json:"topics"`
	Stars         int       `json:"stars"`
	Forks         int       `json:"forks"`
	OpenIssues    int       `json:"openIssues"` // GitHub counts open PRs here too
	DefaultBranch string    `json:"defaultBranch"`
	Archived      bool      `json:"archived"`
	Private       bool      `json:"private"`
	PushedAt      time.Time `json:"pushedAt"`
	LatestRelease *Release  `json:"latestRelease,omitempty"`
	// AvatarURL is the picture of its owner, as GitHub shows it next to the repository
	AvatarURL string `json:"avatarUrl,omitempty"`
}

type Release struct {
	Tag         string    `json:"tag"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	PublishedAt time.Time `json:"publishedAt"`
}

var namePart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ParseRepoURL accepts https://github.com/owner/repo[.git][/anything],
// github.com/owner/repo, git@github.com:owner/repo.git or owner/repo.
func ParseRepoURL(raw string) (owner, repo string, err error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "git@github.com:")
	if !strings.Contains(s, "://") && strings.HasPrefix(s, "github.com/") {
		s = "https://" + s
	}
	path := s
	if strings.Contains(s, "://") {
		u, perr := url.Parse(s)
		if perr != nil || !strings.EqualFold(strings.TrimPrefix(u.Hostname(), "www."), "github.com") {
			return "", "", ErrInvalidURL
		}
		path = u.Path
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		return "", "", ErrInvalidURL
	}
	owner, repo = parts[0], strings.TrimSuffix(parts[1], ".git")
	if !namePart.MatchString(owner) || !namePart.MatchString(repo) {
		return "", "", ErrInvalidURL
	}
	return owner, repo, nil
}

// BoardRef identifies a GitHub Projects (v2) board.
type BoardRef struct {
	OwnerType string // "organization" or "user"
	Owner     string
	Number    int
}

var boardPath = regexp.MustCompile(`^/(orgs|users)/([A-Za-z0-9_.-]+)/projects/([0-9]+)(/.*)?$`)

// ParseBoardURL recognises https://github.com/orgs/<org>/projects/<n>[/views/..]
// and https://github.com/users/<user>/projects/<n>. ok is false for any other
// URL (Jira, Trello, ...), which is still a valid board link but not cached.
func ParseBoardURL(raw string) (ref BoardRef, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(strings.TrimPrefix(u.Hostname(), "www."), "github.com") {
		return BoardRef{}, false
	}
	m := boardPath.FindStringSubmatch(u.Path)
	if m == nil {
		return BoardRef{}, false
	}
	n, err := strconv.Atoi(m[3])
	if err != nil || n <= 0 {
		return BoardRef{}, false
	}
	ownerType := "organization"
	if m[1] == "users" {
		ownerType = "user"
	}
	return BoardRef{OwnerType: ownerType, Owner: m[2], Number: n}, true
}

type Client struct {
	BaseURL string // https://api.github.com, or a GitHub Enterprise API URL
	Token   string
	HTTP    *http.Client
}

func New(baseURL, token string) *Client {
	if baseURL == "" {
		baseURL = "https://api.github.com"
	}
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// Account is what GitHub says about a token.
type Account struct {
	Login  string
	Scopes string // "" for fine-grained tokens, which have none
}

// Account checks that the token works. Tokens that do not belong to a user have no login.
func (c *Client) Account(ctx context.Context) (Account, error) {
	var a Account
	for _, path := range []string{"/user", "/rate_limit"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
		if err != nil {
			return a, err
		}
		c.headers(req)
		res, err := c.HTTP.Do(req)
		if err != nil {
			return a, fmt.Errorf("calling GitHub: %w", err)
		}
		var user struct {
			Login string `json:"login"`
		}
		err = json.NewDecoder(res.Body).Decode(&user)
		res.Body.Close()
		if path == "/user" && res.StatusCode == http.StatusForbidden {
			continue // works, but not a user's
		}
		if e := statusError(res); e != nil {
			return a, e
		}
		a.Login, a.Scopes = user.Login, res.Header.Get("X-OAuth-Scopes")
		return a, err
	}
	return a, nil
}

// ---- Low-level REST ---------------------------------------------------------

// Page is one REST response, possibly "not modified".
type Page struct {
	NotModified bool
	ETag        string
	Next        string // absolute URL of the next page, "" if last
	Body        []byte

	Download  time.Duration // how long reading the body took
	Remaining string        // requests left in the rate limit
}

// GetPage performs a GET. pathOrURL is an API path ("/repos/a/b") or an
// absolute next-page URL. If etag is set, a 304 returns Page{NotModified:true}
// (304s do not count against the GitHub rate limit).
func (c *Client) GetPage(ctx context.Context, pathOrURL, etag string) (*Page, error) {
	u := pathOrURL
	if !strings.HasPrefix(u, "http") {
		u = c.BaseURL + pathOrURL
	} else if !strings.HasPrefix(u, c.BaseURL+"/") {
		return nil, errors.New("refusing to send the token to another host") // a page link is not from this API
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.headers(req)
	req.Header.Set("Accept", "application/vnd.github+json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling GitHub: %w", err)
	}
	defer res.Body.Close()

	if err := statusError(res); err != nil {
		return nil, err
	}
	p := &Page{ETag: res.Header.Get("ETag"), Next: nextLink(res.Header.Get("Link")), Remaining: res.Header.Get("X-RateLimit-Remaining")}
	if res.StatusCode == http.StatusNotModified {
		p.NotModified = true
		return p, nil
	}
	began := time.Now()
	p.Body, err = io.ReadAll(res.Body)
	p.Download = time.Since(began)
	return p, err
}

func (c *Client) headers(req *http.Request) {
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "workbench-backend")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

func statusError(res *http.Response) error {
	switch {
	case res.StatusCode == http.StatusNotModified:
		return nil
	case res.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case res.StatusCode == http.StatusUnauthorized:
		return ErrBadToken
	case res.StatusCode == http.StatusForbidden && res.Header.Get("X-GitHub-SSO") != "":
		return errors.New("the token must be authorised for the organisation's single sign-on (on GitHub, under the token's Configure SSO)")
	case res.StatusCode == http.StatusTooManyRequests, res.Header.Get("Retry-After") != "" && res.StatusCode == http.StatusForbidden,
		res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0":
		return ErrRateLimited
	case res.StatusCode >= 300:
		return fmt.Errorf("GitHub returned %s", res.Status)
	}
	return nil
}

var linkNext = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

func nextLink(h string) string {
	if m := linkNext.FindStringSubmatch(h); m != nil {
		return m[1]
	}
	return ""
}

// ---- Repository -------------------------------------------------------------

type rawRepo struct {
	FullName      string    `json:"full_name"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	HTMLURL       string    `json:"html_url"`
	Homepage      string    `json:"homepage"`
	Language      string    `json:"language"`
	Topics        []string  `json:"topics"`
	Stars         int       `json:"stargazers_count"`
	Forks         int       `json:"forks_count"`
	OpenIssues    int       `json:"open_issues_count"`
	DefaultBranch string    `json:"default_branch"`
	Archived      bool      `json:"archived"`
	Private       bool      `json:"private"`
	PushedAt      time.Time `json:"pushed_at"`
	Owner         struct {
		AvatarURL string `json:"avatar_url"`
	} `json:"owner"`
}

// FetchRepo returns repository details plus the latest release, if any.
func (c *Client) FetchRepo(ctx context.Context, owner, repo string) (*Repo, error) {
	p, err := c.GetPage(ctx, fmt.Sprintf("/repos/%s/%s", owner, repo), "")
	if err != nil {
		return nil, err
	}
	r, err := DecodeRepo(p.Body)
	if err != nil {
		return nil, err
	}
	rel, err := c.LatestRelease(ctx, owner, repo)
	if err != nil {
		return nil, err
	}
	r.LatestRelease = rel
	return r, nil
}

// DecodeRepo converts a /repos/{owner}/{repo} body.
func DecodeRepo(body []byte) (*Repo, error) {
	var raw rawRepo
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	r := &Repo{
		FullName: raw.FullName, Name: raw.Name, Description: raw.Description,
		HTMLURL: raw.HTMLURL, Homepage: raw.Homepage, Language: raw.Language,
		Topics: raw.Topics, Stars: raw.Stars, Forks: raw.Forks, OpenIssues: raw.OpenIssues,
		DefaultBranch: raw.DefaultBranch, Archived: raw.Archived, Private: raw.Private,
		PushedAt: raw.PushedAt, AvatarURL: raw.Owner.AvatarURL,
	}
	if r.Topics == nil {
		r.Topics = []string{}
	}
	return r, nil
}

// LatestRelease returns nil when the repository has no releases.
func (c *Client) LatestRelease(ctx context.Context, owner, repo string) (*Release, error) {
	p, err := c.GetPage(ctx, fmt.Sprintf("/repos/%s/%s/releases/latest", owner, repo), "")
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rel struct {
		TagName     string    `json:"tag_name"`
		Name        string    `json:"name"`
		HTMLURL     string    `json:"html_url"`
		PublishedAt time.Time `json:"published_at"`
	}
	if err := json.Unmarshal(p.Body, &rel); err != nil {
		return nil, err
	}
	return &Release{Tag: rel.TagName, Name: rel.Name, URL: rel.HTMLURL, PublishedAt: rel.PublishedAt}, nil
}

// ---- Issues, labels, milestones ---------------------------------------------

type Issue struct {
	Number          int        `json:"number"`
	IsPR            bool       `json:"isPr"`
	Title           string     `json:"title"`
	State           string     `json:"state"`
	StateReason     string     `json:"stateReason,omitempty"`
	Author          string     `json:"author"`
	Assignees       []string   `json:"assignees"`
	Labels          []string   `json:"labels"`
	MilestoneNumber int        `json:"milestoneNumber,omitempty"`
	MilestoneTitle  string     `json:"milestoneTitle,omitempty"`
	Comments        int        `json:"comments"`
	HTMLURL         string     `json:"htmlUrl"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	ClosedAt        *time.Time `json:"closedAt,omitempty"`
	MergedAt        *time.Time `json:"mergedAt,omitempty"`
	ClosedBy        string     `json:"closedBy,omitempty"`
	Bot             bool       `json:"bot,omitempty"`
}

var botLogin = regexp.MustCompile(`(?i)(\[bot\]$|^dependabot|^renovate|^github-actions|^rancher-bot|^rancherbot)`)

// DecodeIssues converts a /repos/{o}/{r}/issues page.
func DecodeIssues(body []byte) ([]Issue, error) {
	var raw []struct {
		Number      int        `json:"number"`
		Title       string     `json:"title"`
		State       string     `json:"state"`
		StateReason string     `json:"state_reason"`
		HTMLURL     string     `json:"html_url"`
		Comments    int        `json:"comments"`
		CreatedAt   time.Time  `json:"created_at"`
		UpdatedAt   time.Time  `json:"updated_at"`
		ClosedAt    *time.Time `json:"closed_at"`
		User        struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"user"`
		ClosedBy *struct {
			Login string `json:"login"`
		} `json:"closed_by"`
		Assignees []struct {
			Login string `json:"login"`
		} `json:"assignees"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
		Milestone *struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
		} `json:"milestone"`
		PullRequest *struct {
			MergedAt *time.Time `json:"merged_at"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]Issue, 0, len(raw))
	for _, r := range raw {
		is := Issue{
			Number: r.Number, IsPR: r.PullRequest != nil, Title: r.Title, State: r.State,
			StateReason: r.StateReason, Author: r.User.Login, Comments: r.Comments,
			HTMLURL: r.HTMLURL, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ClosedAt: r.ClosedAt,
			Assignees: []string{}, Labels: []string{},
		}
		for _, a := range r.Assignees {
			is.Assignees = append(is.Assignees, a.Login)
		}
		for _, l := range r.Labels {
			is.Labels = append(is.Labels, l.Name)
		}
		is.Bot = r.User.Type == "Bot" || botLogin.MatchString(r.User.Login)
		if r.ClosedBy != nil {
			is.ClosedBy = r.ClosedBy.Login
		}
		if r.PullRequest != nil {
			is.MergedAt = r.PullRequest.MergedAt
		}
		if r.Milestone != nil {
			is.MilestoneNumber, is.MilestoneTitle = r.Milestone.Number, r.Milestone.Title
		}
		out = append(out, is)
	}
	return out, nil
}

// Pull is what the issue list does not say about a pull request.
type Pull struct {
	Number    int
	Base      string
	UpdatedAt time.Time
}

//go:embed pulls.graphql
var pullsQuery string

// PullOrder is an order to list pull requests in.
type PullOrder struct {
	Field     string `json:"field"`
	Direction string `json:"direction"`
}

var (
	OldestFirst          = PullOrder{"CREATED_AT", "ASC"}
	RecentlyUpdatedFirst = PullOrder{"UPDATED_AT", "DESC"}
)

// FetchPulls reads a page of pull requests; Page.Next is the cursor of the next one. It uses
// GraphQL because the REST list cannot leave anything out, and is 2 MB a page instead of 7 kB.
func (c *Client) FetchPulls(ctx context.Context, owner, repo string, order PullOrder, cursor string) ([]Pull, *Page, error) {
	vars := map[string]any{"owner": owner, "name": repo, "order": order}
	if cursor != "" {
		vars["cursor"] = cursor
	}
	var data struct {
		Repository *struct {
			PullRequests struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []struct {
					Number      int       `json:"number"`
					BaseRefName string    `json:"baseRefName"`
					UpdatedAt   time.Time `json:"updatedAt"`
				} `json:"nodes"`
			} `json:"pullRequests"`
		} `json:"repository"`
	}
	page, err := c.graphql(ctx, pullsQuery, vars, &data)
	if errors.Is(err, ErrTokenRequired) {
		err = errors.New("the token may not read pull requests")
	}
	if err != nil {
		return nil, nil, err
	}
	if data.Repository == nil {
		return nil, nil, ErrNotFound
	}
	prs := data.Repository.PullRequests
	if prs.PageInfo.HasNextPage {
		page.Next = prs.PageInfo.EndCursor
	}
	out := make([]Pull, 0, len(prs.Nodes))
	for _, n := range prs.Nodes {
		out = append(out, Pull{Number: n.Number, Base: n.BaseRefName, UpdatedAt: n.UpdatedAt})
	}
	return out, page, nil
}

// DecodeReleases converts a /repos/{o}/{r}/releases page, without drafts.
func DecodeReleases(body []byte) ([]Release, error) {
	var raw []struct {
		TagName     string     `json:"tag_name"`
		Name        string     `json:"name"`
		HTMLURL     string     `json:"html_url"`
		Draft       bool       `json:"draft"`
		PublishedAt *time.Time `json:"published_at"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := []Release{}
	for _, r := range raw {
		if !r.Draft && r.PublishedAt != nil {
			out = append(out, Release{Tag: r.TagName, Name: r.Name, URL: r.HTMLURL, PublishedAt: *r.PublishedAt})
		}
	}
	return out, nil
}

type Label struct {
	Name        string `json:"name"`
	Color       string `json:"color"` // hex without '#', e.g. "d73a4a"
	Description string `json:"description"`
}

func DecodeLabels(body []byte) ([]Label, error) {
	var out []Label
	return out, json.Unmarshal(body, &out)
}

// Milestone: GitHub milestones have no colour of their own.
type Milestone struct {
	Number       int        `json:"number"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	State        string     `json:"state"`
	DueOn        *time.Time `json:"dueOn,omitempty"` // effective release date, see DueSource
	OpenIssues   int        `json:"openIssues"`
	ClosedIssues int        `json:"closedIssues"`
	HTMLURL      string     `json:"htmlUrl"`
	UpdatedAt    time.Time  `json:"updatedAt"`
	ClosedAt     *time.Time `json:"closedAt,omitempty"`
	DueSource    string     `json:"dueSource,omitempty"` // "github" or "workbench" (date set by the user)
	// Steps are the key dates before the release that were set for it: featureComplete,
	// bugComplete, codeComplete, codeFreeze
	Steps map[string]time.Time `json:"steps,omitempty"`
	// GitHubDueOn is the due date on GitHub, also when DueOn was set in Mission Control
	GitHubDueOn *time.Time `json:"githubDueOn,omitempty"`
}

func DecodeMilestones(body []byte) ([]Milestone, error) {
	var raw []struct {
		Number       int        `json:"number"`
		Title        string     `json:"title"`
		Description  string     `json:"description"`
		State        string     `json:"state"`
		DueOn        *time.Time `json:"due_on"`
		OpenIssues   int        `json:"open_issues"`
		ClosedIssues int        `json:"closed_issues"`
		HTMLURL      string     `json:"html_url"`
		UpdatedAt    time.Time  `json:"updated_at"`
		ClosedAt     *time.Time `json:"closed_at"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]Milestone, 0, len(raw))
	for _, r := range raw {
		out = append(out, Milestone{
			Number: r.Number, Title: r.Title, Description: r.Description, State: r.State, DueOn: r.DueOn,
			OpenIssues: r.OpenIssues, ClosedIssues: r.ClosedIssues, HTMLURL: r.HTMLURL,
			UpdatedAt: r.UpdatedAt, ClosedAt: r.ClosedAt,
		})
	}
	return out, nil
}

// ---- Project boards (GraphQL) -----------------------------------------------

//go:embed board.graphql
var boardQuery string

type Board struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	URL       string       `json:"url"`
	Closed    bool         `json:"closed"`
	UpdatedAt time.Time    `json:"updatedAt"`
	Fields    []BoardField `json:"fields"`
}

type BoardField struct {
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	DataType   string        `json:"dataType"`
	Options    []BoardOption `json:"options,omitempty"`    // single select, with colours
	Iterations []Iteration   `json:"iterations,omitempty"` // iteration fields
}

type BoardOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Color       string `json:"color"` // GitHub enum: GRAY, BLUE, GREEN, YELLOW, ORANGE, RED, PINK, PURPLE
	Description string `json:"description,omitempty"`
}

type Iteration struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	StartDate string `json:"startDate"`
	Duration  int    `json:"duration"`
}

type BoardItem struct {
	ID          string                `json:"id"`
	Type        string                `json:"type"` // ISSUE, PULL_REQUEST, DRAFT_ISSUE, REDACTED
	ContentType string                `json:"contentType,omitempty"`
	Number      int                   `json:"number,omitempty"`
	Repo        string                `json:"repo,omitempty"`
	Title       string                `json:"title"`
	URL         string                `json:"url,omitempty"`
	State       string                `json:"state,omitempty"`
	Archived    bool                  `json:"archived"`
	UpdatedAt   time.Time             `json:"updatedAt"`
	Version     string                `json:"-"` // see BoardIndexItem
	Fields      map[string]FieldValue `json:"fields"`
}

// FieldValue holds one field of a board item. Colour is set for single-select
// values (copied from the field option).
type FieldValue struct {
	Value  string `json:"value"`
	Color  string `json:"color,omitempty"`
	Option string `json:"optionId,omitempty"`
	// UpdatedAt is when a single-select value was set
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

//go:embed boarditems.graphql
var boardItemsQuery string

// BoardIndexItem identifies a version of a board item.
type BoardIndexItem struct{ ID, Version string }

// FetchBoardIndex reads a board, its fields, and which items it has in which version.
// onPage, if set, is called after each request with how many of the items have been listed.
func (c *Client) FetchBoardIndex(ctx context.Context, ref BoardRef, onPage func(listed, of int)) (*Board, []BoardIndexItem, error) {
	// Same query for orgs and users; alias the owner so the response shape is fixed.
	query := strings.Replace(boardQuery, "organization(login: $login)", "owner: "+ref.OwnerType+"(login: $login)", 1)
	var board *Board
	items := []BoardIndexItem{}
	for cursor := ""; ; {
		vars := map[string]any{"login": ref.Owner, "number": ref.Number}
		if cursor != "" {
			vars["cursor"] = cursor
		}
		var data struct {
			Owner *struct {
				Project *rawProject `json:"projectV2"`
			} `json:"owner"`
		}
		if _, err := c.graphql(ctx, query, vars, &data); err != nil {
			return nil, nil, err
		}
		if data.Owner == nil || data.Owner.Project == nil {
			return nil, nil, fmt.Errorf("project board %s/%d not found or not visible to the token", ref.Owner, ref.Number)
		}
		p := data.Owner.Project
		if board == nil {
			board = p.toBoard()
		}
		for _, n := range p.Items.Nodes {
			items = append(items, BoardIndexItem{n.ID, n.version()})
		}
		if onPage != nil {
			onPage(len(items), p.Items.TotalCount)
		}
		if !p.Items.PageInfo.HasNextPage {
			return board, items, nil
		}
		cursor = p.Items.PageInfo.EndCursor
	}
}

// BoardItemsPage is how many items FetchBoardItems takes at once.
const BoardItemsPage = 50

// FetchBoardItems reads items of a board by ID. Items deleted meanwhile are left out.
func (c *Client) FetchBoardItems(ctx context.Context, b *Board, ids []string) ([]BoardItem, error) {
	var data struct {
		Nodes []*rawItem `json:"nodes"`
	}
	if _, err := c.graphql(ctx, boardItemsQuery, map[string]any{"ids": ids}, &data); err != nil {
		return nil, err
	}
	options := b.optionColors()
	items := []BoardItem{}
	for _, n := range data.Nodes {
		if n != nil && n.ID != "" {
			items = append(items, n.toItem(options))
		}
	}
	return items, nil
}

func (b *Board) optionColors() map[string]string {
	m := map[string]string{}
	for _, f := range b.Fields {
		for _, o := range f.Options {
			m[o.ID] = o.Color
		}
	}
	return m
}

type rawProject struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	UpdatedAt time.Time `json:"updatedAt"`
	Closed    bool      `json:"closed"`
	Fields    struct {
		Nodes []struct {
			ID            string        `json:"id"`
			Name          string        `json:"name"`
			DataType      string        `json:"dataType"`
			Options       []BoardOption `json:"options"`
			Configuration *struct {
				Iterations []Iteration `json:"iterations"`
			} `json:"configuration"`
		} `json:"nodes"`
	} `json:"fields"`
	Items struct {
		TotalCount int `json:"totalCount"`
		PageInfo   struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
		Nodes []rawItem `json:"nodes"`
	} `json:"items"`
}

func (p *rawProject) toBoard() *Board {
	b := &Board{ID: p.ID, Title: p.Title, URL: p.URL, Closed: p.Closed, UpdatedAt: p.UpdatedAt, Fields: []BoardField{}}
	for _, f := range p.Fields.Nodes {
		if f.Name == "" {
			continue
		}
		bf := BoardField{ID: f.ID, Name: f.Name, DataType: f.DataType, Options: f.Options}
		if f.Configuration != nil {
			bf.Iterations = f.Configuration.Iterations
		}
		b.Fields = append(b.Fields, bf)
	}
	return b
}

type rawItem struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	UpdatedAt  time.Time `json:"updatedAt"`
	IsArchived bool      `json:"isArchived"`
	Content    *struct {
		Typename   string `json:"__typename"`
		UpdatedAt  string `json:"updatedAt"`
		Number     int    `json:"number"`
		Title      string `json:"title"`
		URL        string `json:"url"`
		State      string `json:"state"`
		Repository *struct {
			NameWithOwner string `json:"nameWithOwner"`
		} `json:"repository"`
	} `json:"content"`
	FieldValues struct {
		Nodes []struct {
			Name      *string    `json:"name"`
			OptionID  string     `json:"optionId"`
			Title     *string    `json:"title"`
			StartDate string     `json:"startDate"`
			Text      *string    `json:"text"`
			Number    *float64   `json:"number"`
			Date      *string    `json:"date"`
			UpdatedAt *time.Time `json:"updatedAt"`
			Field     *struct {
				Name string `json:"name"`
			} `json:"field"`
		} `json:"nodes"`
	} `json:"fieldValues"`
}

// version changes when the item, or the issue it shows, does.
func (n rawItem) version() string {
	v := fmt.Sprintf("%s %t", n.UpdatedAt.UTC().Format(time.RFC3339Nano), n.IsArchived)
	if n.Content != nil {
		v += " " + n.Content.UpdatedAt
	}
	return v
}

func (n rawItem) toItem(optionColors map[string]string) BoardItem {
	it := BoardItem{ID: n.ID, Type: n.Type, Archived: n.IsArchived, UpdatedAt: n.UpdatedAt, Version: n.version(), Fields: map[string]FieldValue{}}
	if c := n.Content; c != nil {
		it.ContentType, it.Number, it.Title, it.URL, it.State = c.Typename, c.Number, c.Title, c.URL, c.State
		if c.Repository != nil {
			it.Repo = c.Repository.NameWithOwner
		}
	}
	for _, v := range n.FieldValues.Nodes {
		if v.Field == nil || v.Field.Name == "" {
			continue
		}
		var fv FieldValue
		switch {
		case v.OptionID != "" && v.Name != nil:
			fv = FieldValue{Value: *v.Name, Option: v.OptionID, Color: optionColors[v.OptionID], UpdatedAt: v.UpdatedAt}
		case v.Title != nil:
			fv = FieldValue{Value: *v.Title}
		case v.Text != nil:
			fv = FieldValue{Value: *v.Text}
		case v.Number != nil:
			fv = FieldValue{Value: strconv.FormatFloat(*v.Number, 'f', -1, 64)}
		case v.Date != nil:
			fv = FieldValue{Value: *v.Date}
		default:
			continue
		}
		it.Fields[v.Field.Name] = fv
	}
	return it
}

func (c *Client) graphql(ctx context.Context, query string, vars map[string]any, out any) (*Page, error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return nil, err
	}
	endpoint := c.BaseURL + "/graphql"
	if strings.HasSuffix(c.BaseURL, "/api/v3") { // GitHub Enterprise
		endpoint = strings.TrimSuffix(c.BaseURL, "/v3") + "/graphql"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	c.headers(req)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling GitHub: %w", err)
	}
	defer res.Body.Close()
	if err := statusError(res); err != nil {
		return nil, err
	}

	page := &Page{Remaining: res.Header.Get("X-RateLimit-Remaining")}
	began := time.Now()
	if page.Body, err = io.ReadAll(res.Body); err != nil {
		return nil, err
	}
	page.Download = time.Since(began)

	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
			Path    []any  `json:"path"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(page.Body, &env); err != nil {
		return nil, err
	}
	for len(env.Errors) > 0 && env.Errors[0].Type == "NOT_FOUND" && len(env.Errors[0].Path) == 2 && env.Errors[0].Path[0] == "nodes" {
		env.Errors = env.Errors[1:] // deleted between two queries: the node is null
	}
	if len(env.Errors) > 0 {
		switch env.Errors[0].Type {
		case "INSUFFICIENT_SCOPES":
			return nil, ErrTokenRequired
		case "RATE_LIMITED":
			return nil, ErrRateLimited
		}
		return nil, fmt.Errorf("GitHub GraphQL: %s", env.Errors[0].Message)
	}
	return page, json.Unmarshal(env.Data, out)
}
