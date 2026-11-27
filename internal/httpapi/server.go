package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/maxim/dockup/internal/auth"
	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/notify"
	"github.com/maxim/dockup/internal/registry"
	runmgr "github.com/maxim/dockup/internal/run"
	"github.com/maxim/dockup/internal/store"
)

const maxBodyBytes = 1 << 20

var errUnsupportedMedia = errors.New("Content-Type must be application/json")

// Config configures the API server.
type Config struct {
	Auth          *auth.Manager
	SetupToken    *auth.SetupToken
	Store         *store.Store
	Engine        docker.Engine
	Notifier      *notify.Dispatcher
	RegistryCheck RegistryCheckFunc
	Runs          *runmgr.Manager
	Shutdown      <-chan struct{}
	Logger        *slog.Logger
	Version       string
	Demo          bool
	SecureCookies bool
	Location      *time.Location
	DataPath      string
	LogPath       string
	StartedAt     time.Time
}

// RegistryCheckFunc performs a manifest check for the registry test endpoint.
type RegistryCheckFunc func(ctx context.Context, image string, localDigests []string, credentials []model.RegistryCredential) model.CheckResult

// Server serves the DockUp API and the SPA fallback.
type Server struct {
	cfg       Config
	checker   RegistryCheckFunc
	startedAt time.Time
}

// New creates an API server.
func New(cfg Config) *Server {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.StartedAt.IsZero() {
		cfg.StartedAt = time.Now()
	}
	checker := cfg.RegistryCheck
	if checker == nil {
		checker = registry.NewChecker(cfg.Logger).Check
	}
	return &Server{cfg: cfg, checker: checker, startedAt: cfg.StartedAt}
}

// Handler returns the API routes with the optional SPA fallback.
func (s *Server) Handler(fallback http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.Handle("GET /api/session", http.HandlerFunc(s.handleSession))
	mux.Handle("POST /api/setup", s.mutation(http.HandlerFunc(s.handleSetup)))
	mux.Handle("POST /api/login", s.mutation(http.HandlerFunc(s.handleLogin)))
	mux.Handle("POST /api/logout", s.authenticated(s.mutation(http.HandlerFunc(s.handleLogout))))
	mux.Handle("POST /api/password", s.authenticated(s.mutation(http.HandlerFunc(s.handlePassword))))
	mux.Handle("GET /api/overview", s.authenticated(http.HandlerFunc(s.handleOverview)))
	mux.Handle("GET /api/containers", s.authenticated(http.HandlerFunc(s.handleContainers)))
	mux.Handle("GET /api/containers/{name}", s.authenticated(http.HandlerFunc(s.handleContainer)))
	mux.Handle("PATCH /api/containers/{name}", s.authenticated(s.mutation(http.HandlerFunc(s.handlePatchContainer))))
	mux.Handle("GET /api/history", s.authenticated(http.HandlerFunc(s.handleHistory)))
	mux.Handle("GET /api/history/{id}", s.authenticated(http.HandlerFunc(s.handleHistoryEntry)))
	mux.Handle("GET /api/settings", s.authenticated(http.HandlerFunc(s.handleSettings)))
	mux.Handle("PUT /api/settings", s.authenticated(s.mutation(http.HandlerFunc(s.handleSaveSettings))))
	mux.Handle("POST /api/settings/test/{channel}", s.authenticated(s.mutation(http.HandlerFunc(s.handleNotificationTest))))
	mux.Handle("POST /api/registries/test", s.authenticated(s.mutation(http.HandlerFunc(s.handleRegistryTest))))
	mux.Handle("POST /api/containers/{name}/check", s.authenticated(s.mutation(http.HandlerFunc(s.handleCheckContainer))))
	mux.Handle("POST /api/containers/{name}/update", s.authenticated(s.mutation(http.HandlerFunc(s.handleUpdateContainer))))
	mux.Handle("POST /api/check", s.authenticated(s.mutation(http.HandlerFunc(s.handleCheckAll))))
	mux.Handle("POST /api/update-all", s.authenticated(s.mutation(http.HandlerFunc(s.handleUpdateAll))))
	mux.Handle("POST /api/run-now", s.authenticated(s.mutation(http.HandlerFunc(s.handleRunNow))))
	mux.Handle("GET /api/runs/{id}", s.authenticated(http.HandlerFunc(s.handleRun)))
	mux.Handle("GET /api/events", s.authenticated(http.HandlerFunc(s.handleEvents)))
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "not found", nil)
	})
	if fallback != nil {
		mux.Handle("/", fallback)
	}
	return securityHeaders(mux)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "ok",
		"version": s.cfg.Version,
	})
}

type sessionResponse struct {
	Authenticated bool   `json:"authenticated"`
	SetupRequired bool   `json:"setupRequired"`
	Version       string `json:"version"`
	Demo          bool   `json:"demo"`
	TimeZone      string `json:"timeZone"`
}

func (s *Server) sessionResponse(r *http.Request) (sessionResponse, error) {
	hasPassword, err := s.cfg.Auth.HasPassword()
	if err != nil {
		return sessionResponse{}, err
	}
	authenticated := false
	if hasPassword {
		if cookie, err := r.Cookie(auth.CookieName); err == nil {
			authenticated = s.cfg.Auth.Verify(cookie.Value) == nil
		}
	}
	return sessionResponse{
		Authenticated: authenticated,
		SetupRequired: !hasPassword,
		Version:       s.cfg.Version,
		Demo:          s.cfg.Demo,
		TimeZone:      timeZoneName(s.cfg.Location),
	}, nil
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	response, err := s.sessionResponse(r)
	if err != nil {
		s.internalError(w, "load session", err)
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeBodyError(w, err)
		return
	}
	hasPassword, err := s.cfg.Auth.HasPassword()
	if err != nil {
		s.internalError(w, "read admin password state", err)
		return
	}
	if hasPassword {
		writeError(w, http.StatusConflict, "already_setup", "admin password is already set", nil)
		return
	}
	if s.cfg.SetupToken == nil {
		writeError(w, http.StatusServiceUnavailable, "setup_token_unavailable", "setup token is not configured", nil)
		return
	}
	if !s.cfg.SetupToken.Verify(request.Token) {
		writeError(w, http.StatusForbidden, "invalid_setup_token", "invalid setup token", map[string]string{"setupToken": "invalid setup token"})
		return
	}
	session, err := s.cfg.Auth.Setup(request.Password)
	switch {
	case errors.Is(err, auth.ErrPasswordTooShort), errors.Is(err, auth.ErrPasswordTooLong):
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error(), map[string]string{"password": err.Error()})
		return
	case errors.Is(err, auth.ErrAlreadySetup):
		writeError(w, http.StatusConflict, "already_setup", "admin password is already set", nil)
		return
	case err != nil:
		s.internalError(w, "setup password", err)
		return
	}

	if err := s.cfg.SetupToken.Clear(); err != nil {
		s.cfg.Logger.Warn("clear setup token", "error", err)
	}
	s.setSessionCookie(w, r, session)
	writeJSON(w, http.StatusCreated, s.baseSessionResponse(true))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeBodyError(w, err)
		return
	}
	session, err := s.cfg.Auth.Login(clientIP(r), request.Password)
	var limited *auth.RateLimitError
	switch {
	case errors.Is(err, auth.ErrNoPassword):
		writeError(w, http.StatusConflict, "setup_required", "admin password is not set", nil)
		return
	case errors.Is(err, auth.ErrInvalidPassword):
		writeError(w, http.StatusUnauthorized, "invalid_password", "invalid password", nil)
		return
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retryAfterSeconds(limited.RetryAfter)))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many failed login attempts", nil)
		return
	case err != nil:
		s.internalError(w, "login", err)
		return
	}

	s.setSessionCookie(w, r, session)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.cfg.Auth.Logout(); err != nil {
		s.internalError(w, "logout", err)
		return
	}
	s.clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var request struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := readJSON(w, r, &request); err != nil {
		writeBodyError(w, err)
		return
	}
	session, err := s.cfg.Auth.ChangePassword(request.CurrentPassword, request.NewPassword)
	switch {
	case errors.Is(err, auth.ErrInvalidPassword):
		writeError(w, http.StatusBadRequest, "invalid_password", "current password is incorrect", map[string]string{"currentPassword": "current password is incorrect"})
		return
	case errors.Is(err, auth.ErrPasswordTooShort), errors.Is(err, auth.ErrPasswordTooLong):
		writeError(w, http.StatusBadRequest, "invalid_password", err.Error(), map[string]string{"newPassword": err.Error()})
		return
	case errors.Is(err, auth.ErrNoPassword):
		writeError(w, http.StatusConflict, "setup_required", "admin password is not set", nil)
		return
	case err != nil:
		s.internalError(w, "change password", err)
		return
	}

	s.setSessionCookie(w, r, session)
	writeJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, session auth.Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    session.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookie(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  session.ExpiresAt,
		MaxAge:   int(s.cfg.Auth.SessionTTL().Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.secureCookie(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
	})
}

func (s *Server) secureCookie(r *http.Request) bool {
	if s.cfg.SecureCookies || r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (s *Server) internalError(w http.ResponseWriter, action string, err error) {
	s.cfg.Logger.Error(action, "error", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "internal error", nil)
}

func retryAfterSeconds(after time.Duration) int {
	seconds := int(after / time.Second)
	if after%time.Second != 0 {
		seconds++
	}
	if seconds < 1 {
		return 1
	}
	return seconds
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	contentType := r.Header.Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(contentType), "application/json") {
		return errUnsupportedMedia
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errors.New("request body is too large")
		}
		return errors.New("request body must be valid JSON")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeBodyError(w http.ResponseWriter, err error) {
	if errors.Is(err, errUnsupportedMedia) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", err.Error(), nil)
		return
	}
	writeError(w, http.StatusBadRequest, "invalid_request", err.Error(), nil)
}

func (s *Server) baseSessionResponse(authenticated bool) sessionResponse {
	return sessionResponse{
		Authenticated: authenticated,
		SetupRequired: false,
		Version:       s.cfg.Version,
		Demo:          s.cfg.Demo,
		TimeZone:      timeZoneName(s.cfg.Location),
	}
}

type errorResponse struct {
	Error  string            `json:"error"`
	Code   string            `json:"code,omitempty"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	writeJSON(w, status, errorResponse{Error: message, Code: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
