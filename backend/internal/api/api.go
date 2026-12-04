// Package api wires the HTTP routes.
//
// Auth model: the backend is a ClusterIP Service and is only reached through
// the Kubernetes API service proxy, via Rancher:
//
//	browser -> Rancher (session) -> kube-apiserver (RBAC: services/proxy) -> this pod
//
// So every request that arrives here has already been authenticated by
// Rancher and authorised by Kubernetes RBAC. The backend does not see *who*
// the user is (gate-level auth). If per-user identity is needed later, add it
// behind a middleware here; handlers should not care how auth is done.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
)

// Catalog is the watched copy of the custom resources (*kube.Catalog).
type Catalog interface {
	Ready() error
	Projects() []kube.SoftwareProject
	Project(name string) (kube.SoftwareProject, bool)
	Plans() []kube.ReleasePlan
	Workflow() (kube.DevelopmentWorkflow, bool)
}

// Syncer starts background cache syncs (implemented by *sync.Syncer).
type Syncer interface {
	Start(projectID int64, full bool) bool
}

type Server struct {
	Store   *store.Store
	Catalog Catalog
	Sync    Syncer
	// CheckToken asks GitHub whether a token works.
	CheckToken func(ctx context.Context, token string) (github.Account, error)
	// Changed is called after tokens changed.
	Changed   func()
	Version   string    // release version, e.g. 0.1.0
	Build     string    // build stamp, UTC YYYYMMDD.HHMMSS
	StartedAt time.Time // process start
	PluginDir string    // built extension assets; empty disables /plugin/
	Log       *slog.Logger
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Probes
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Store.Ping(r.Context()); err != nil {
			http.Error(w, "db not ready", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("GET /api/version", s.version)

	// Read-only views of the custom resources joined with the cache. Projects and plans
	// are created and edited through the Kubernetes API.
	mux.HandleFunc("GET /api/projects", s.ready(s.listProjects))
	mux.HandleFunc("GET /api/schedule", s.ready(s.schedule))
	mux.HandleFunc("GET /api/projects/{name}", s.ready(s.getProject))
	mux.HandleFunc("POST /api/projects/{name}/sync", s.ready(s.syncProject))
	mux.HandleFunc("GET /api/projects/{name}/sync", s.ready(s.syncState))
	mux.HandleFunc("GET /api/projects/{name}/issues", s.ready(s.listIssues))
	mux.HandleFunc("GET /api/projects/{name}/labels", s.ready(s.listLabels))
	mux.HandleFunc("GET /api/projects/{name}/milestones", s.ready(s.listMilestones))
	mux.HandleFunc("GET /api/projects/{name}/history", s.ready(s.history))
	mux.HandleFunc("GET /api/projects/{name}/board", s.ready(s.getBoard))
	mux.HandleFunc("GET /api/projects/{name}/workflow", s.ready(s.projectWorkflow))
	mux.HandleFunc("GET /api/projects/{name}/workflow/history", s.ready(s.workflowHistory))
	mux.HandleFunc("GET /api/workflow/issues", s.ready(s.allWorkflows))
	mux.HandleFunc("GET /api/workflow/moves", s.ready(s.workflowMoves))
	mux.HandleFunc("GET /api/workflow", s.ready(s.getWorkflow))
	mux.HandleFunc("GET /api/workflow/summary", s.ready(s.workflowSummary))
	mux.HandleFunc("GET /api/workflow/releases", s.ready(s.workflowReleases))
	mux.HandleFunc("GET /api/release-plans", s.ready(s.listPlans))

	mux.HandleFunc("GET /api/tokens", s.ready(s.listTokens))
	mux.HandleFunc("POST /api/tokens", s.ready(s.createToken))
	mux.HandleFunc("PUT /api/tokens/{token}", s.ready(s.replaceToken))
	mux.HandleFunc("DELETE /api/tokens/{token}", s.ready(s.deleteToken))

	// Data from before the custom resources, as manifests (see make import)
	mux.HandleFunc("GET /api/legacy", s.legacy)

	// The Rancher UI extension bundle. Rancher fetches it server-side from
	// http://<svc>.<ns>.svc:8080/plugin/<name>-<version> (see the UIPlugin
	// resource in the chart), so the UI always ships with this exact backend.
	if s.PluginDir != "" {
		mux.Handle("GET /plugin/", http.StripPrefix("/plugin/", http.FileServer(noDirListing{http.Dir(s.PluginDir)})))
	}

	return s.logRequests(mux)
}

func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	pending := 0
	if projects, plans, err := s.Store.Legacy(r.Context()); err == nil {
		pending = len(projects) + len(plans)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"legacyPending": pending, // projects and plans waiting for make import
		"version":       s.Version,
		"build":         s.Build,
		"startedAt":     s.StartedAt,
	})
}

// ---- Helpers ---------------------------------------------------------------

// ready answers 503 until the custom resources have been read.
func (s *Server) ready(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.Catalog.Ready(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "cannot read Workbench resources: "+err.Error())
			return
		}
		h(w, r)
	}
}

// storeError maps common store errors; returns false if err was nil.
func (s *Server) storeError(w http.ResponseWriter, err error, what string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, what+" not found")
	default:
		s.serverError(w, err)
	}
	return true
}

func (s *Server) serverError(w http.ResponseWriter, err error) {
	s.Log.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			next.ServeHTTP(w, r)
			return
		}
		began := time.Now()
		next.ServeHTTP(w, r)
		level, took := slog.LevelDebug, time.Since(began)
		if took > time.Second { // a sync is keeping the database busy, for example
			level = slog.LevelWarn
		}
		s.Log.Log(r.Context(), level, "request", "method", r.Method, "path", r.URL.Path, "took", took.Round(time.Millisecond).String())
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// noDirListing serves files but returns 404 for directories.
type noDirListing struct{ fs http.FileSystem }

func (n noDirListing) Open(name string) (http.File, error) {
	f, err := n.fs.Open(name)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err == nil && st.IsDir() {
		f.Close()
		return nil, fs.ErrNotExist // 404, no directory listings
	}
	return f, nil
}
