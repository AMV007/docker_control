package registry

import (
	"context"
	"errors"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/maxim/dockup/internal/model"
)

func testChecker() *Checker {
	return NewChecker(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func quietRegistry() http.Handler {
	return registry.New(registry.Logger(log.New(io.Discard, "", 0)))
}

func newRegistry(t *testing.T) (string, func()) {
	t.Helper()
	server := httptest.NewServer(quietRegistry())
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://"), server.Close
}

func pushImage(t *testing.T, host, tag string, opts ...remote.Option) string {
	t.Helper()
	ref, err := name.ParseReference(host + "/test/app:" + tag)
	if err != nil {
		t.Fatalf("parse ref: %v", err)
	}
	img, err := random.Image(1024, 1)
	if err != nil {
		t.Fatalf("random image: %v", err)
	}
	if err := remote.Write(ref, img, opts...); err != nil {
		t.Fatalf("push image: %v", err)
	}
	desc, err := remote.Head(ref, opts...)
	if err != nil {
		t.Fatalf("head image: %v", err)
	}
	return desc.Digest.String()
}

func TestCheckUpToDate(t *testing.T) {
	host, _ := newRegistry(t)
	digest := pushImage(t, host, "v1")
	image := host + "/test/app:v1"

	result := testChecker().Check(context.Background(), image, []string{host + "/test/app@" + digest}, nil)
	if result.Status != model.UpdateUpToDate {
		t.Fatalf("status = %q error = %q", result.Status, result.Error)
	}
	if result.RemoteDigest != digest {
		t.Fatalf("digest = %q want %q", result.RemoteDigest, digest)
	}
	if result.CheckedAt.IsZero() {
		t.Fatal("checkedAt is zero")
	}
}

func TestCheckAvailable(t *testing.T) {
	host, _ := newRegistry(t)
	digest := pushImage(t, host, "v1")
	image := host + "/test/app:v1"
	otherDigest := "sha256:" + strings.Repeat("a", 64)

	result := testChecker().Check(context.Background(), image, []string{host + "/test/app@" + otherDigest}, nil)
	if result.Status != model.UpdateAvailable {
		t.Fatalf("status = %q error = %q", result.Status, result.Error)
	}
	if result.RemoteDigest != digest {
		t.Fatalf("digest = %q want %q", result.RemoteDigest, digest)
	}
}

func TestCheckNoLocalDigest(t *testing.T) {
	host, _ := newRegistry(t)
	pushImage(t, host, "v1")
	image := host + "/test/app:v1"

	result := testChecker().Check(context.Background(), image, nil, nil)
	if result.Status != model.UpdateLocal {
		t.Fatalf("status = %q error = %q", result.Status, result.Error)
	}
	if !strings.Contains(result.Error, "no registry digest") {
		t.Fatalf("error = %q", result.Error)
	}
}

func TestCheckPinnedImage(t *testing.T) {
	image := "alpine@sha256:" + strings.Repeat("b", 64)
	result := testChecker().Check(context.Background(), image, nil, nil)
	if result.Status != model.UpdatePinned {
		t.Fatalf("status = %q", result.Status)
	}
	if result.RemoteDigest != "sha256:"+strings.Repeat("b", 64) {
		t.Fatalf("digest = %q", result.RemoteDigest)
	}
}

func TestCheckNotFound(t *testing.T) {
	host, _ := newRegistry(t)
	image := host + "/missing/app:v1"
	local := host + "/missing/app@sha256:" + strings.Repeat("c", 64)

	result := testChecker().Check(context.Background(), image, []string{local}, nil)
	if result.Status != model.UpdateLocal {
		t.Fatalf("status = %q error = %q", result.Status, result.Error)
	}
	if !strings.Contains(result.Error, "not found") {
		t.Fatalf("error = %q", result.Error)
	}
}

func TestCheckUnauthorized(t *testing.T) {
	inner := quietRegistry()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "user" || pass != "pass" {
			w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		inner.ServeHTTP(w, r)
	})
	server := httptest.NewServer(handler)
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")

	auth := authn.FromConfig(authn.AuthConfig{Username: "user", Password: "pass"})
	digest := pushImage(t, host, "v1", remote.WithAuth(auth))

	image := host + "/test/app:v1"
	local := []string{host + "/test/app@" + digest}

	result := testChecker().Check(context.Background(), image, local, nil)
	if result.Status != model.UpdateCheckFailed {
		t.Fatalf("status = %q", result.Status)
	}
	if !strings.Contains(result.Error, "authentication required") {
		t.Fatalf("error = %q", result.Error)
	}

	credentials := []model.RegistryCredential{{Host: host, Username: "user", Password: "pass"}}
	result = testChecker().Check(context.Background(), image, local, credentials)
	if result.Status != model.UpdateUpToDate {
		t.Fatalf("authenticated status = %q error = %q", result.Status, result.Error)
	}
}

func TestCheckNetworkError(t *testing.T) {
	server := httptest.NewServer(quietRegistry())
	host := strings.TrimPrefix(server.URL, "http://")
	server.Close()

	result := testChecker().Check(context.Background(), host+"/test/app:v1", nil, nil)
	if result.Status != model.UpdateCheckFailed {
		t.Fatalf("status = %q", result.Status)
	}
	if result.Error == "" {
		t.Fatal("error is empty")
	}
}

func TestCheckInvalidImage(t *testing.T) {
	result := testChecker().Check(context.Background(), "not a reference", nil, nil)
	if result.Status != model.UpdateCheckFailed {
		t.Fatalf("status = %q", result.Status)
	}
	if !strings.Contains(result.Error, "invalid image reference") {
		t.Fatalf("error = %q", result.Error)
	}
}

func TestCheckCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result := testChecker().Check(ctx, "docker.io/library/nginx:latest", nil, nil)
	if result.Status != model.UpdateCheckFailed {
		t.Fatalf("status = %q", result.Status)
	}
	if result.Error == "" {
		t.Fatal("error is empty")
	}
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status model.UpdateStatus
		part   string
	}{
		{
			name:   "unauthorized",
			err:    &transport.Error{StatusCode: http.StatusUnauthorized},
			status: model.UpdateCheckFailed,
			part:   "authentication required",
		},
		{
			name:   "forbidden",
			err:    &transport.Error{StatusCode: http.StatusForbidden},
			status: model.UpdateCheckFailed,
			part:   "authentication required",
		},
		{
			name:   "not found",
			err:    &transport.Error{StatusCode: http.StatusNotFound},
			status: model.UpdateLocal,
			part:   "not found",
		},
		{
			name:   "server error",
			err:    &transport.Error{StatusCode: http.StatusInternalServerError},
			status: model.UpdateCheckFailed,
			part:   "HTTP 500",
		},
		{
			name:   "timeout",
			err:    context.DeadlineExceeded,
			status: model.UpdateCheckFailed,
			part:   "timed out",
		},
		{
			name:   "generic",
			err:    errors.New("connection reset"),
			status: model.UpdateCheckFailed,
			part:   "connection reset",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, message := classifyError(tt.err, "ghcr.io/acme/app:v1", "ghcr.io")
			if status != tt.status {
				t.Fatalf("status = %q", status)
			}
			if !strings.Contains(message, tt.part) {
				t.Fatalf("message = %q", message)
			}
		})
	}
}

func TestFindCredential(t *testing.T) {
	credentials := []model.RegistryCredential{
		{Host: "docker.io", Username: "hub", Password: "p1"},
		{Host: "GHCR.IO", Username: "gh", Password: "p2"},
	}

	if got := findCredential("index.docker.io", credentials); got == nil || got.Username != "hub" {
		t.Fatalf("docker hub match = %+v", got)
	}
	if got := findCredential("ghcr.io", credentials); got == nil || got.Username != "gh" {
		t.Fatalf("ghcr match = %+v", got)
	}
	if got := findCredential("quay.io", credentials); got != nil {
		t.Fatalf("unexpected match = %+v", got)
	}
}
