package httpapi

import (
	"net/http"
	"time"

	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/notify"
	"github.com/maxim/dockup/internal/policy"
)

type dockerStatus struct {
	Connected  bool   `json:"connected"`
	Version    string `json:"version,omitempty"`
	APIVersion string `json:"apiVersion,omitempty"`
	OS         string `json:"os,omitempty"`
	Arch       string `json:"arch,omitempty"`
	Error      string `json:"error,omitempty"`
}

type containerCounts struct {
	Total            int `json:"total"`
	Enabled          int `json:"enabled"`
	UpdatesAvailable int `json:"updatesAvailable"`
	Problems         int `json:"problems"`
}

type scheduleOverview struct {
	Enabled     bool              `json:"enabled"`
	Mode        string            `json:"mode,omitempty"`
	NextRunAt   *time.Time        `json:"nextRunAt,omitempty"`
	LastRunAt   *time.Time        `json:"lastRunAt,omitempty"`
	LastResult  string            `json:"lastResult,omitempty"`
	LastSummary *model.RunSummary `json:"lastSummary,omitempty"`
}

type overviewResponse struct {
	Version       string                          `json:"version"`
	Demo          bool                            `json:"demo"`
	TimeZone      string                          `json:"timeZone"`
	Now           time.Time                       `json:"now"`
	UptimeSeconds int64                           `json:"uptimeSeconds"`
	DataPath      string                          `json:"dataPath,omitempty"`
	LogPath       string                          `json:"logPath,omitempty"`
	Docker        dockerStatus                    `json:"docker"`
	Counts        containerCounts                 `json:"counts"`
	Schedule      scheduleOverview                `json:"schedule"`
	LastRun       *model.LastRun                  `json:"lastRun,omitempty"`
	Notifications map[string]notify.ChannelStatus `json:"notifications"`
	DSMAvailable  bool                            `json:"dsmAvailable"`
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "store is not configured", nil)
		return
	}

	now := time.Now()
	response := overviewResponse{
		Version:       s.cfg.Version,
		Demo:          s.cfg.Demo,
		TimeZone:      timeZoneName(s.cfg.Location),
		Now:           now,
		UptimeSeconds: int64(now.Sub(s.startedAt).Seconds()),
		DataPath:      s.cfg.DataPath,
		LogPath:       s.cfg.LogPath,
		Notifications: map[string]notify.ChannelStatus{},
	}

	settings, err := s.cfg.Store.Settings()
	if err != nil {
		s.internalError(w, "load settings", err)
		return
	}
	response.Schedule.Enabled = settings.Schedule.Enabled
	response.Schedule.Mode = settings.Schedule.Mode

	state, err := s.cfg.Store.SchedulerState()
	if err != nil {
		s.internalError(w, "load scheduler state", err)
		return
	}
	response.Schedule.NextRunAt = state.NextRunAt
	response.Schedule.LastRunAt = state.LastRunAt
	response.Schedule.LastResult = state.LastResult
	response.Schedule.LastSummary = state.LastSummary

	if lastRun, err := s.cfg.Store.LastRun(); err != nil {
		s.internalError(w, "load last run", err)
		return
	} else {
		response.LastRun = lastRun
	}

	if s.cfg.Notifier != nil {
		response.Notifications = s.cfg.Notifier.Status()
		response.DSMAvailable = s.cfg.Notifier.DSMAvailable()
	}

	if s.cfg.Engine == nil {
		response.Docker.Error = "Docker engine is not configured"
		writeJSON(w, http.StatusOK, response)
		return
	}

	info, infoErr := s.cfg.Engine.Info(r.Context())
	if r.URL.Query().Get("containers") == "false" {
		response.Docker.Connected = infoErr == nil
		if infoErr == nil {
			response.Docker.Version = info.Version
			response.Docker.APIVersion = info.APIVersion
			response.Docker.OS = info.OS
			response.Docker.Arch = info.Arch
		} else {
			response.Docker.Error = "Docker engine info is unavailable"
			s.cfg.Logger.Error("docker info", "error", infoErr)
		}
		writeJSON(w, http.StatusOK, response)
		return
	}
	containers, listErr := s.cfg.Engine.List(r.Context())
	if infoErr == nil {
		response.Docker.Connected = listErr == nil
		response.Docker.Version = info.Version
		response.Docker.APIVersion = info.APIVersion
		response.Docker.OS = info.OS
		response.Docker.Arch = info.Arch
	}
	switch {
	case infoErr != nil && listErr != nil:
		response.Docker.Error = "Docker engine is unavailable"
		s.cfg.Logger.Error("docker info", "error", infoErr)
	case infoErr != nil:
		response.Docker.Error = "Docker engine info is unavailable"
		s.cfg.Logger.Error("docker info", "error", infoErr)
	case listErr != nil:
		response.Docker.Error = "Docker engine is unavailable"
		s.cfg.Logger.Error("list containers", "error", listErr)
	}

	if listErr != nil {
		writeJSON(w, http.StatusOK, response)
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

	response.Counts.Total = len(containers)
	for i := range containers {
		container := &containers[i]
		policy.Apply(container, policies)
		if check, ok := checks[container.Name]; ok {
			container.Check = check
		}
		if container.AutoUpdate {
			response.Counts.Enabled++
		}
		if container.Check.Status == model.UpdateAvailable {
			response.Counts.UpdatesAvailable++
		}
	}
	response.Counts.Problems = markProblems(containers, response.LastRun)
	writeJSON(w, http.StatusOK, response)
}
