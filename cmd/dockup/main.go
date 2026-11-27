package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maxim/dockup/internal/auth"
	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/docker/fake"
	"github.com/maxim/dockup/internal/httpapi"
	"github.com/maxim/dockup/internal/logging"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/notify"
	"github.com/maxim/dockup/internal/registry"
	runmgr "github.com/maxim/dockup/internal/run"
	"github.com/maxim/dockup/internal/scheduler"
	"github.com/maxim/dockup/internal/store"
	"github.com/maxim/dockup/internal/updater"
	"github.com/maxim/dockup/internal/version"
	"github.com/maxim/dockup/internal/webui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	var (
		port       = flag.Int("port", 8099, "HTTP port")
		dataPath   = flag.String("data", "", "path to the bbolt database")
		logFile    = flag.String("log", "", "path to the log file (rotated at 5 MB, keeping three files)")
		fakeEngine = flag.Bool("fake-engine", false, "use the in-memory demo engine")
		showVer    = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVer {
		fmt.Println(version.Version)
		return nil
	}

	var logOutput io.Writer = os.Stdout
	if *logFile != "" {
		writer, err := logging.NewRotatingWriter(*logFile, 5*1024*1024, 2)
		if err != nil {
			return err
		}
		defer writer.Close()
		logOutput = writer
	}
	logger := slog.New(slog.NewJSONHandler(logOutput, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *fakeEngine {
		logger.Info("demo mode enabled", "engine", "fake")
	}

	if *dataPath == "" {
		if *fakeEngine {
			*dataPath = "data/dockup.db"
		} else {
			*dataPath = "/var/packages/dockup/var/dockup.db"
		}
	}
	db, err := store.Open(*dataPath)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer db.Close()

	var engine docker.Engine
	checker := registry.NewChecker(logger).Check
	if *fakeEngine {
		engine = fake.Seed()
		checker = fake.DemoCheck
		if err := seedDemoStore(ctx, db, engine, logger); err != nil {
			return err
		}
	} else {
		client, err := docker.New("", logger)
		if err != nil {
			return err
		}
		defer client.Close()
		engine = client
	}

	logPath := *logFile
	if logPath == "" && !*fakeEngine {
		logPath = "/var/packages/dockup/var/dockup.log"
	}
	dispatcher := notify.New(db.Settings, logger)
	runs := runmgr.New(runmgr.Config{
		Engine:   engine,
		Store:    db,
		Updater:  updater.New(engine, db, logger),
		Checker:  checker,
		Notifier: dispatcher,
		Logger:   logger,
		Context:  ctx,
	})
	sched := scheduler.New(db, func(ctx context.Context, trigger model.Trigger) (model.RunSummary, error) {
		return runs.StartAndWait(ctx, runmgr.Spec{Kind: model.RunCheckUpdate, Trigger: trigger})
	}, logger)
	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		if err := sched.Run(ctx); err != nil && ctx.Err() == nil {
			logger.Error("scheduler stopped", "error", err)
		}
	}()

	api := httpapi.New(httpapi.Config{
		Auth:     auth.New(db),
		Store:    db,
		Engine:   engine,
		Notifier: dispatcher,
		Runs:     runs,
		Shutdown: ctx.Done(),
		Logger:   logger,
		Version:  version.Version,
		Demo:     *fakeEngine,
		DataPath: *dataPath,
		LogPath:  logPath,
	})

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", *port),
		Handler:           api.Handler(webui.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("dockup listening", "addr", server.Addr, "version", version.Version, "data", *dataPath)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	runCtx, cancelRuns := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancelRuns()
	if err := runs.Shutdown(runCtx); err != nil {
		logger.Warn("run did not stop cleanly", "error", err)
	}
	select {
	case <-schedulerDone:
	case <-time.After(5 * time.Second):
		logger.Warn("scheduler did not stop cleanly")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}
