package httpapi

import (
	"net/http"
	"strconv"

	"github.com/maxim/dockup/internal/model"
)

type historyResponse struct {
	Entries []model.HistoryEntry `json:"entries"`
	Total   int                  `json:"total"`
	Limit   int                  `json:"limit"`
	Offset  int                  `json:"offset"`
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "store is not configured", nil)
		return
	}
	query := r.URL.Query()
	limit := 50
	offset := 0
	var err error
	if raw := query.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 200 {
			writeError(w, http.StatusBadRequest, "invalid_query", "limit must be between 1 and 200", nil)
			return
		}
	}
	if raw := query.Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 {
			writeError(w, http.StatusBadRequest, "invalid_query", "offset must be zero or positive", nil)
			return
		}
	}
	status := query.Get("status")
	switch model.HistoryStatus(status) {
	case "", model.HistorySuccess, model.HistoryRolledBack, model.HistoryFailed, model.HistorySkipped:
	default:
		writeError(w, http.StatusBadRequest, "invalid_query", "invalid status filter", nil)
		return
	}

	entries, total, err := s.cfg.Store.History(model.HistoryFilter{
		Container: query.Get("container"),
		Status:    status,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		s.internalError(w, "load history", err)
		return
	}
	if entries == nil {
		entries = make([]model.HistoryEntry, 0)
	}
	writeJSON(w, http.StatusOK, historyResponse{Entries: entries, Total: total, Limit: limit, Offset: offset})
}

func (s *Server) handleHistoryEntry(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Store == nil {
		writeError(w, http.StatusServiceUnavailable, "not_ready", "store is not configured", nil)
		return
	}
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		writeError(w, http.StatusBadRequest, "invalid_id", "invalid history ID", nil)
		return
	}
	entry, found, err := s.cfg.Store.HistoryEntry(id)
	if err != nil {
		s.internalError(w, "load history entry", err)
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "not_found", "history entry not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}
