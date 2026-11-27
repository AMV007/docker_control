# DockUp

Native Synology DSM 7.2 package for scheduled Docker container updates with per-container opt-in, health-checked rollback, notifications and history.

DockUp shows every container from Container Manager — standalone and compose Projects — checks registries for newer images, updates only the containers you tick, waits for the new container to become healthy, and automatically restores the previous container if it does not.

## Features

- Container dashboard with update status, state, health, project grouping, search and filters.
- Opt-in auto-update per container (including Project containers, updated individually).
- Registry digest checks without pulling layers; Docker Hub, GHCR and private registries with basic auth.
- Scheduled runs: interval or daily time, maintenance window, deferred runs, "Check now" / "Run now".
- Safe recreation with full configuration preservation and automatic rollback on failed health checks.
- Notifications: DSM notification center, Telegram, generic webhook.
- Update history with filters and per-container details.
- Single static binary with embedded web UI, no cloud dependency.

## Tech stack

- Backend: Go (stdlib HTTP, `log/slog`), Docker SDK, `go-containerregistry`, bbolt.
- Frontend: React 19, TypeScript, Vite, React Router, plain CSS.
- Packaging: Synology SPK (DSM 7.2, x86_64).

## Repository layout

```
cmd/dockup/         service entry point
internal/           backend packages (see docs/architecture.md)
web/                React app
packaging/          SPK metadata, lifecycle scripts, UI registration and validation
docs/               requirements, screens, architecture, status, memory
scripts/            real-Docker E2E helper
```

## Development

Prerequisites: Linux, Node.js 20+, Go 1.26+. Docker is optional (needed only for the real-Docker E2E script).

```sh
make tools     # checks/installs local Go toolchain if needed (see Makefile)
make dev-api   # backend on :8099 with --fake-engine
make dev-web   # Vite dev server with API proxy
make test      # Go + Vitest + frontend type checks
make lint      # go vet, gofmt check, ESLint, tsc
make build     # static binary + embedded UI in build/
make e2e       # Playwright against the seeded fake engine
make spk       # build/dist/dockup-<version>-x86_64.spk
make validate-spk  # rebuild and validate the SPK structure and metadata
```

Run without Docker using the seeded fake engine:

```sh
./build/dockup --fake-engine --port 8099
```

Demo mode stores its database in `data/dockup.db`. Use `--data /path/to/dockup.db` to override it. The first browser visit asks for an admin password (minimum 10 characters); there is no default password.

`--fake-engine` seeds five containers (a three-service storefront project, a worker that always fails its post-update health check, and an unsafe auto-remove mailer), deterministic registry checks, auto-update policies, schedule settings and a previous run. Every response is marked `demo: true` and the UI shows the demo banner.

`make e2e` starts a fresh demo instance on port 8098, resets `build/e2e/`, and runs Playwright against Chromium. The browser is downloaded once into `$HOME/.cache/ms-playwright`; override `E2E_BROWSERS_PATH` if browsers live elsewhere. It covers setup, login, listing, policy toggles, checks, a successful update, a rolled-back update, history, settings, themes and the 360 px mobile layout.

### Real-Docker E2E

`scripts/e2e-docker.sh` is for a disposable machine with a reachable Docker daemon. It builds a local `registry:2`, publishes two versions of a tiny health-checked image, starts one selected and one unselected container, runs a real check and update through DockUp, then asserts the image ID, environment, labels, port and named volume were preserved and that the unselected container stayed untouched. It needs the repository build prerequisites plus Docker, and uses ports 5001, 18080 and 8097. Override them with `DOCKUP_E2E_REGISTRY_PORT`, `DOCKUP_E2E_APP_PORT`, `DOCKUP_E2E_PORT` and the password with `DOCKUP_E2E_PASSWORD`.

## Install on Synology

Prerequisite: DSM 7.2 on x86_64 with Docker or Container Manager installed and its socket available at `/var/run/docker.sock`.

1. Build `dockup-<version>-x86_64.spk` with `make spk` (or download it from `build/dist/`).
2. DSM → Package Center → Settings → set the trust level to allow packages from any publisher (the SPK is not signed by Synology).
3. Package Center → Manual Install → choose the `.spk` → agree to the unsigned-package warning.
4. Open DockUp from the DSM main menu (or `http://<nas>:8099`) and create the admin password.
5. Tick the containers to keep updated and set a schedule/window in Settings.

Package Center can start, stop and report the service. On an upgrade, the database and logs under `/var/packages/dockup/var/` are preserved. Runtime logs are written to `/var/packages/dockup/var/dockup.log` and rotated at 5 MB, keeping three files; the database is `/var/packages/dockup/var/dockup.db`. The packaged service always starts without `--fake-engine`.

## Security

- The service runs as root to access `/var/run/docker.sock`; the web UI is protected by a password (bcrypt), rate-limited login, signed HttpOnly session cookies and CSRF checks.
- Bind the port to your LAN only or put DockUp behind the DSM reverse proxy with HTTPS. Do not expose port 8099 to the internet.
- Secrets (Telegram token, registry passwords, webhook secret) are stored in a 0600 database and never returned by the API.

See [docs/architecture.md](docs/architecture.md) for internals, [docs/TZ.md](docs/TZ.md) for requirements and [docs/verification.md](docs/verification.md) for verification evidence and the remaining NAS checks.
