SHELL := /bin/bash

VERSION := $(shell cat VERSION)
GO_VERSION ?= 1.27.4
GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
GOFMT ?= $(shell command -v gofmt 2>/dev/null || echo $(HOME)/.local/go/bin/gofmt)
E2E_BROWSERS_PATH ?= $(HOME)/.cache/ms-playwright
CGO_ENABLED ?= 0
LDFLAGS := -s -w -X github.com/maxim/dockup/internal/version.Version=$(VERSION)
SPK_ARCHS ?= x86_64 aarch64
SPK_UNIVERSAL ?= 1
DOCKER_GROUP ?= root
export DOCKER_GROUP

.PHONY: tools web-deps web-build ensure-embed build test lint e2e dev-api dev-web spk validate-spk clean

tools:
	@if ! command -v go >/dev/null 2>&1 && [ ! -x "$(HOME)/.local/go/bin/go" ]; then \
		echo "Installing Go $(GO_VERSION) to $(HOME)/.local/go"; \
		mkdir -p "$(HOME)/.local" /tmp/dockup-go; \
		curl -fsSL -o /tmp/dockup-go/go.tar.gz "https://go.dev/dl/go$(GO_VERSION).linux-amd64.tar.gz"; \
		tar -C "$(HOME)/.local" -xzf /tmp/dockup-go/go.tar.gz; \
	fi
	@$(GO) version

web-deps:
	@cd web && if [ -f package-lock.json ]; then npm ci; else npm install; fi

web-build: web-deps
	@cd web && npm run build

ensure-embed:
	@mkdir -p internal/webui/dist
	@test -n "$$(ls -A internal/webui/dist)" || printf '<!doctype html><meta charset="utf-8"><title>DockUp</title><body>UI not built. Run: make build-web</body>\n' > internal/webui/dist/index.html

build: web-build
	@mkdir -p build
	CGO_ENABLED=$(CGO_ENABLED) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o build/dockup ./cmd/dockup

test: ensure-embed
	$(GO) test ./...
	@cd web && npm run test
	@cd web && npm run typecheck

lint: ensure-embed
	@out="$$($(GOFMT) -l cmd internal)"; if [ -n "$$out" ]; then echo "gofmt required:"; echo "$$out"; exit 1; fi
	$(GO) vet ./...
	@cd web && npm run lint
	@cd web && npm run typecheck

e2e: build
	@rm -rf build/e2e
	@cd web && PLAYWRIGHT_BROWSERS_PATH="$(E2E_BROWSERS_PATH)" npx playwright install chromium
	@cd web && PLAYWRIGHT_BROWSERS_PATH="$(E2E_BROWSERS_PATH)" npx playwright test

spk: web-build
	@mkdir -p build
	@set -e; \
	have_x86_64=0; have_aarch64=0; \
	for arch in $(SPK_ARCHS); do \
		case "$$arch" in \
			x86_64) \
				bin="build/dockup-x86_64"; \
				CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o "$$bin" ./cmd/dockup; \
				have_x86_64=1 ;; \
			aarch64) \
				bin="build/dockup-aarch64"; \
				CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o "$$bin" ./cmd/dockup; \
				have_aarch64=1 ;; \
			*) echo "Unsupported SPK architecture: $$arch" >&2; exit 1 ;; \
		esac; \
		DOCKER_GROUP="$(DOCKER_GROUP)" packaging/build-spk.sh "$$arch" "$$bin"; \
		DOCKER_GROUP="$(DOCKER_GROUP)" packaging/validate-spk.sh "$$arch"; \
	done; \
	if [ "$(SPK_UNIVERSAL)" = "1" ] && [ "$$have_x86_64" = "1" ] && [ "$$have_aarch64" = "1" ]; then \
		DOCKER_GROUP="$(DOCKER_GROUP)" packaging/build-spk.sh universal build/dockup-x86_64 build/dockup-aarch64; \
		DOCKER_GROUP="$(DOCKER_GROUP)" packaging/validate-spk.sh universal; \
	fi

validate-spk: spk

dev-api: ensure-embed
	$(GO) run ./cmd/dockup --fake-engine --port 8099

dev-web: web-deps
	@cd web && npm run dev

clean:
	rm -rf build internal/webui/dist web/dist
