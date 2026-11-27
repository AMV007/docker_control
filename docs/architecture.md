# Architecture

## Overview

DockUp is a single Go binary with an embedded React SPA. It runs as the DSM package service, talks to the Docker engine over the Unix socket, and serves the UI and REST/SSE API on port 8099.

```mermaid
flowchart LR
    UI[React SPA] -->|REST + SSE| API[HTTP API]
    API --> RUN[Run manager]
    API --> STORE[(bbolt store)]
    RUN --> SCH[Scheduler]
    RUN --> UPD[Updater]
    RUN --> NOT[Notifiers]
    UPD --> ENG[Docker engine adapter]
    UPD --> REG[Registry checker]
    ENG -->|/var/run/docker.sock| DOCKER[Docker Engine]
    REG -->|HTTPS| REGISTRY[Registries]
    NOT --> DSM[synodsmnotify]
    NOT --> TG[Telegram]
    NOT --> WH[Webhook]
    SCH --> STORE
```

## Runtime topology

- `dockup` binary from `/var/packages/dockup/target/dockup`, built for the NAS CPU (`x86_64` or `aarch64`).
- Data: `/var/packages/dockup/var/dockup.db` (bbolt, 0600), log `/var/packages/dockup/var/dockup.log`. The `--data` flag overrides the database path; `--log` enables the 5 MB rotating file writer; demo mode defaults to `data/dockup.db`.
- Listener: `0.0.0.0:8099` (fixed). UI and API are same-origin, so no CORS.
- Service user: DSM package user `sc-dockup` with `run-as: package`. The local package requests no root, `join-groupname`, `tool` or `capabilities`; the administrator grants socket access after installation by adding `sc-dockup` to a dedicated `docker` group and making the socket group-owned by it. The spksrc draft still uses a provisional root-group fallback.
- The React build is embedded with `//go:embed`; no static files on disk except the binary. The theme preflight is a small external `/theme-preflight.js` asset so the strict CSP can keep `script-src 'self'`.
- `--fake-engine` replaces the Docker adapter with an in-memory fake seeded with a demo fleet (never used by the package). The seed lives in `internal/docker/fake/seed.go`; `cmd/dockup/demo.go` adds policies, checks, schedule settings and a previous run once, guarded by the `demo_seeded` metadata key. Registry checks use `fake.DemoCheck`.
- The demo fleet is a three-service `storefront` project (`storefront-web` outdated, `storefront-api` current, `storefront-db` current), an outdated `worker` whose health check always fails after recreation to exercise rollback, and an auto-remove `mailer` that reports a registry authentication failure and is unsafe to update.

## Layers and packages

```
cmd/dockup/              main, flags, signal handling, wiring
internal/model/          domain types, typed settings defaults/validation, Container, Policy, HistoryEntry, Run
internal/store/          bbolt persistence, migrations, retention
internal/docker/         Engine interface, Docker SDK adapter, image ref parsing
internal/docker/fake/    in-memory engine for tests and --fake-engine
internal/registry/       manifest digest checks, auth resolution
internal/updater/        recreate planner (pure), update pipeline, health/rollback
internal/scheduler/      schedule math, window math, tick loop
internal/notify/         dispatcher, DSM/Telegram/webhook channels, event formatting
internal/run/            run manager: serialization, progress events, run state
internal/httpapi/        routes, handlers, middleware, SSE
internal/auth/           password hash, sessions, rate limit
internal/logging/        rotating file writer (5 MB, three files)
```

Dependency direction: `cmd` → `httpapi`, `run`, `scheduler`; `run` → `updater`, `docker`, `registry`, `notify`, `store`; `updater` → `docker`, `store`, `notify` via interfaces. Domain packages never import `httpapi`.

## Domain types

- `Container`: ID, name, image reference, tag, state, health, image ID, repo digests, compose project/service, restart policy, networks, ports, mounts, labels, auto-remove, swarm, created time, last update time.
- `Policy`: keyed by container name; `AutoUpdate` bool, `Source` (`ui`, `label` or `default`), updated time. A stored UI policy wins; otherwise `dockup.enable=true|false` labels apply; unsafe containers are always reported as disabled.
- `Settings`: schedule, maintenance window, health timeout/settle, notifications, registries, retention.
- `UpdateStatus`: `unknown | up-to-date | available | check-failed | pinned | local`, with remote digest, error, checked time.
- `HistoryEntry`: see TZ FR-3.6.1, plus run ID and trigger.
- `Run`: ID, kind (`check`, `update`, `check-update`), trigger, started/finished, progress list, state.

## Docker engine adapter

`docker.Engine` is a narrow interface so the updater can be tested without Docker:

```go
Info(ctx) (Info, error)
List(ctx) ([]model.Container, error)
Inspect(ctx, name) (container.InspectResponse, error)
Pull(ctx, ref string, credential *model.RegistryCredential) (PullResult, error)
Create(ctx, spec CreateSpec) (id string, err error)
Start(ctx, id) error
Stop(ctx, id, timeout) error
Remove(ctx, id, removeVolumes bool) error
Rename(ctx, id, name) error
WaitHealthy(ctx, id, timeout, settle) error
```

The adapter exposes Docker SDK config types (`container.InspectResponse`, `container.Config`, `container.HostConfig`, `network.NetworkingConfig`) because the recreate planner must reproduce them exactly; Docker SDK types are not a perfect domain model and rewriting every field would risk losing configuration. `CreateSpec` bundles the three config structures and the container name; `PullResult` is domain-owned. The adapter is the only package that talks to the daemon.

`docker.MapInspect` converts an inspect response into `model.Container` (state, health, project labels, restart policy, networks, ports, mounts, unsafe flags). `docker.ParseImageRef` normalizes references (Docker Hub `library/` prefix, tags, digest pinning). `waitForHealth` is a separate pure-ish function with an injectable state reader, so health behavior is unit-tested without a daemon. `List` runs container inspections through a bounded pool of eight workers and deduplicates image inspections by image ID; this reduces wall time for large fleets but the Docker API still requires one inspect per container.

### Recreate planner (pure function)

Input: `container.InspectResponse` from inspect. Output: `CreateSpec` (Config, HostConfig, NetworkingConfig, name). Rules:

- Deep-copy `Config`; keep env, entrypoint, cmd, user, working dir, labels, exposed ports, volumes, healthcheck, stop signal/timeout.
- Copy `HostConfig` and normalize:
  - keep binds, port bindings, restart policy, resources, capabilities, security opts, sysctls, ulimits, devices/device requests, DNS, extra hosts, log config, tmpfs, network mode;
  - drop runtime-only fields that Docker rejects or that no longer apply;
  - reconstruct `Mounts` for named/anonymous volumes from inspect `Mounts` only when the target is not already covered by `Binds`, preserving volume names and read/write mode (anonymous volume data must survive).
- Build `NetworkingConfig.EndpointsConfig` from inspect `NetworkSettings.Networks`, preserving aliases, driver opts, IPAM config (static IPv4/IPv6) and links.
- Refuse when `HostConfig.AutoRemove` is true or the container is a Swarm task.
- Container name is preserved; recreation uses stop → rename old to `dockup-old-<name>-<unix>` → create new with original name → start.

### Update pipeline

```
inspect + build create spec (refuse auto-remove/Swarm/container-network)
  -> read local repo digests
  -> pull image (auth resolved by registry host)
  -> if image ID == container Image: finish skipped "up to date"
  -> capture desired running state
  -> persist update journal (original ID/name, backup name, running state)
  -> stop (if running) + rename old to <name>-dockup-old-<nanotime>
  -> disconnect networks where the old container holds a static IP
  -> create new with original name + start (if it was running)
  -> health check: HEALTHCHECK -> healthy; else running + settle
  -> success: remove old container (keep volumes) + clear journal
  -> failure: stop/remove new, reconnect static networks, rename old back, start old, clear journal
  -> write history + emit progress
```

The run manager serializes all checks and updates; a second start during an active run returns 409. Pull happens before any destructive step, so a pull failure leaves the container untouched. Skipped attempts (already up to date, unsupported container) are recorded in history with status `skipped`. Rollback and the stop/rename failure paths use a detached 30 s cleanup context so a canceled service context cannot strand a stopped/renamed container. The update journal is written before the first destructive step; startup calls `Updater.Recover`, which removes an incomplete new container, renames the backup back, starts the original when needed, and clears the journal. If Docker is unavailable, recovery returns an error and keeps the journal for the next start. The journal covers a SIGKILL or power loss between rename and health, which a cleanup context cannot. When a rollback itself fails, the returned error includes `rollback failed` and the history entry is `failed`; the journal remains for the next startup. Old image layers are not pruned (out of scope).

## Registry checker

- Parse the image reference with `github.com/google/go-containerregistry/name` (default registry `index.docker.io`).
- `remote.Head(ref)` fetches the manifest digest without pulling layers, with a 30 s timeout and a `DockUp/<version>` user agent.
- Auth resolution: exact registry host settings first (basic auth), otherwise anonymous. Docker Hub aliases (`docker.io`, `registry-1.docker.io`, `index.docker.io`) map to one credential. Docker Hub token flow is handled by `go-containerregistry`.
- Compare remote digest with the local digest selected by repository (`docker.SelectRepoDigest`). If no local repo digest exists, status is `local` with an explanation.
- Digest-pinned references (`@sha256:`) are `pinned` without a network request.
- Failures are classified from `transport.Error`: 401/403 → authentication required, 404 → image not found (`local`), other HTTP statuses and network/timeout errors → `check-failed`, each with a user-facing message.

## Scheduler

- Tick every 30 s with an injectable clock; the first tick runs immediately after startup.
- Persisted in `SchedulerState` (meta bucket): `lastRunAt`, `nextRunAt`, `lastRunSummary`, `lastResult` (`success | completed-with-errors | failed`). These fields are scheduler-only; the general last completed run is stored separately as `LastRun`.
- `NextRun(now, schedule, lastRun)` and `InWindow(at, schedule)` are pure and unit-tested:
  - daily: today at HH:MM, or tomorrow when the last run already covered today's slot;
  - interval: last run + interval, or now when the scheduler never ran;
  - window: a candidate outside the window moves to the next window start; windows may cross midnight; start is inclusive, end exclusive;
  - overdue candidates run on the first tick inside the window; if the window has closed, the run moves to the next window start.
- Settings are re-read every tick, so enable/disable and schedule edits apply without a restart.
- Auto-update runs only inside the window; manual "Run now" bypasses the window and does not reset the automatic schedule.
- State is written only when it changes; a run that finishes persists its completion time and the recomputed next run, so restart never duplicates a finished slot.

## Notifications

- `notify.Dispatcher` reads settings on every event, so channel toggles and credentials apply without a restart.
- Events: `update-installed`, `update-failed` (including rollbacks), `check-error`; event selection is applied before any channel is contacted. Test messages bypass the selection and the enabled toggle, but still need valid channel settings.
- `Format` produces one plain-text title/body and a container-name list per event; webhook payload is exactly `{event, title, message, timestamp, containers}` with an RFC3339 timestamp.
- DSM: `synodsmnotify -c SYNO.SDS.DockUp -t <title> @administrators <body>`; the path is resolved from the known DSM locations, then `PATH`. A missing command records a channel error and never affects the run.
- Telegram: `POST https://api.telegram.org/bot<token>/sendMessage` with `chat_id`, plain `text` (no parse mode, 4000-rune cap) and `disable_web_page_preview`.
- Webhook: JSON POST; `X-DockUp-Secret` is added only when configured. Non-2xx status is an error; the response body is not included in errors. Redirects are followed only when the target host stays the same; a cross-host redirect is not followed, so the secret cannot be forwarded to another origin.
- Each delivery has a 15 s timeout, runs sequentially, and failures are logged and kept in an in-memory per-channel status (`ok`, `error`, `lastAttempt`). They are never returned to the updater.
- Telegram tokens, webhook secrets and webhook URL queries/userinfo are redacted from errors before logging or status storage.

## Run manager and API

`internal/run` serializes all work, assigns run IDs, records progress, and bridges to SSE subscribers. It survives UI disconnects; state is queryable via `GET /api/runs/{id}`.

- One active run; another start returns 409. Finished runs are kept in memory (last 20), while history, check results and a general `LastRun` record are persisted.
- `LastRun` stores completion time, kind, trigger, result, summary and the names of containers with check/update problems. It is updated for manual, scheduled, update-all and run-now runs; `SchedulerState.last*` stays specific to automatic schedule math.
- Kinds: single check, check all enabled, single update, and check-update (all enabled, update only `available`). Manual actions use trigger `manual`; scheduled work uses `schedule`; `/api/run-now` uses `run-now` and bypasses the maintenance window.
- The scheduler calls `StartAndWait`; HTTP starts return 202 with the initial snapshot. On shutdown the manager rejects new starts, waits up to 35 s for the active run (rollback included), and the scheduler is stopped before the store closes.
- SSE sends `event: run` with the full current snapshot on start and after every step, plus heartbeat comments, and exits when the service context is canceled so shutdown is not blocked by an open browser stream. A reconnect receives the active snapshot immediately; finished runs are fetched with `GET /api/runs/{id}`. A 404 after a service restart marks the stale in-memory snapshot failed so the UI leaves the busy state.
- A successful update refreshes the stored check for that container to `up-to-date` with the pulled digest; skipped, failed and rolled-back updates leave the previous check untouched.
- Installed, failed/rolled-back and check-error events are sent after the run finishes; per-container failures do not abort the remaining containers.

### REST endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/api/session` | setup required / authenticated |
| POST | `/api/setup` | create password with the one-time setup token (only once) |
| POST | `/api/login` | password login |
| POST | `/api/logout` | clear session |
| POST | `/api/password` | change password, invalidate sessions |
| GET | `/api/overview` | counts, scheduler state, docker info, version; `?containers=false` skips the container list |
| GET | `/api/containers` | list + statuses |
| GET | `/api/containers/{name}` | detail + recent history |
| PATCH | `/api/containers/{name}` | auto-update policy |
| POST | `/api/containers/{name}/check` | check one |
| POST | `/api/containers/{name}/update` | update one |
| POST | `/api/check` | check all enabled |
| POST | `/api/update-all` | check + update enabled containers with `available` status |
| POST | `/api/run-now` | full scheduled run now |
| GET | `/api/runs/{id}` | run snapshot |
| GET | `/api/events` | SSE stream of run progress |
| GET | `/api/history` | paginated history (`container`, `status`, `limit`, `offset`) |
| GET | `/api/history/{id}` | history entry |
| GET/PUT | `/api/settings` | settings (secrets masked) |
| POST | `/api/settings/test/{dsm\|telegram\|webhook}` | send test |
| POST | `/api/registries/test` | registry check |

All endpoints except `session`, `setup`, `login` and `health` require auth. Mutations require `X-DockUp-Request: 1`, JSON content type and same-origin.

Run starts return 202, 409 when a run is active, 404 for an unknown container/run, and 400 for a missing/invalid target. `GET /api/events` streams the active run and sends a heartbeat; clients reconnect after drops and reload state from the run snapshot.

- `GET /api/overview` returns version/demo/timezone/uptime/data paths, Docker connectivity and version, counts (total/enabled/updates available/problems), scheduler state, the general last completed run, and in-memory notification channel status. It stays 200 with `docker.connected=false` plus an error when Docker is down. With `containers=false`, it skips the container list and returns zero container counts, which the dashboard uses to avoid a duplicate list call; the full mode computes counts for API clients. The problem predicate is current `check-failed`, `unhealthy`/`dead` state, or a name in the last completed run's problem list that still maps to a current container.
- `GET /api/containers` includes a `problem` boolean per container using that same predicate, so cards and filters cannot drift.
- `timeZone` prefers the configured IANA location or a valid `TZ`/`/etc/timezone`/`/etc/localtime` zone; `Local` remains a label, and the UI falls back to the timestamp offset.
- `GET /api/containers` merges Docker inventory with stored policies, checks, latest history time and the problem flag. Responses use `{"containers":[...]}`; detail uses `{"container":...,"history":[...]}`. Containers without a stored check, or with an empty stored status, are normalized to `check.status=unknown` rather than returning an empty status, so the UI always has a valid badge state.
- `PATCH /api/containers/{name}` accepts `{"autoUpdate":bool}`. Unsafe containers return 409; the stored policy source is `ui`.
- `PUT /api/settings` validates the full settings document; blank or `"********"` secrets keep the stored value. Field errors are returned as `fields`. GET/PUT always return masked secrets.
- `POST /api/registries/test` accepts `{image, host?, username?, password?}`, uses saved credentials when request credentials are absent, and returns `{ok,status,remoteDigest?,error?}`. An explicit image is required because a credential alone has no repository.
- `POST /api/settings/test/{dsm|telegram|webhook}` bypasses the channel enabled toggle, sends a test event and returns 502 with the redacted error on failure.

## Persistence (bbolt)

Buckets:

- `meta`: password hash, session secret and epoch, schema version, general last run, scheduler timestamps, active update journal.
- `policies`: key = container name → Policy.
- `history`: key = big-endian sequence → HistoryEntry; newest-first pagination uses the sequence cursor and a full filtered scan, with no separate time index; prune to 1000.
- `settings`: single JSON document.
- `checkcache`: key = container name → last check status/digest/error.

All writes happen in bbolt transactions. The database file is created with 0600; the var directory is 0700.

## Auth and security

- Password: bcrypt (cost 12), minimum 10 characters (runes) and at most 72 bytes. First-run setup is atomic: only one concurrent request can create the password, and success issues a session cookie immediately. Setup also requires a one-time token stored at `<data dir>/setup.token` with mode 0600; the application creates it while no password exists, removes it after setup or when a password already exists, and logs only its path. The setup endpoint returns 403 `invalid_setup_token` for a missing/wrong token and 503 `setup_token_unavailable` when no token service is configured.
- Session token: base64url claims `{epoch, issuedAt}` plus an HMAC-SHA256 signature using a 32-byte secret stored in `meta`. Lifetime is 30 days. Password change and logout advance a persisted session epoch, invalidating every existing cookie; password change issues one fresh cookie for the current browser.
- Cookie: `dockup_session`, `HttpOnly`, `SameSite=Lax`, `Path=/`, `Max-Age` 30 days. `Secure` is set when the request is TLS, when `X-Forwarded-Proto: https` is present (DSM reverse proxy), or when `Config.SecureCookies` is on.
- Login rate limit: 5 failures per minute per client IP using a sliding window, 429 with `Retry-After`. `X-Forwarded-For` is trusted only when the direct peer is loopback (reverse proxy); otherwise the socket address is used.
- CSRF: every mutation requires `X-DockUp-Request: 1`; when `Origin` is present it must match the request host. This also applies to login and setup. Protected routes require a valid session first (401), then the CSRF checks (403).
- `GET /api/session` is public and returns `{authenticated, setupRequired, version, demo, timeZone}`; `GET /api/health` stays public and unauthenticated. A protected request with an expired or invalid session returns 401; the SPA clears its auth state and redirects to Login with the current path in `next`.
- JSON handlers require `Content-Type: application/json`, reject unknown fields, limit bodies to 1 MB and accept exactly one object. Errors use `{error, code, fields?}`.
- Secrets (Telegram token, registry passwords, webhook secret) are stored in bbolt, never returned by the API (masked as `"********"`), never logged. The setup token is file-backed, not stored in the database or returned by any endpoint.
- The HTTP server sets `ReadHeaderTimeout` 10 s, `ReadTimeout` 30 s, `IdleTimeout` 60 s and a 1 MiB header limit; it intentionally has no write timeout because `/api/events` is a long-lived SSE stream. Every response carries `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'`, plus `nosniff`, `DENY` framing and `no-referrer`.
- The service runs as the unprivileged `sc-dockup` package user with administrator-granted `docker` group membership; the attack surface is limited to the fixed API, Docker operations needed by the updater, and outbound notifications. No shell is used except `synodsmnotify` with fixed arguments.
- Container names are validated against Docker's name grammar.

## Frontend

- React 19 + TypeScript + Vite, React Router, a typed fetch client, and plain CSS with design tokens (light/dark/system).
- `web/src/app` holds providers, route guards, the shell and navigation; `web/src/components` the shared controls; `web/src/components/containers` the dashboard pieces; `web/src/hooks` dashboard data and SSE state; `web/src/lib` formatting/status helpers; `web/src/screens` the routed screens; `web/src/api` the client and response types.
- `AuthProvider` bootstraps `/api/session`, owns setup/login/logout and gates routes. Setup requires the token field; `LoginGate` honors a safe allowlisted `next` path after login; the login form shows the server rate-limit countdown.
- `api/client.ts` sends JSON, adds `X-DockUp-Request: 1` to mutations, includes the session cookie, maps status/code/fields/`Retry-After` into `ApiError`, and invokes a registered unauthorized handler on 401 from protected endpoints. `AuthProvider` clears the session so `ProtectedLayout` redirects to Login with `next` preserved.
- Theme is persisted in `localStorage`, applied by a small preflight script before React renders, and follows OS changes through `useSyncExternalStore`. The UI uses `data-theme` tokens and supports 360 px. Bright dark-theme accent fills switch to dark ink through `--on-accent`/`--on-danger`; native checkboxes use `--control-accent` to keep their check marks legible.
- The app shell provides a skip link, primary navigation, demo banner, theme toggle and account menu. All routed screens are implemented; Settings is a real tabbed screen rather than a placeholder.
- The Containers dashboard loads `/api/overview?containers=false` and `/api/containers` with `Promise.allSettled`, then keeps one container array for summary counts, search and filters. It computes the total/enabled/updates/problems cards from that array using `isProblem` (server `problem` plus the last-run name fallback), so the Problems card and filter agree; the full overview counts remain available to API clients. A failed overview keeps the list with a scoped warning; only a failed containers request is a screen error. Reloads use a request sequence so stale responses cannot win. Policy changes are optimistic with rollback and a toast; row actions open a confirmation that explains restart/manual-pull behavior. The table groups by compose project and becomes per-container cards below 1024 px; from 1024–1139 px the Last update column is hidden so actions remain on screen.
- `useRunStream` owns the single EventSource connection, takes the active snapshot on subscribe, fetches the known run after reconnect, and invokes start/finish callbacks. A 404 marks a lost run failed, a stale fetch cannot overwrite a newer run, and a finished run reloads the dashboard; the progress drawer stays non-modal and only enables Close after completion. The drawer summary and activity log are live regions.
- A container row opens a full-height side panel (`Dialog` variant `panel`). It fetches `GET /api/containers/{name}` for a fresh inspect, shows image IDs/digests, state, networks/ports/mounts, labels and the last five history entries, and allows the policy toggle plus Check/Update actions. It refreshes when a run finishes and shows live activity for that container.
- `HistoryScreen` queries `/api/history` with the container/status filters and 20-entry pages. Container options come from the live inventory plus the current page, so deleted containers already in view remain selectable. Entry rows open a details dialog with digests, image IDs, message, trigger and duration; SSE finish events refresh the current page.
- `SettingsScreen` loads settings and the fast overview (`containers=false`) with `Promise.allSettled`, keeps a deep-cloned baseline for dirty detection, and maps validation fields to tabs. All five panels stay mounted and are toggled with `hidden`, so every tab's `aria-controls` resolves; below 540 px the tab strip wraps instead of scrolling. Notification tests first persist dirty settings. Registry tests require an image and send saved credentials unless the entry has unsaved changes. Password change keeps this browser signed in; logout-all bumps the session epoch and returns to Login. About combines overview runtime data with the session fallback.
- Accessibility baseline: labeled fields, a skip link, visible focus, keyboard tablists and an account menu that moves focus to its item and restores it on Escape, a dialog focus trap that also recovers focus from outside the dialog, non-color status text, AA light/dark contrast tokens, mobile table headers kept in the accessibility tree, 28 px toast controls, and reduced-motion support.
- Server state is the source of truth; screens fetch through the API client. Only the short-lived per-row checking/updating badge and optimistic policy toggle are local until the next refresh. SSE drives live run progress; on reconnect the run snapshot is fetched.
- No global state library; auth/session, theme and toasts live in small contexts, while dashboard/run state is local to the Containers screen.

## Packaging (SPK)

```
packaging/
  INFO                     package metadata template (dockup, version + revision, arch, admin port, DSM app)
  PACKAGE_ICON.PNG         72x72 Package Center icon
  PACKAGE_ICON_256.PNG     256x256 Package Center icon
  conf/privilege           run-as package, sc-dockup only (no root/group/capability request)
  conf/resource            registers port_conf/dockup.sc with DSM
  port_conf/dockup.sc      firewall / port-forwarding declaration for 8099/tcp
  ui/                      DSM main-menu config and 16-256 px icons
  scripts/                 preinst, postinst, preuninst, postuninst, preupgrade, postupgrade, start-stop-status
  icons/generate.py        reproducible stdlib-only PNG generator
  launcher/dockup          CPU-selecting launcher for the universal package
  SPK_REV                  local package revision (2)
  build-spk.sh             assemble package.tgz and an architecture-specific or universal SPK
  validate-spk.sh          structure, permissions, metadata, icons, version/arch checks
```

- The SPK root contains `INFO`, both `PACKAGE_ICON*.PNG`, `conf/`, `scripts/` and `package.tgz`. The outer `.spk` is an uncompressed POSIX tar; only `package.tgz` is gzip-compressed. `INFO.version` is `$(VERSION)-3` (`0.1.0-3`), because Package Center expects a package revision. The SPK is unsigned; README explains DSM trust settings and the manual-install warning. The source repository is MIT licensed; no separate license agreement is embedded in the SPK.
- `package.tgz` contains the static `CGO_ENABLED=0` `dockup` binary, `ui/config`, the seven main-menu icons, and `port_conf/dockup.sc`. In the universal package, `dockup` is a small POSIX launcher and the payload carries `dockup-x86_64` plus `dockup-aarch64`; the launcher `exec`s the matching binary based on `uname -m`. The UI must not be placed at the SPK root: `dsmuidir="ui"` in INFO links the extracted package target directory into DSM.
- DSM main-menu integration uses `dsmuidir="ui"`, `dsmappname="SYNO.SDS.DockUp.Application"`, `adminprotocol`/`adminport` and `ui/config` with `type: "url"`, `protocol: "http"`, `port: "8099"`, `url: "/"` and `allUsers: true`.
- `conf/resource` declares `port-config` with `port_conf/dockup.sc`, which exposes DockUp 8099/tcp to DSM firewall and port-forwarding rules.
- Scripts are POSIX `sh`, executable, and use `$SYNOPKG_PKGDEST`, `$SYNOPKG_PKGPORT`, `$SYNOPKG_PKGNAME` and `$SYNOPKG_PKGVAR` (falling back to `/var/packages/dockup/var`). They run as `sc-dockup`; install/upgrade scripts chown the var directory only when invoked as root. `start-stop-status` warns when the Docker socket is unavailable or not writable by the service user, but still starts so boot ordering or a late Container Manager start cannot leave the package stopped; it writes a PID file, waits up to 20 s for `/api/health`, and returns DSM status codes 0/1/3. It accepts a PID only when `/proc/<pid>/cmdline` (or the `ps` fallback) still contains the DockUp binary, so PID reuse cannot produce a false running status. Health checks use curl or wget, and fail closed when neither exists instead of declaring success. Start waits up to 20 s for health; on timeout it sends TERM, waits up to 45 s, sends KILL, waits, and removes the PID file. Stop sends TERM, waits up to 55 s, escalates to KILL, verifies the process is gone and returns a failure if it is still alive. The start command never passes `--fake-engine`, which the validator enforces.
- Data and logs stay under `/var/packages/dockup/var/`; upgrade and uninstall scripts do not delete them. The packaged start command passes `--log`; `internal/logging.RotatingWriter` rotates at 5 MB and keeps the current file plus two backups (three files total). A failed close or reopen clears the descriptor, and the next write retries opening the active path instead of writing to a closed file; a failed backup/current rename leaves the existing file open and retries on the next write. Log and PID files are created with mode 0600.
- `./build.sh` is a thin local wrapper around `make tools` and `make spk`; it defaults to both supported architectures plus the universal package, accepts `x86_64`, `aarch64`, `all` and `--clean`, and prints the package hashes. `make spk` builds the frontend once, cross-compiles static binaries for `x86_64` (`GOARCH=amd64`) and `aarch64` (`GOARCH=arm64`), and assembles `build/dist/dockup-<version>-<rev>-<arch>.spk` for each. With both selected, it also assembles `dockup-<version>-<rev>-universal.spk`; `SPK_UNIVERSAL=0` disables that package, and `SPK_ARCHS` narrows the separate set. The local arch labels map to the Synology package-platform lists, not a single CPU string: `x86_64` → all DSM 7.2 x64 platforms (`apollolake`, `geminilake`, `r1000`, `v1000`, ...), and `aarch64` → `rtd1296 rtd1619b armada37xx`; the universal package uses the union. ARMv7 is not built because Synology Container Manager is not available for 32-bit ARM models. `build-spk.sh` reads the local revision from `packaging/SPK_REV`, writes the platform list to `INFO.arch`, the revision to `INFO.version`, and an unprivileged `conf/privilege` with only the `sc-dockup` package user; it never writes `run-as: root`, `join-groupname`, `tool` or `capabilities`. `make validate-spk` checks the exact list, the non-root package-user privilege, the absence of privileged groups/capabilities, ELF machine type, version, icons, UI/port configuration, uncompressed outer archive and absence of the fake engine in lifecycle scripts. Cross-compiled binaries cannot be executed on the build host, so the validator reads the ELF header and an embedded version string instead of running them; the universal launcher is additionally exercised with `dockup --version` when the build host matches x86_64.

### SynoCommunity spksrc draft

`spksrc/` is a staging overlay for a future `SynoCommunity/spksrc` pull request, not part of the local SPK build:

```
spksrc/cross/dockup/Makefile          Go cross build from the GitHub tag archive
spksrc/spk/dockup/Makefile            DSM 7.2 package metadata and service variables
spksrc/spk/dockup/src/service-setup.sh
spksrc/spk/dockup/src/icon.png
spksrc/cross/dockup/PLIST.auto
spksrc/spk/dockup/PLIST.auto
spksrc/README.md                      copy/build/root-socket instructions
```

The cross Makefile downloads `v$(PKG_VERS).tar.gz` from `https://github.com/AMV007/docker_control/archive/refs/tags`, builds `web/` with `native/nodejs-22` (`npm ci --include=dev`, `npm run build`), then runs a custom `COMPILE_TARGET` with `go build $(GO_BUILD_ARGS) ./cmd/dockup` (`GO_BIN_DIR` and the `internal/version.Version` ldflag are in `GO_BUILD_ARGS`). The custom target keeps `./cmd/dockup` last because spksrc appends `-buildvcs`/`-ldflags` after `GO_BUILD_ARGS`. The package Makefile sets `REQUIRED_MIN_DSM=7.2`, rejects ARMv5/ARMv7/i686/PPC, uses port 8099 and `SERVICE_USER=auto`; the service command runs `target/bin/dockup --port 8099 --data .../var/dockup.db --log .../var/dockup.log`. Spksrc generates `conf/privilege`, the port/firewall resource and the DSM main-menu config; the overlay does not carry the local `packaging/` copies.

The draft sets `SYSTEM_GROUP=root` by default so `sc-dockup` can access a root-owned `/var/run/docker.sock`; `DOCKER_GROUP=docker` can override it. This is not approved for publication: DSM 7 blocks root run-as for unsigned packages, and `join-groupname: root` still needs maintainer review and a real DSM test. The public source needs a `v0.1.0` tag before the spksrc build can download it; the GitHub archive extracts as `docker_control-0.1.0`, and `cross/dockup/digests` must be generated after the tag is published.

## Testing strategy

- Go unit tests: planner (fixtures of inspect JSON with volumes/networks/ports), scheduler (table-driven clock cases incl. midnight windows), registry (in-memory registry from `go-containerregistry`), auth including setup-token and session-expiry paths, store, update journal/startup recovery, notifiers (httptest, including cross-host redirect refusal), API handlers (fake engine), webui fallback, log rotation/reopen failure and a 200-container list timing check.
- Fake engine: scripted pull/create/start/health failures to exercise success, up-to-date, rollback, rollback failure, stopped container, unsafe container, compose labels.
- Frontend: Vitest + Testing Library for auth flows (including 401 expiry redirect), theme, API/client errors, setup token, problem predicate/count consistency and base components; Playwright E2E in `web/playwright/` (config `web/playwright.config.ts`) against a fresh seeded backend with `--fake-engine`, covering setup with the token file, login, list, toggle, check, update, rollback display, history, settings, theme and a 360 px mobile viewport. `make e2e` builds the binary, resets `build/e2e/`, starts the server on 8098, installs Chromium into `E2E_BROWSERS_PATH` when needed and runs the suite serially; the test reads `../build/e2e/setup.token`.
- SPK: `validate-spk.sh` checks archive layout, the uncompressed outer tar, executable bits, INFO fields including the `0.1.0-3` revision, the Synology platform list, the non-root unprivileged package metadata, ELF architecture, icons, UI/port configuration and the absence of `--fake-engine` in lifecycle scripts; all scripts pass `sh -n`. For the universal package it also checks both cross-compiled binaries, the launch script and the union platform list. The lifecycle was also exercised locally with a temporary Docker socket (start, health, crash status, stop, restart). The ARM64 variant is cross-compiled and structurally validated here; installation still requires matching hardware.
- spksrc draft: `make -n -C spk/dockup ARCH=x64 TCVERSION=7.2 spk-stage2` and the `cross/dockup` cross-stage2 dry-run parsed against a local sparse checkout and produced the expected `INFO`, `conf/privilege` (`join-groupname: root`), generated service scripts, frontend command, `go build` command and install path. The service setup passes `sh -n`. A local-mirror `spk-stage2` build produced both architecture packages; the official `v0.1.0` archive, digests and DSM install still need a build host/NAS.
- Real-Docker E2E script (`scripts/e2e-docker.sh`) is provided for a machine with Docker: starts a local registry, publishes two versions of a health-checked image, starts one selected and one unselected container, runs a real check and update through DockUp, then asserts the new image, environment, labels, port binding and named volume, plus that the unselected container stayed on the old image. It is syntax-checked here (`sh -n`) but not runnable in this environment (no Docker).

## Where to make a change

- Add a container field to the UI → `internal/docker` mapping → `internal/model` → `web/src/api/types.ts` → list/details components.
- Change update behavior → `internal/updater` (+ planner tests).
- Add a notification channel → implement `notify.Notifier`, register in `internal/notify`, add settings + a test button.
- Change schedule semantics → `internal/scheduler` pure functions and TZ FR-3.4.x.
- Add an API endpoint → handler in `internal/httpapi`, types in `web/src/api`, then the screen.
- Change packaging → `packaging/` and README install section.
