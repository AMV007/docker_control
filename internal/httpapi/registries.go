package httpapi

import (
	"net/http"
	"strings"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
)

type registryTestResponse struct {
	OK           bool               `json:"ok"`
	Status       model.UpdateStatus `json:"status"`
	RemoteDigest string             `json:"remoteDigest,omitempty"`
	Error        string             `json:"error,omitempty"`
}

func (s *Server) handleRegistryTest(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "store is not configured", nil)
		return
	}
	var request struct {
		Image    string `json:"image"`
		Host     string `json:"host"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeBodyError(w, err)
		return
	}
	if request.Image == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "image is required", map[string]string{"image": "is required"})
		return
	}

	settings, err := s.cfg.Store.Settings()
	if err != nil {
		s.internalError(w, "load settings", err)
		return
	}
	credentials := settings.Registries
	if request.Username != "" || request.Password != "" {
		host := request.Host
		if host == "" {
			ref, err := docker.ParseImageRef(request.Image)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_request", "invalid image reference", map[string]string{"image": "is invalid"})
				return
			}
			host = ref.Registry
		}
		credentials = replaceCredential(credentials, host, model.RegistryCredential{
			Host:     host,
			Username: request.Username,
			Password: request.Password,
		})
	}

	result := s.checker(r.Context(), request.Image, nil, credentials)
	writeJSON(w, http.StatusOK, registryTestResponse{
		OK:           result.Status == model.UpdateUpToDate || result.Status == model.UpdateAvailable || result.Status == model.UpdatePinned || (result.Status == model.UpdateLocal && result.RemoteDigest != ""),
		Status:       result.Status,
		RemoteDigest: result.RemoteDigest,
		Error:        result.Error,
	})
}

func replaceCredential(credentials []model.RegistryCredential, host string, credential model.RegistryCredential) []model.RegistryCredential {
	out := make([]model.RegistryCredential, 0, len(credentials)+1)
	for _, existing := range credentials {
		if !strings.EqualFold(existing.Host, host) {
			out = append(out, existing)
		}
	}
	return append(out, credential)
}
