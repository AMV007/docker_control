package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/maxim/dockup/internal/auth"
	"github.com/maxim/dockup/internal/docker/fake"
	"github.com/maxim/dockup/internal/store"
)

type testAPI struct {
	handler      http.Handler
	auth         *auth.Manager
	setupToken   *auth.SetupToken
	setupTokenID string
	store        *store.Store
	engine       *fake.Engine
	now          *time.Time
}

func newTestAPI(t *testing.T, configure ...func(*Config)) *testAPI {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "dockup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	now := time.Date(2026, 11, 27, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	limiter := auth.NewLimiter(5, time.Minute, auth.WithLimiterClock(clock))
	manager := auth.New(s,
		auth.WithNow(clock),
		auth.WithBcryptCost(bcrypt.MinCost),
		auth.WithLimiter(limiter),
	)
	engine := fake.New()
	setupToken, err := auth.EnsureSetupToken(filepath.Join(t.TempDir(), "setup.token"), false)
	if err != nil {
		t.Fatalf("prepare setup token: %v", err)
	}
	rawToken, err := os.ReadFile(setupToken.Path())
	if err != nil {
		t.Fatalf("read setup token: %v", err)
	}
	cfg := Config{
		Auth:       manager,
		SetupToken: setupToken,
		Store:      s,
		Engine:     engine,
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version:    "test",
		Demo:       true,
		Location:   time.UTC,
		DataPath:   "test.db",
		LogPath:    "test.log",
	}
	for _, fn := range configure {
		fn(&cfg)
	}
	server := New(cfg)
	return &testAPI{
		handler:      server.Handler(nil),
		auth:         manager,
		setupToken:   setupToken,
		setupTokenID: strings.TrimSpace(string(rawToken)),
		store:        s,
		engine:       engine,
		now:          &now,
	}
}

func (a *testAPI) request(t *testing.T, method, path string, body any, modify ...func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("encode body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, "http://example.com"+path, reader)
	req.RemoteAddr = "198.51.100.20:1234"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-DockUp-Request", "1")
	req.Header.Set("Origin", "http://example.com")
	for _, fn := range modify {
		fn(req)
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func (a *testAPI) setupBody(password string) map[string]string {
	return map[string]string{"password": password, "token": a.setupTokenID}
}

func (a *testAPI) setup(t *testing.T) *http.Cookie {
	t.Helper()
	rec := a.request(t, http.MethodPost, "/api/setup", a.setupBody("correct horse battery"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup status = %d: %s", rec.Code, rec.Body.String())
	}
	return sessionCookie(t, rec)
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("no session cookie in response: %s", rec.Body.String())
	}
	return cookies[0]
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return value
}

func withCookie(cookie *http.Cookie) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(cookie) }
}

func TestSessionBeforeSetup(t *testing.T) {
	api := newTestAPI(t)
	rec := api.request(t, http.MethodGet, "/api/session", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := decodeBody[sessionResponse](t, rec)
	if body.Authenticated || !body.SetupRequired {
		t.Fatalf("session = %+v", body)
	}
	if body.Version != "test" || !body.Demo || body.TimeZone != "UTC" {
		t.Fatalf("session = %+v", body)
	}
}

func TestSetupFlow(t *testing.T) {
	api := newTestAPI(t)

	rec := api.request(t, http.MethodPost, "/api/setup", api.setupBody("correct horse battery"),
		func(r *http.Request) { r.Header.Del("X-DockUp-Request") })
	if rec.Code != http.StatusForbidden || decodeBody[errorResponse](t, rec).Code != "csrf" {
		t.Fatalf("missing header: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/setup", api.setupBody("correct horse battery"),
		func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") })
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/setup", api.setupBody("correct horse battery"),
		func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("content type: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/setup", map[string]string{"password": "correct horse battery"})
	if rec.Code != http.StatusForbidden || decodeBody[errorResponse](t, rec).Code != "invalid_setup_token" {
		t.Fatalf("missing token: %d %s", rec.Code, rec.Body.String())
	}
	if fields := decodeBody[errorResponse](t, rec).Fields; fields["setupToken"] == "" {
		t.Fatalf("missing token field error: %s", rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/setup", map[string]string{
		"password": "correct horse battery",
		"token":    "not-the-token",
	})
	if rec.Code != http.StatusForbidden || decodeBody[errorResponse](t, rec).Code != "invalid_setup_token" {
		t.Fatalf("wrong token: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/setup", api.setupBody("short"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short password: %d %s", rec.Code, rec.Body.String())
	}
	if fields := decodeBody[errorResponse](t, rec).Fields; fields["password"] == "" {
		t.Fatalf("missing field error: %s", rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/setup", api.setupBody("correct horse battery"))
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	cookie := sessionCookie(t, rec)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Fatalf("cookie = %+v", cookie)
	}
	if cookie.MaxAge != int((30 * 24 * time.Hour).Seconds()) {
		t.Fatalf("cookie max age = %d", cookie.MaxAge)
	}
	setupBody := decodeBody[sessionResponse](t, rec)
	if !setupBody.Authenticated || setupBody.SetupRequired {
		t.Fatalf("setup response = %+v", setupBody)
	}
	if _, err := os.Stat(api.setupToken.Path()); !os.IsNotExist(err) {
		t.Fatalf("setup token should be removed after setup: %v", err)
	}

	rec = api.request(t, http.MethodGet, "/api/session", nil, withCookie(cookie))
	if body := decodeBody[sessionResponse](t, rec); !body.Authenticated {
		t.Fatalf("session with cookie = %+v", body)
	}

	rec = api.request(t, http.MethodPost, "/api/setup", api.setupBody("another password"))
	if rec.Code != http.StatusConflict {
		t.Fatalf("second setup: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSecureCookieBehindHTTPSProxy(t *testing.T) {
	api := newTestAPI(t)
	rec := api.request(t, http.MethodPost, "/api/setup", api.setupBody("correct horse battery"),
		func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "https") })
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body.String())
	}
	if cookie := sessionCookie(t, rec); !cookie.Secure {
		t.Fatalf("cookie should be Secure: %+v", cookie)
	}
}

func TestLoginLogout(t *testing.T) {
	api := newTestAPI(t)
	api.setup(t)

	rec := api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "wrong password"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong login: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "correct horse battery"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rec.Code, rec.Body.String())
	}
	cookie := sessionCookie(t, rec)

	rec = api.request(t, http.MethodPost, "/api/logout", nil, withCookie(cookie))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body.String())
	}
	cleared := sessionCookie(t, rec)
	if cleared.MaxAge >= 0 {
		t.Fatalf("cookie was not cleared: %+v", cleared)
	}

	rec = api.request(t, http.MethodGet, "/api/session", nil, withCookie(cookie))
	if body := decodeBody[sessionResponse](t, rec); body.Authenticated {
		t.Fatalf("old cookie still valid: %+v", body)
	}

	rec = api.request(t, http.MethodPost, "/api/logout", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("logout without session: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMutationProtection(t *testing.T) {
	api := newTestAPI(t)
	cookie := api.setup(t)

	rec := api.request(t, http.MethodPost, "/api/logout", nil, withCookie(cookie),
		func(r *http.Request) { r.Header.Del("X-DockUp-Request") })
	if rec.Code != http.StatusForbidden {
		t.Fatalf("missing header: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/logout", nil, withCookie(cookie),
		func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") })
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/logout", nil,
		func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") })
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no session: %d %s", rec.Code, rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/logout", nil, withCookie(cookie))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("valid logout: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLoginRateLimitHTTP(t *testing.T) {
	api := newTestAPI(t)
	api.setup(t)

	for i := 0; i < 5; i++ {
		rec := api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "wrong password"})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}

	rec := api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "correct horse battery"})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	if body := decodeBody[errorResponse](t, rec); body.Code != "rate_limited" {
		t.Fatalf("body = %+v", body)
	}

	*api.now = api.now.Add(61 * time.Second)
	rec = api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "correct horse battery"})
	if rec.Code != http.StatusOK {
		t.Fatalf("login after window: %d %s", rec.Code, rec.Body.String())
	}
}

func TestChangePassword(t *testing.T) {
	api := newTestAPI(t)
	oldCookie := api.setup(t)

	rec := api.request(t, http.MethodPost, "/api/password", map[string]string{
		"currentPassword": "wrong password",
		"newPassword":     "a new long password",
	}, withCookie(oldCookie))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong current: %d %s", rec.Code, rec.Body.String())
	}
	if fields := decodeBody[errorResponse](t, rec).Fields; fields["currentPassword"] == "" {
		t.Fatalf("missing field error: %s", rec.Body.String())
	}

	rec = api.request(t, http.MethodPost, "/api/password", map[string]string{
		"currentPassword": "correct horse battery",
		"newPassword":     "a new long password",
	}, withCookie(oldCookie))
	if rec.Code != http.StatusOK {
		t.Fatalf("change password: %d %s", rec.Code, rec.Body.String())
	}
	newCookie := sessionCookie(t, rec)

	rec = api.request(t, http.MethodGet, "/api/session", nil, withCookie(oldCookie))
	if body := decodeBody[sessionResponse](t, rec); body.Authenticated {
		t.Fatal("old session should be invalid")
	}
	rec = api.request(t, http.MethodGet, "/api/session", nil, withCookie(newCookie))
	if body := decodeBody[sessionResponse](t, rec); !body.Authenticated {
		t.Fatal("new session should be valid")
	}

	rec = api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "correct horse battery"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old password login: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.request(t, http.MethodPost, "/api/login", map[string]string{"password": "a new long password"})
	if rec.Code != http.StatusOK {
		t.Fatalf("new password login: %d %s", rec.Code, rec.Body.String())
	}
}

func TestHealthAndUnknownAPI(t *testing.T) {
	api := newTestAPI(t)
	rec := api.request(t, http.MethodGet, "/api/health", nil,
		func(r *http.Request) {
			r.Header.Del("X-DockUp-Request")
			r.Header.Del("Origin")
		})
	if rec.Code != http.StatusOK {
		t.Fatalf("health: %d", rec.Code)
	}
	if body := decodeBody[map[string]string](t, rec); body["status"] != "ok" || body["version"] != "test" {
		t.Fatalf("health body = %v", body)
	}

	rec = api.request(t, http.MethodGet, "/api/unknown", nil,
		func(r *http.Request) {
			r.Header.Del("X-DockUp-Request")
			r.Header.Del("Origin")
		})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown API: %d %s", rec.Code, rec.Body.String())
	}
	if body := decodeBody[errorResponse](t, rec); body.Code != "not_found" {
		t.Fatalf("body = %+v", body)
	}
}
