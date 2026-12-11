// Command hamstr runs the Hamstr backup server.
//
// Usage:
//
//	hamstr              start the server (same as "hamstr serve")
//	hamstr healthcheck  exit 0 if a local server is healthy (used by Docker)
//	hamstr version      print the version
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Lokkisanek/hamstr/server/internal/config"
	"github.com/Lokkisanek/hamstr/server/internal/database"
	"github.com/Lokkisanek/hamstr/server/internal/httpapi"
	"github.com/Lokkisanek/hamstr/server/internal/indexer"
	"github.com/Lokkisanek/hamstr/server/internal/library"
	"github.com/Lokkisanek/hamstr/server/internal/setup"
	"github.com/Lokkisanek/hamstr/server/internal/version"
	"github.com/Lokkisanek/hamstr/server/internal/webui"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "healthcheck":
		err = healthcheck()
	case "version", "--version", "-v":
		fmt.Printf("hamstr %s (%s)\n", version.Version, version.Commit)
	default:
		err = fmt.Errorf("unknown command %q (expected serve, healthcheck or version)", cmd)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "hamstr:", err)
		os.Exit(1)
	}
}

func serve() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()

	instanceID, err := db.InstanceID(ctx)
	if err != nil {
		return fmt.Errorf("read instance id: %w", err)
	}

	guard, err := setup.NewGuard()
	if err != nil {
		return fmt.Errorf("create setup code: %w", err)
	}
	if done, err := db.SetupComplete(ctx); err != nil {
		return fmt.Errorf("read setup status: %w", err)
	} else if !done {
		printSetupBanner(cfg, guard.Code())
	}

	if err := db.DeleteExpiredSessions(ctx); err != nil {
		logger.Warn("could not clean up expired sessions", "err", err)
	}

	lib := library.New(cfg.DataDir, func(ctx context.Context) (string, string, error) {
		root, err := db.Setting(ctx, database.SettingStoragePath)
		if err != nil {
			return "", "", fmt.Errorf("read storage path: %w", err)
		}
		key, err := db.Setting(ctx, database.SettingRepositoryPassword)
		if err != nil {
			return "", "", fmt.Errorf("read recovery key: %w", err)
		}
		return root, key, nil
	})
	defer lib.Close()

	idx := &indexer.Indexer{DB: db, Library: lib, Logger: logger, Every: 2 * time.Minute}
	idxDone := make(chan struct{})
	go func() { idx.Run(ctx); close(idxDone) }()
	defer func() { <-idxDone }() // before lib.Close

	srv := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: httpapi.NewHandler(httpapi.Deps{
			Logger:     logger,
			DB:         db,
			Setup:      guard,
			InstanceID: instanceID,
			Web:        webui.Handler(),
			ClientIPs:  cfg.ClientIPs,
			Library:    lib,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("🐹 Hamstr server started",
			"version", version.Version,
			"listen", cfg.ListenAddr,
			"data_dir", cfg.DataDir,
			"instance_id", instanceID,
			"trusted_proxies", cfg.TrustedProxies,
		)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
	}
	return nil
}

func healthcheck() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(cfg.LocalURL() + "/api/v1/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy: HTTP %d", resp.StatusCode)
	}
	return nil
}

// printSetupBanner shows the one-time setup code. It goes straight to stdout
// (not through the logger) so it stands out in "docker logs".
func printSetupBanner(cfg config.Config, code string) {
	_, port, _ := net.SplitHostPort(cfg.ListenAddr)
	fmt.Printf(`
  ┌──────────────────────────────────────────────┐
  │  🐹 Hamstr is ready to be set up             │
  │                                              │
  │  Open   http://<this-server>:%-5s           │
  │  Code   %s                            │
  │                                              │
  │  The code changes every time Hamstr starts.  │
  └──────────────────────────────────────────────┘

`, port, code)
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
