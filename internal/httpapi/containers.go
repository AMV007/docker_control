package httpapi

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/docker/docker/errdefs"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
)

var containerNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)

type containersResponse struct {
	Containers []model.Container `json:"containers"`
}

type containerDetailResponse struct {
	Container model.Container      `json:"container"`
	History   []model.HistoryEntry `json:"history"`
}

type policyResponse struct {
	AutoUpdate bool      `json:"autoUpdate"`
	Source     string    `json:"source"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

func (s *Server) handleContainers(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Engine == nil || s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "Docker engine is not configured", nil)
		return
	}
	containers, err := s.cfg.Engine.List(r.Context())
	if err != nil {
		s.dockerError(w, "list containers", err)
		return
	}
	policies, err := s.cfg.Store.Policies()
	if err != nil {
		s.internalError(w, "load policies", err)
		return
	}
	checks, err := s.cfg.Store.Checks()
	if err != nil {
		s.internalError(w, "load checks", err)
		return
	}
	latest, err := s.cfg.Store.LatestHistoryByContainer()
	if err != nil {
		s.internalError(w, "load history", err)
		return
	}

	if containers == nil {
		containers = make([]model.Container, 0)
	}
	for i := range containers {
		applyPolicy(&containers[i], policies)
		if check, ok := checks[containers[i].Name]; ok {
			containers[i].Check = check
		}
		if at, ok := latest[containers[i].Name]; ok {
			finished := at
			containers[i].LastUpdateAt = &finished
		}
	}
	writeJSON(w, http.StatusOK, containersResponse{Containers: containers})
}

func (s *Server) handleContainer(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Engine == nil || s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "Docker engine is not configured", nil)
		return
	}
	name := r.PathValue("name")
	if !containerNamePattern.MatchString(name) {
		writeError(w, http.StatusBadRequest, "invalid_name", "invalid container name", nil)
		return
	}

	inspect, err := s.cfg.Engine.Inspect(r.Context(), name)
	if err != nil {
		if errdefs.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "not_found", "container not found", nil)
			return
		}
		s.dockerError(w, "inspect container", err)
		return
	}
	digests, err := s.cfg.Engine.ImageDigests(r.Context(), inspect.Image)
	if err != nil {
		s.cfg.Logger.Debug("read local image digests", "container", name, "error", err)
	}
	container := docker.MapInspect(inspect, digests)

	policies, err := s.cfg.Store.Policies()
	if err != nil {
		s.internalError(w, "load policies", err)
		return
	}
	applyPolicy(&container, policies)
	if check, ok, err := s.cfg.Store.Check(name); err != nil {
		s.internalError(w, "load check", err)
		return
	} else if ok {
		container.Check = check
	}
	history, err := s.cfg.Store.HistoryFor(name, 10)
	if err != nil {
		s.internalError(w, "load container history", err)
		return
	}
	if history == nil {
		history = make([]model.HistoryEntry, 0)
	}
	if len(history) > 0 {
		finished := history[0].FinishedAt
		container.LastUpdateAt = &finished
	}
	writeJSON(w, http.StatusOK, containerDetailResponse{Container: container, History: history})
}

func (s *Server) handlePatchContainer(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Engine == nil || s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "Docker engine is not configured", nil)
		return
	}
	name := r.PathValue("name")
	if !containerNamePattern.MatchString(name) {
		writeError(w, http.StatusBadRequest, "invalid_name", "invalid container name", nil)
		return
	}
	var request struct {
		AutoUpdate *bool `json:"autoUpdate"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeBodyError(w, err)
		return
	}
	if request.AutoUpdate == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "autoUpdate is required", map[string]string{"autoUpdate": "is required"})
		return
	}

	inspect, err := s.cfg.Engine.Inspect(r.Context(), name)
	if err != nil {
		if errdefs.IsNotFound(err) {
			writeError(w, http.StatusNotFound, "not_found", "container not found", nil)
			return
		}
		s.dockerError(w, "inspect container", err)
		return
	}
	container := docker.MapInspect(inspect, nil)
	if container.UnsafeReason != "" && *request.AutoUpdate {
		writeError(w, http.StatusConflict, "unsafe_container", container.UnsafeReason, nil)
		return
	}

	policy := model.Policy{
		AutoUpdate: *request.AutoUpdate,
		Source:     model.PolicySourceUI,
		UpdatedAt:  time.Now().UTC(),
	}
	if err := s.cfg.Store.SavePolicy(name, policy); err != nil {
		s.internalError(w, "save policy", err)
		return
	}
	writeJSON(w, http.StatusOK, policyResponse{
		AutoUpdate: policy.AutoUpdate,
		Source:     policy.Source,
		UpdatedAt:  policy.UpdatedAt,
	})
}

func applyPolicy(container *model.Container, policies map[string]model.Policy) {
	if policy, ok := policies[container.Name]; ok {
		container.AutoUpdate = policy.AutoUpdate
		container.PolicySource = policy.Source
	} else {
		container.AutoUpdate = labelAutoUpdate(container.Labels)
		if _, ok := container.Labels[docker.LabelAutoUpdate]; ok {
			container.PolicySource = model.PolicySourceLabel
		} else {
			container.PolicySource = model.PolicySourceDefault
		}
	}
	if container.UnsafeReason != "" {
		container.AutoUpdate = false
	}
}

func labelAutoUpdate(labels map[string]string) bool {
	value, ok := labels[docker.LabelAutoUpdate]
	if !ok {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "on":
		return true
	default:
		return false
	}
}

func (s *Server) dockerError(w http.ResponseWriter, action string, err error) {
	s.cfg.Logger.Error(action, "error", err)
	writeError(w, http.StatusServiceUnavailable, "docker_unavailable", "Docker engine is unavailable", nil)
}
