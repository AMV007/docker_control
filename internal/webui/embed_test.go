package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandlerServesIndexAndSPAFallback(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>DockUp</title>")},
		"assets/app.js": {Data: []byte("console.log('dockup')")},
	}

	tests := []struct {
		name string
		path string
		want int
		body string
	}{
		{name: "root", path: "/", want: http.StatusOK, body: "DockUp"},
		{name: "client route", path: "/history", want: http.StatusOK, body: "DockUp"},
		{name: "asset", path: "/assets/app.js", want: http.StatusOK, body: "dockup"},
		{name: "missing asset", path: "/assets/missing.js", want: http.StatusNotFound},
	}

	handler := HandlerFS(fsys)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if tt.body != "" && !strings.Contains(rec.Body.String(), tt.body) {
				t.Fatalf("body %q does not contain %q", rec.Body.String(), tt.body)
			}
		})
	}
}

func TestHandlerWithoutIndex(t *testing.T) {
	rec := httptest.NewRecorder()
	HandlerFS(fstest.MapFS{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "make build-web") {
		t.Fatalf("unexpected body: %s", body)
	}
}
