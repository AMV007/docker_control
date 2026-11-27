package docker

import (
	"strings"
	"testing"
)

func TestParseImageRef(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)

	tests := []struct {
		name     string
		raw      string
		registry string
		repo     string
		tag      string
		digest   string
		pinned   bool
		wantErr  bool
	}{
		{
			name:     "official image",
			raw:      "nginx",
			registry: "index.docker.io",
			repo:     "library/nginx",
			tag:      "latest",
		},
		{
			name:     "official with tag",
			raw:      "nginx:1.27",
			registry: "index.docker.io",
			repo:     "library/nginx",
			tag:      "1.27",
		},
		{
			name:     "user image",
			raw:      "linuxserver/plex:latest",
			registry: "index.docker.io",
			repo:     "linuxserver/plex",
			tag:      "latest",
		},
		{
			name:     "custom registry",
			raw:      "ghcr.io/acme/web:v1.2.3",
			registry: "ghcr.io",
			repo:     "acme/web",
			tag:      "v1.2.3",
		},
		{
			name:     "registry with port",
			raw:      "registry.local:5000/team/app",
			registry: "registry.local:5000",
			repo:     "team/app",
			tag:      "latest",
		},
		{
			name:     "digest pinned",
			raw:      "alpine@" + digest,
			registry: "index.docker.io",
			repo:     "library/alpine",
			digest:   digest,
			pinned:   true,
		},
		{
			name:    "empty",
			raw:     "   ",
			wantErr: true,
		},
		{
			name:    "invalid",
			raw:     "not a reference",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, err := ParseImageRef(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", ref)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ref.Registry != tt.registry {
				t.Errorf("registry = %q, want %q", ref.Registry, tt.registry)
			}
			if ref.Repository != tt.repo {
				t.Errorf("repository = %q, want %q", ref.Repository, tt.repo)
			}
			if ref.Tag != tt.tag {
				t.Errorf("tag = %q, want %q", ref.Tag, tt.tag)
			}
			if ref.Digest != tt.digest {
				t.Errorf("digest = %q, want %q", ref.Digest, tt.digest)
			}
			if ref.Pinned != tt.pinned {
				t.Errorf("pinned = %v, want %v", ref.Pinned, tt.pinned)
			}
			if ref.Original != tt.raw {
				t.Errorf("original = %q, want %q", ref.Original, tt.raw)
			}
		})
	}
}
