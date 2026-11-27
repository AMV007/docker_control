package docker

import (
	"fmt"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
)

// ImageRef is a parsed container image reference.
type ImageRef struct {
	Original   string `json:"original"`
	Registry   string `json:"registry"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Digest     string `json:"digest"`
	Pinned     bool   `json:"pinned"`
}

// ParseImageRef parses an image reference the way the Docker daemon does,
// defaulting to Docker Hub and the "latest" tag.
func ParseImageRef(raw string) (ImageRef, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ImageRef{}, fmt.Errorf("empty image reference")
	}

	ref, err := name.ParseReference(raw, name.WithDefaultRegistry("index.docker.io"))
	if err != nil {
		return ImageRef{}, fmt.Errorf("parse image reference %q: %w", raw, err)
	}

	out := ImageRef{
		Original:   raw,
		Registry:   ref.Context().RegistryStr(),
		Repository: ref.Context().RepositoryStr(),
	}

	switch typed := ref.(type) {
	case name.Tag:
		out.Tag = typed.TagStr()
	case name.Digest:
		out.Digest = typed.DigestStr()
		out.Pinned = true
	}
	return out, nil
}

// String returns the canonical registry/repository reference.
func (r ImageRef) String() string {
	return r.Registry + "/" + r.Repository
}

// SelectRepoDigest returns the local digest that belongs to the same
// repository as rawImage, or an empty string when none matches.
func SelectRepoDigest(digests []string, rawImage string) string {
	image, err := ParseImageRef(rawImage)
	if err != nil {
		return ""
	}
	want := normalizeRegistry(image.Registry) + "/" + image.Repository
	for _, item := range digests {
		parsed, err := ParseImageRef(item)
		if err != nil || parsed.Digest == "" {
			continue
		}
		if normalizeRegistry(parsed.Registry)+"/"+parsed.Repository == want {
			return parsed.Digest
		}
	}
	return ""
}

func normalizeRegistry(registry string) string {
	switch registry {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		return "index.docker.io"
	default:
		return registry
	}
}
