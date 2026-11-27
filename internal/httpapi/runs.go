package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/docker/docker/errdefs"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/run"
)

func (s *Server) handleCheckContainer(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !containerNamePattern.MatchString(name) {
		writeError(w, http.StatusBadRequest, "invalid_name", "invalid container name", nil)
		return
	}
	if !s.preflightContainer(w, r, name, false) {
		return
	}
	s.startRun(w, run.Spec{Kind: model.RunCheck, Trigger: model.TriggerManual, Container: name})
}

func (s *Server) handleUpdateContainer(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !containerNamePattern.MatchString(name) {
		writeError(w, http.StatusBadRequest, "invalid_name", "invalid container name", nil)
		return
	}
	if !s.preflightContainer(w, r, name, true) {
		return
	}
	s.startRun(w, run.Spec{Kind: model.RunUpdate, Trigger: model.TriggerManual, Container: name})
}

func (s *Server) handleCheckAll(w http.ResponseWriter, r *http.Request) {
	s.startRun(w, run.Spec{Kind: model.RunCheck, Trigger: model.TriggerManual})
}

func (s *Server) handleUpdateAll(w http.ResponseWriter, r *http.Request) {
	s.startRun(w, run.Spec{Kind: model.RunCheckUpdate, Trigger: model.TriggerUpdateAll})
}

func (s *Server) handleRunNow(w http.ResponseWriter, r *http.Request) {
	s.startRun(w, run.Spec{Kind: model.RunCheckUpdate, Trigger: model.TriggerRunNow})
}

func (s *Server) startRun(w http.ResponseWriter, spec run.Spec) {
	if s.cfg.Runs == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "run manager is not configured", nil)
		return
	}
	started, err := s.cfg.Runs.Start(spec)
	switch {
	case errors.Is(err, run.ErrBusy):
		writeError(w, http.StatusConflict, "run_in_progress", "a run is already in progress", nil)
		return
	case errors.Is(err, run.ErrTargetRequired):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error(), nil)
		return
	case errors.Is(err, run.ErrClosed):
		writeError(w, http.StatusServiceUnavailable, "not_ready", "service is shutting down", nil)
		return
	case err != nil:
		s.internalError(w, "start run", err)
		return
	}
	writeJSON(w, http.StatusAccepted, started)
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Runs == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "run manager is not configured", nil)
		return
	}
	id := r.PathValue("id")
	snapshot, ok := s.cfg.Runs.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "run not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Runs == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "run manager is not configured", nil)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming_unsupported", "streaming is not supported", nil)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ch, unsubscribe := s.cfg.Runs.Subscribe()
	defer unsubscribe()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.cfg.Shutdown:
			return
		case snapshot, ok := <-ch:
			if !ok {
				return
			}
			payload, err := json.Marshal(snapshot)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: run\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) preflightContainer(w http.ResponseWriter, r *http.Request, name string, checkUnsafe bool) bool {
	if s.cfg.Engine == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "Docker engine is not configured", nil)
		return false
	}
	inspect, err := s.cfg.Engine.Inspect(r.Context(), name)
	if err != nil {
		if errdefs.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "not_found", "container not found", nil)
			return false
		}
		s.dockerError(w, "inspect container", err)
		return false
	}
	if checkUnsafe {
		container := docker.MapInspect(inspect, nil)
		if container.UnsafeReason != "" {
			writeError(w, http.StatusConflict, "unsafe_container", container.UnsafeReason, nil)
			return false
		}
	}
	return true
}
