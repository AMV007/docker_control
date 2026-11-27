package registry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"

	"github.com/maxim/dockup/internal/docker"
	"github.com/maxim/dockup/internal/model"
	"github.com/maxim/dockup/internal/version"
)

// checkTimeout bounds a single registry request.
const checkTimeout = 30 * time.Second

// Checker resolves registry manifest digests without pulling layers.
type Checker struct {
	log *slog.Logger
	now func() time.Time
}

// NewChecker creates a registry checker.
func NewChecker(logger *slog.Logger) *Checker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Checker{log: logger, now: time.Now}
}

// Check compares the registry digest of image with the local repo digests.
// Failures are reported in the result instead of a separate error.
func (c *Checker) Check(ctx context.Context, image string, localDigests []string, credentials []model.RegistryCredential) model.CheckResult {
	result := model.CheckResult{
		Status:    model.UpdateCheckFailed,
		CheckedAt: c.now().UTC(),
	}

	imageRef, err := docker.ParseImageRef(image)
	if err != nil {
		result.Error = "invalid image reference: " + err.Error()
		return result
	}
	if imageRef.Pinned {
		result.Status = model.UpdatePinned
		result.RemoteDigest = imageRef.Digest
		return result
	}

	ref, err := name.ParseReference(image, name.WithDefaultRegistry("index.docker.io"))
	if err != nil {
		result.Error = "invalid image reference: " + err.Error()
		return result
	}

	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	authenticator := authn.Anonymous
	if credential := findCredential(imageRef.Registry, credentials); credential != nil {
		authenticator = authn.FromConfig(authn.AuthConfig{
			Username: credential.Username,
			Password: credential.Password,
		})
	}

	descriptor, err := remote.Head(
		ref,
		remote.WithAuth(authenticator),
		remote.WithContext(checkCtx),
		remote.WithUserAgent("DockUp/"+version.Version),
	)
	if err != nil {
		result.Status, result.Error = classifyError(err, image, imageRef.Registry)
		c.log.Debug("registry check failed", "image", image, "registry", imageRef.Registry, "error", err)
		return result
	}

	result.RemoteDigest = descriptor.Digest.String()
	localDigest := docker.SelectRepoDigest(localDigests, image)

	switch {
	case localDigest == "":
		result.Status = model.UpdateLocal
		result.Error = "local image has no registry digest; build or pull it from a registry to compare versions"
	case localDigest == result.RemoteDigest:
		result.Status = model.UpdateUpToDate
	default:
		result.Status = model.UpdateAvailable
	}

	c.log.Debug("registry check finished",
		"image", image,
		"registry", imageRef.Registry,
		"status", result.Status,
		"local", localDigest,
		"remote", result.RemoteDigest,
	)
	return result
}

func findCredential(registry string, credentials []model.RegistryCredential) *model.RegistryCredential {
	want := normalizeHost(registry)
	for i := range credentials {
		if normalizeHost(credentials[i].Host) == want {
			return &credentials[i]
		}
	}
	return nil
}

func normalizeHost(host string) string {
	normalized := strings.ToLower(strings.TrimSpace(host))
	normalized = strings.TrimPrefix(normalized, "https://")
	normalized = strings.TrimPrefix(normalized, "http://")
	normalized = strings.TrimSuffix(normalized, "/")
	switch normalized {
	case "docker.io", "registry-1.docker.io", "index.docker.io":
		return "index.docker.io"
	default:
		return normalized
	}
}

func classifyError(err error, image, registry string) (model.UpdateStatus, string) {
	var transportErr *transport.Error
	if errors.As(err, &transportErr) {
		switch transportErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return model.UpdateCheckFailed, "authentication required for registry " + registry
		case http.StatusNotFound:
			return model.UpdateLocal, "image " + image + " was not found in registry " + registry
		default:
			return model.UpdateCheckFailed, fmt.Sprintf("registry %s returned HTTP %d", registry, transportErr.StatusCode)
		}
	}

	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return model.UpdateCheckFailed, "registry request timed out"
	case errors.Is(err, context.Canceled):
		return model.UpdateCheckFailed, "registry request was canceled"
	default:
		return model.UpdateCheckFailed, "check image " + image + " in " + registry + ": " + err.Error()
	}
}

// CredentialFor returns the configured credential for an image's registry.
func CredentialFor(image string, credentials []model.RegistryCredential) *model.RegistryCredential {
	ref, err := docker.ParseImageRef(image)
	if err != nil {
		return nil
	}
	return findCredential(ref.Registry, credentials)
}
