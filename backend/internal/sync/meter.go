package sync

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"workbench/backend/internal/github"
)

// meter counts and times the calls to GitHub of one sync, to tell a slow GitHub from a slow
// network and a slow database. Every request is logged at debug level.
type meter struct {
	GitHub
	log *slog.Logger
	usage
	remaining string // of the rate limit, after the latest request
}

type usage struct {
	requests int
	bytes    int
	wait     time.Duration // until GitHub began to answer
	download time.Duration // of the answers
}

func (u usage) minus(v usage) usage {
	return usage{u.requests - v.requests, u.bytes - v.bytes, u.wait - v.wait, u.download - v.download}
}

// attrs describes work that took this long; what was not spent on GitHub is ours: decoding
// and saving, or waiting for the database.
func (u usage) attrs(took time.Duration) []any {
	return []any{"took", short(took), "requests", u.requests, "githubWait", short(u.wait), "download", short(u.download),
		"local", short(max(0, took-u.wait-u.download)), "kB", u.bytes / 1024}
}

// short is a string because JSON logs would show a Duration as nanoseconds.
func short(d time.Duration) string {
	if d >= 10*time.Second {
		return d.Round(100 * time.Millisecond).String()
	}
	return d.Round(time.Millisecond).String()
}

func (m *meter) count(what string, started time.Time, page *github.Page, err error) {
	took := time.Since(started)
	m.requests++
	if err != nil {
		m.wait += took
		m.log.Warn("github request failed", "request", what, "took", short(took), "err", err)
		return
	}
	if page == nil { // board queries: waiting and download are not told apart
		m.wait += took
		m.log.Debug("github request", "request", what, "took", short(took))
		return
	}
	m.wait += took - page.Download
	m.download += page.Download
	m.bytes += len(page.Body)
	if page.Remaining != "" {
		m.remaining = page.Remaining
	}
	m.log.Debug("github request", "request", what, "wait", short(took-page.Download), "download", short(page.Download),
		"kB", len(page.Body)/1024, "notModified", page.NotModified, "rateLeft", page.Remaining)
}

func (m *meter) GetPage(ctx context.Context, pathOrURL, etag string) (*github.Page, error) {
	started := time.Now()
	page, err := m.GitHub.GetPage(ctx, pathOrURL, etag)
	what := pathOrURL
	if i := strings.Index(what, "://"); i >= 0 { // without the host
		if j := strings.Index(what[i+3:], "/"); j >= 0 {
			what = what[i+3+j:]
		}
	}
	m.count(what, started, page, err)
	return page, err
}

func (m *meter) FetchPulls(ctx context.Context, owner, repo string, order github.PullOrder, cursor string) ([]github.Pull, *github.Page, error) {
	started := time.Now()
	pulls, page, err := m.GitHub.FetchPulls(ctx, owner, repo, order, cursor)
	m.count("pull requests after "+cursor, started, page, err)
	return pulls, page, err
}

func (m *meter) FetchBoardIndex(ctx context.Context, ref github.BoardRef, onPage func(listed, of int)) (*github.Board, []github.BoardIndexItem, error) {
	started := time.Now()
	b, items, err := m.GitHub.FetchBoardIndex(ctx, ref, func(listed, of int) {
		m.count("board index", started, nil, nil) // one request of several
		onPage(listed, of)
		started = time.Now()
	})
	if err != nil {
		m.count("board index", started, nil, err)
	}
	return b, items, err
}

func (m *meter) FetchBoardItems(ctx context.Context, b *github.Board, ids []string) ([]github.BoardItem, error) {
	started := time.Now()
	items, err := m.GitHub.FetchBoardItems(ctx, b, ids)
	m.count("board items", started, nil, err)
	return items, err
}

// progress logs how a long list is getting on, every ProgressEvery.
type progress struct {
	m              *meter
	what           string
	last           time.Time
	before         usage
	items, at, pos int
	end            int
}

// add is called after each page: n items were saved, the last of them being number pos.
func (p *progress) add(n, pos int) {
	p.items += n
	p.pos = max(p.pos, pos)
	d := time.Since(p.last)
	if d < ProgressEvery {
		return
	}
	a := append([]any{"reading", p.what, "number", p.pos, "of", p.end, "perSecond", int(float64(p.items) / d.Seconds())}, p.m.usage.minus(p.before).attrs(d)...)
	if done := p.pos - p.at; done > 0 && p.end > p.pos {
		a = append(a, "left", short((d * time.Duration(p.end-p.pos) / time.Duration(done)).Round(time.Second)))
	}
	p.m.log.Info("sync progress", append(a, "rateLeft", p.m.remaining)...)
	p.last, p.before, p.items, p.at = time.Now(), p.m.usage, 0, p.pos
}

// ProgressEvery is how often a long read reports its progress.
var ProgressEvery = 10 * time.Second
