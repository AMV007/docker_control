package main

import (
	"context"
	"flag"
	"fmt"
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
	"github.com/maxim/dockup/internal/notify"
	"github.com/maxim/dockup/internal/store"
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
		fakeEngine = flag.Bool("fake-engine", false, "use the in-memory demo engine")
		showVer    = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVer {
		fmt.Println(version.Version)
		return nil
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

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
	if *fakeEngine {
		engine = fake.New()
	} else {
		client, err := docker.New("", logger)
		if err != nil {
			return err
		}
		defer client.Close()
		engine = client
	}

	logPath := ""
	if !*fakeEngine {
		logPath = "/var/packages/dockup/var/dockup.log"
	}
	api := httpapi.New(httpapi.Config{
		Auth:     auth.New(db),
		Store:    db,
		Engine:   engine,
		Notifier: notify.New(db.Settings, logger),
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

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	logger.Info("shutting down")
	return server.Shutdown(shutdownCtx)
}
