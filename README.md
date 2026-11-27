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
- Frontend: React 19, TypeScript, Vite, TanStack Query, plain CSS.
- Packaging: Synology SPK (DSM 7.2, x86_64).

## Repository layout

```
cmd/dockup/         service entry point
internal/           backend packages (see docs/architecture.md)
web/                React app
packaging/          SPK build and DSM scripts
docs/               requirements, screens, architecture, status, memory
scripts/            helper scripts (SPK validation, real-Docker E2E)
```

## Development

Prerequisites: Linux, Node.js 20+, Go 1.22+. Docker is optional (needed only for the real-Docker E2E script).

```sh
make tools     # checks/installs local Go toolchain if needed (see Makefile)
make dev-api   # backend on :8099 with --fake-engine
make dev-web   # Vite dev server with API proxy
make test      # Go + Vitest + frontend type checks
make lint      # go vet, gofmt check, ESLint, tsc
make build     # static binary + embedded UI in build/
make e2e       # Playwright against the fake engine
make spk       # build/dist/dockup-<version>-x86_64.spk
```

Run without Docker using the seeded fake engine:

```sh
./build/dockup --fake-engine --port 8099
```

Demo mode stores its database in `data/dockup.db`. Use `--data /path/to/dockup.db` to override it. The first browser visit asks for an admin password (minimum 10 characters); there is no default password.

## Install on Synology

1. Download `dockup-<version>-x86_64.spk` from `build/dist/`.
2. DSM → Package Center → Settings → set the trust level to allow packages from any publisher (the SPK is not signed by Synology).
3. Package Center → Manual Install → choose the `.spk` → agree to the unsigned-package warning.
4. Open DockUp from the DSM main menu (or `http://<nas>:8099`) and create the admin password.
5. Tick the containers to keep updated and set a schedule/window in Settings.

Logs: `/var/packages/dockup/var/dockup.log`. Data: `/var/packages/dockup/var/dockup.db`.

## Security

- The service runs as root to access `/var/run/docker.sock`; the web UI is protected by a password (bcrypt), rate-limited login, signed HttpOnly session cookies and CSRF checks.
- Bind the port to your LAN only or put DockUp behind the DSM reverse proxy with HTTPS. Do not expose port 8099 to the internet.
- Secrets (Telegram token, registry passwords, webhook secret) are stored in a 0600 database and never returned by the API.

See [docs/architecture.md](docs/architecture.md) for internals and [docs/TZ.md](docs/TZ.md) for requirements.
