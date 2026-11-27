package httpapi

import (
	"net/http"

	"github.com/maxim/dockup/internal/model"
)

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "store is not configured", nil)
		return
	}
	settings, err := s.cfg.Store.Settings()
	if err != nil {
		s.internalError(w, "load settings", err)
		return
	}
	writeJSON(w, http.StatusOK, settings.Masked())
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "store is not configured", nil)
		return
	}
	var next model.Settings
	if err := readJSON(w, r, &next); err != nil {
		writeBodyError(w, err)
		return
	}
	old, err := s.cfg.Store.Settings()
	if err != nil {
		s.internalError(w, "load settings", err)
		return
	}
	next.MergeSecrets(old)
	if fieldErrors := next.Validate(); len(fieldErrors) > 0 {
		writeError(w, http.StatusBadRequest, "validation_error", "settings validation failed", map[string]string(fieldErrors))
		return
	}
	if err := s.cfg.Store.SaveSettings(next); err != nil {
		s.internalError(w, "save settings", err)
		return
	}
	writeJSON(w, http.StatusOK, next.Masked())
}

func (s *Server) handleNotificationTest(w http.ResponseWriter, r *http.Request) {
	channel := r.PathValue("channel")
	switch channel {
	case "dsm", "telegram", "webhook":
	default:
		writeError(w, http.StatusNotFound, "not_found", "unknown notification channel", nil)
		return
	}
	if s.cfg.Notifier == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "notifier is not configured", nil)
		return
	}
	if err := s.cfg.Notifier.Test(r.Context(), channel); err != nil {
		writeError(w, http.StatusBadGateway, "notification_failed", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
