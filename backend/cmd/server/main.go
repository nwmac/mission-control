package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"k8s.io/client-go/dynamic"

	"workbench/backend/internal/api"
	"workbench/backend/internal/controller"
	"workbench/backend/internal/github"
	"workbench/backend/internal/kube"
	"workbench/backend/internal/store"
	"workbench/backend/internal/sync"
)

// Set at build time:
//
//	-ldflags "-X main.version=1.2.3 -X main.build=20261120.142233"
//
// build is a UTC timestamp so you can tell at a glance which backend is
// running. If it was not stamped, the process start time is used instead.
var (
	version = "dev"
	build   = ""
)

func main() {
	level := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: level}
	log := slog.New(slog.NewJSONHandler(os.Stdout, opts))
	if os.Getenv("LOG_FORMAT") == "text" {
		log = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.String(a.Key, a.Value.Time().Format(time.TimeOnly))
			}
			return a
		}}))
	}

	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	started := time.Now().UTC()
	if build == "" {
		build = "unstamped-" + started.Format("20060102.150405")
	}

	addr := env("ADDR", ":8080")
	dbPath := env("DB_PATH", "./workbench.db")

	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	if err := st.ResetRunningSyncs(ctx); err != nil {
		return err
	}

	key, err := tokenKey(dbPath)
	if err != nil {
		return err
	}
	if err := st.SetTokenKey(key); err != nil {
		return err
	}

	client := func(token string) *github.Client { return github.New(os.Getenv("GITHUB_API_URL"), token) }
	syncer := sync.New(st, func(token string) sync.GitHub { return client(token) }, log)

	catalog, err := connect(log)
	if err != nil {
		log.Error("no access to the Kubernetes API", "err", err)
		catalog = kube.Unavailable(err)
	}
	ctl := controller.New(catalog, st, syncer, log)
	if m, err := strconv.Atoi(os.Getenv("SYNC_INTERVAL_MINUTES")); err == nil {
		ctl.RefreshAfter = time.Duration(m) * time.Minute
	}
	syncer.OnDone = ctl.Kick
	catalog.Start(ctx, ctl.Kick)
	go ctl.Run(ctx)

	srv := &http.Server{
		Addr: addr,
		Handler: (&api.Server{
			Store:      st,
			Catalog:    catalog,
			Sync:       syncer,
			CheckToken: func(ctx context.Context, token string) (github.Account, error) { return client(token).Account(ctx) },
			Changed:    ctl.Kick,
			Version:    version,
			Build:      build,
			StartedAt:  started,
			PluginDir:  os.Getenv("PLUGIN_DIR"),
			Log:        log,
		}).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr, "version", version, "build", build, "db", dbPath)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

func connect(log *slog.Logger) (*kube.Catalog, error) {
	cfg, err := kube.Config()
	if err != nil {
		return nil, fmt.Errorf("kubernetes config: %w", err)
	}
	dyn, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return nil, err
	}
	return kube.New(dyn, kube.Namespace(), log), nil
}

// tokenKey is what GitHub tokens are encrypted with: TOKEN_KEY, which the chart sets from a
// Secret, or (on your own machine) a random key kept in a file next to the database.
func tokenKey(dbPath string) ([]byte, error) {
	if k := os.Getenv("TOKEN_KEY"); k != "" {
		return []byte(k), nil
	}
	path := dbPath + ".key"
	if k, err := os.ReadFile(path); err == nil && len(k) >= 32 {
		return k, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	return k, os.WriteFile(path, k, 0o600)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
