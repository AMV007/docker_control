SHELL := /bin/bash

VERSION := $(shell cat VERSION)
GO_VERSION ?= 1.27.4
GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
GOFMT ?= $(shell command -v gofmt 2>/dev/null || echo $(HOME)/.local/go/bin/gofmt)
E2E_BROWSERS_PATH ?= $(HOME)/.cache/ms-playwright
CGO_ENABLED ?= 0
LDFLAGS := -s -w -X github.com/maxim/dockup/internal/version.Version=$(VERSION)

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

spk: build
	@packaging/build-spk.sh

validate-spk: spk
	@packaging/validate-spk.sh

dev-api: ensure-embed
	$(GO) run ./cmd/dockup --fake-engine --port 8099

dev-web: web-deps
	@cd web && npm run dev

clean:
	rm -rf build internal/webui/dist web/dist
