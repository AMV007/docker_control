# Memory

## Environment

- Development runs in a Linux container (no systemd, no Docker CLI, no `/var/run/docker.sock`).
- Node.js 22 and npm 10 are available. Go is not preinstalled; `make tools` downloads Go 1.27.4 to `$HOME/.local/go` (no sudo). `make` picks it up even when it is not on `PATH`.
- `shellcheck`, `docker` and DSM tooling are absent. Packaging validation uses `sh -n` and a custom structure validator; real-Docker E2E is a script the user or CI can run elsewhere.
- The only DSM available is the user's NAS (DSM 7.2 x86_64). The x86_64 package is installed by the user; the aarch64 package is cross-compiled and structurally validated here, but not installed on ARM hardware.

## Decisions

- 2026-11-27: Target DSM 7.2 x86_64 and aarch64; the x86_64 package is the user's primary target, while the ARM64 variant is built and validated in local builds. ARMv7 is excluded because Synology Container Manager ships only x86_64 and armv8 packages, and the older Docker package is x86_64-only.
- 2026-11-27: Implement our own updater via the Docker Engine API instead of wrapping Watchtower (user choice: no extra container, full control over progress and rollback).
- 2026-11-27: Auto-update is opt-in per container via checkboxes; Containers Manager Projects must be listed and updatable individually (user choice).
- 2026-11-27: MVP includes schedule + maintenance window, health check + rollback, DSM notifications, Telegram/webhook, and update history (user choice).
- 2026-11-27: Verification is done by the user on the NAS; this environment relies on unit tests, a fake Docker engine, Playwright, and an SPK structure validator.
- 2026-11-27: Backend is Go with an embedded React SPA: one static binary, no runtime dependencies on the NAS.
- 2026-11-27: Persistence uses bbolt instead of SQLite: pure Go, no CGO, simple transactions and retention.
- 2026-11-27: Docker access via the official Docker SDK client; registry digest checks via `go-containerregistry` so checks do not pull layers.
- 2026-11-27: The package service originally ran as root because DSM's Docker socket is root-owned. DSM 7 rejects that for unsigned manual installs, and Package Center also rejects `join-groupname: root` and `capabilities`; the local package therefore requests no privilege and the administrator grants `sc-dockup` access through a dedicated `docker` socket group. The UI still enforces its own password auth, rate limiting and CSRF protection.
- 2026-11-27: Fixed port 8099; HTTPS is delegated to the DSM reverse proxy. English-only UI in v1.
- 2026-11-27: Policy is keyed by container name (stable across recreation, deterministic for compose), with optional Docker labels `dockup.enable=true|false` as a secondary source.
- 2026-11-27: Recreate keeps the old stopped container (renamed) until the new one passes its health check, then removes it without volumes. Rollback renames and starts the old container.
- 2026-11-27: Auto-updates only run inside the maintenance window; if the scheduled time is outside, the run is deferred to the next window start. Manual actions bypass the window.
- 2026-11-27: History stores update attempts only (not every check), capped at 1000 entries.
- 2026-11-27: `--fake-engine` provides a deterministic seeded demo for development and Playwright: five containers, checks, policies, schedule and a previous run, guarded by the `demo_seeded` metadata key. The packaged service never passes the flag.
- 2026-11-27: First-run setup requires a one-time token from `<data dir>/setup.token`, not only a password. The token is 0600, is removed after setup or when a password exists, and is never logged or returned.
- 2026-11-27: The updater persists an update journal before stop/rename and reconciles it on startup. The dashboard uses `/api/overview?containers=false` to avoid a duplicate container list, while the full overview remains for API clients. The Docker list uses a bounded eight-worker inspect pool and deduplicates image inspections by image ID; the Docker API still requires one container inspect per container.
- 2026-11-27: The source is MIT licensed (required for a public SynoCommunity submission). The local package remains rooted; a draft spksrc port now lives in `spksrc/`, has been dry-run and built locally from a source mirror for both architectures, but has not used the official tag or been installed on DSM. README documents manual installation, the future SynoCommunity install flow and the spksrc submission workflow; `packages.synocommunity.com` is a generated repository, never a direct upload target.

## Gotchas

### Docker recreate
- `HostConfig.AutoRemove` containers cannot be renamed/rolled back → refuse updates with an explanation.
- Anonymous volumes (`VOLUME` in the image) appear in inspect `Mounts` but not in `HostConfig.Binds`; they must be re-added as volume mounts with the same volume name or data is lost.
- Copying `HostConfig.Mounts` and `Binds` together can duplicate mounts and fail creation; build `Mounts` only for targets not already in `Binds`.
- Multiple networks: `HostConfig.NetworkMode` plus `NetworkingConfig.EndpointsConfig` from `NetworkSettings.Networks`; static IPs live in `IPAMConfig`.
- Docker Hub image references without a host must be normalized to `index.docker.io`; library images need the `library/` prefix for registry checks.
- Multi-arch images: Docker's local `RepoDigests` usually contains the index digest, which matches the registry manifest digest; platform-specific digest mismatches are a known edge case.
- Pulling a mutable tag (`latest`) before comparing image IDs changes the local tag but not the running container; that is safe and is how the updater detects the change.
- A stopped container with a restart policy stays stopped after an explicit stop, so rename/recreate is safe.
- Static IP addresses stay reserved by the stopped old container. The updater disconnects the old container from networks that have an `IPAMConfig` address before creating the replacement and reconnects it during rollback.
- `container:<id>` network mode binds to another container's namespace and cannot survive recreation; the planner refuses it.
- Docker SDK v28 uses `container.InspectResponse`, `container.ListOptions`, `image.PullOptions`; the old `types.ContainerJSON`/`types.ImagePullOptions` names are gone.
- `container.InspectResponse` embeds a pointer `*ContainerJSONBase`; accessing promoted fields (`ID`, `Name`, `State`, `HostConfig`) panics when it is nil. `MapInspect` copies the base first.
- Health checks must treat `State.Restarting` independently of `State.Running`: a crash-looping container can report running=true and restarting=true.
- The fake engine deep-copies inspect responses through JSON so tests cannot mutate stored state; pull results are only available to `Create` after `Pull` was called, matching real behavior. `Create` copies the pulled repo digests into the new container and records them for later `ImageDigests` calls, so post-update checks stay up to date. A created container with a healthcheck starts in `starting` and `Start` marks it healthy.
- `go-containerregistry` rejects invalid `sha256:` digests, so tests must use 64-hex-character digests when exercising digest selection.
- `go-containerregistry` uses HTTP for localhost registries and retries a 401 challenge with basic auth, so an `httptest` server wrapping `pkg/registry` is enough to test public and private registry checks.
- Digests have two shapes: `RepoDigests` store `repo@sha256:...`, while `CheckResult.RemoteDigest` and `SelectRepoDigest` return bare `sha256:...`. Compare bare digests only; the demo seed follows the same rule.
- Registry checks return the failure status inside `model.CheckResult` instead of a Go error; the run layer never aborts a batch because one manifest lookup failed.
- Scheduler math uses naive local wall-clock time via `time.Date`, so DST transitions can shift a window boundary by an hour; accepted for a NAS-local maintenance window.
- Authentication uses signed stateless cookies, so logout and password change invalidate sessions by bumping a persisted epoch; there is no per-device revocation. A 401 from a protected request clears the SPA session and redirects to Login with `next`; login/setup 401s do not trigger that handler.
- Setup tokens are file-backed and generated only while no password exists. A failed setup leaves the token in place; a successful setup or a password-existing startup removes it.
- Playwright API requests need `X-DockUp-Request: 1`; the browser client adds it automatically. Logging out from a protected screen redirects to `/login?next=...`, not bare `/login`.
- `append([]T(nil), empty...)` returns a nil slice even when the source is non-nil empty. Masking settings must use a non-nil destination (`make([]T, 0, len)`), otherwise the UI receives `registries: null` and crashes while cloning.
- Policy resolution lives in `httpapi.applyPolicy`: a stored UI policy overrides `dockup.enable`; otherwise the label wins; unsafe containers are forced to disabled. Policy is keyed by container name, not image.
- Registry credentials have no repository, so the registry test endpoint requires an explicit image reference; it reuses saved credentials unless the request supplies username/password.
- `model.Settings.MergeSecrets` is the single implementation of blank/masked secret preservation for settings PUT.
- The API distinguishes Docker not-found with `docker/errdefs`; the fake engine wraps its missing-container errors the same way.
- Tests use bcrypt cost 4; production sessions use cost 12, and the first-run setup/login latency on the NAS is expected to be a few hundred milliseconds.
- Playwright browsers may be preinstalled under a read-only `PLAYWRIGHT_BROWSERS_PATH` such as `/opt/playwright-browsers`. `make e2e` passes `E2E_BROWSERS_PATH` (default `$HOME/.cache/ms-playwright`) and installs Chromium there; do not rely on the inherited path.
- `X-Forwarded-For` is honored for rate limiting only when the direct connection comes from loopback, matching the DSM reverse-proxy deployment; a direct LAN client cannot spoof its key.
- `NextRun` may legitimately return a time in the past (overdue inside the window); the ticker treats `next <= now` as due instead of requiring a future timestamp.
- Plan mounts combine existing `HostConfig.Mounts` (preserves volume options) with inspect mounts for targets not covered by `Binds`; this is what keeps anonymous volumes alive without duplicating bind mounts.

### Run manager
- The pipeline rollback and stop/rename failure recovery use `context.WithoutCancel` with a 30 s timeout; do not use the canceled run context for cleanup, or shutdown can leave the old container renamed/stopped.
- The update journal is a bbolt `meta` entry written before stop/rename. `Updater.Recover` runs at startup: remove an incomplete new container, rename the backup back, start the original only when it is not already running, and clear the journal. If recovery fails, including a Docker inspection error, the journal stays for the next start.
- `internal/run` owns serialization; the scheduler and HTTP both go through one manager. `StartAndWait` returns an error for start/shutdown/busy/top-level failures; per-container update failures are reported in the summary, not as a start error.
- Run-scoped logs must carry `run_id`: the manager adds it to run start/finish and per-container failure logs, and the updater derives a `log.With("run_id", opts.RunID)` logger from `Options.RunID`. The history API exposes the same ID so UI details map to logs.
- `update-all` and `/api/run-now` operate on enabled containers only and update those with `available` status; a single manual update always pulls.
- Active and finished run snapshots are in memory (last 20); service restart loses them, but persisted history/check state makes the next run recoverable.
- Notifications are sent after the run is marked finished, so a slow channel does not delay the next run or the HTTP response.
- The SSE handler sends the current snapshot on subscribe and flushes after each step; test it through `httptest.NewServer`, not a recorder.
- A fast run can publish its final SSE event before the POST start response is processed. `useRunStream.track` ignores a stale `running` snapshot for an already-finished run and notifies `onFinished` once; without this the progress drawer stays "Running" after the container is already updated.

### Compose projects
- Project containers carry `com.docker.compose.project` / `.service` labels; preserving all labels and the container name keeps them attached to the project after recreation.
- DockUp never edits compose files; the next `docker compose up` may recreate a container again, which is acceptable.
- Compose `depends_on` ordering is not reproduced when updating several containers; updates run sequentially in a deterministic order.

### DSM packaging
- DSM 7 manual install of an unsigned SPK shows a third-party warning; DSM 7 normally has no publisher trust setting, while older DSM versions may require allowing any publisher. README documents both cases.
- DSM 7 main-menu UI belongs inside `package.tgz` at the directory named by `dsmuidir` (`ui/config` + `ui/images/icon_{16,24,32,48,64,72,256}.png`). Putting `ui/` at the SPK root is ignored. `INFO.dsmappname` must equal the key in `ui/config`.
- The main-menu `config` uses `type: "url"`, `protocol: "http"`, `port: "8099"`, `url: "/"`; the same endpoint is declared through `adminprotocol`/`adminport`. Do not use a hard-coded NAS hostname.
- `PACKAGE_ICON.PNG` (72x72) and `PACKAGE_ICON_256.PNG` (256x256) sit at the SPK root. Icons are generated by `packaging/icons/generate.py` using only Python stdlib; ImageMagick/PIL are unavailable.
- Firewall/port-forwarding integration needs both `conf/resource` (`"port-config": {"protocol-file": "port_conf/dockup.sc"}`) and the `.sc` file inside `package.tgz`; the `.sc` basename must match the package name.
- `start-stop-status` uses DSM status codes 0 (running), 1 (dead with PID file), 3 (stopped), waits up to 20 s for `/api/health` after start, escalates start failure with TERM/KILL, and on stop waits up to 55 s before KILL and verifies the process is gone. It supports `DOCKER_HOST` for remote/test sockets while defaulting to `/var/run/docker.sock`. A missing socket is logged but does not block startup, so Docker starting later or after DSM boot does not leave the service stopped. It accepts a PID only when the command line still names the DockUp binary, and health checks fail closed without curl/wget. Set `umask 077` so PID/log files stay 0600.
- `SYNOPKG_PKGVAR` is not listed in the current published environment-variable page, so scripts must fall back to `/var/packages/$SYNOPKG_PKGNAME/var`.
- The package service must pass `--log /var/packages/dockup/var/dockup.log`; `RotatingWriter` keeps three files total (current + `.1` + `.2` at 5 MB each). The start script still redirects stdout/stderr to the same log for fatal pre-logger errors. Rotation sets the descriptor to nil on close/reopen failure and retries on the next write; a failed rename retries on the next write, and tests inject failing hooks.
- The root `./build.sh` is a local convenience wrapper: it validates supported archs, runs `make tools`, delegates to `make spk`, and prints sizes/hashes. It does not replace the Makefile; keep build logic there.
- The outer `.spk` must be an uncompressed POSIX tar; only the inner `package.tgz` is gzip-compressed. A gzipped outer archive is rejected by Package Center as “invalid file format”. `packaging/validate-spk.sh` rejects the `1f 8b` gzip magic to prevent this regression.
- Synology package metadata needs a revision suffix: `INFO.version` is `$(VERSION)-$(SPK_REV)`, currently `0.1.0-3`. The local revision lives in `packaging/SPK_REV`; `build-spk.sh`, `validate-spk.sh` and `build.sh` read it. Package filenames include it: `dockup-<version>-<rev>-<arch>.spk`, so an old artifact cannot be mistaken for the current build. The spksrc draft still has `SPK_REV = 1`; bump it when the port adopts the unprivileged design.
- The local x64 `INFO.arch` list, including `icelaked`, is copied from the DSM 7.2 spksrc `TC_ARCH` list; do not remove entries based on a partial Synology platform table. Match the package to the NAS CPU before treating an install failure as a metadata bug.
- The local `packaging/conf/privilege` must keep only `run-as: package`, `username: sc-dockup` and `groupname: synocommunity`. It must not contain `join-groupname`, `tool` or `capabilities`: Package Center rejects root/administrators groups and also treated `cap_dac_override` as a root-privilege request. The spksrc draft still uses a provisional `join-groupname: root` and must be revised before publication.
- `CGO_ENABLED=0` is required for the package binaries. `make spk` cross-compiles `x86_64` (`GOARCH=amd64`) and `aarch64` (`GOARCH=arm64`) into `build/dockup-<arch>` and produces one SPK per architecture, plus `dockup-<version>-<rev>-universal.spk` when both are selected. The universal payload is `dockup-x86_64` + `dockup-aarch64` + a POSIX `packaging/launcher/dockup` that selects with `uname -m`; its `INFO.arch` is the union of both platform lists. This is a manual-install convenience, not a package to submit to SynoCommunity, which builds one architecture at a time. `SPK_UNIVERSAL=0` disables it. `packaging/INFO` is a template; `build-spk.sh` substitutes the matching Synology platform list, not a single CPU string: `x86_64` → the DSM 7.2 x64 `TC_ARCH` list, `aarch64` → `rtd1296 rtd1619b armada37xx`. Synology calls the 64-bit ARM package family `armv8`, but spksrc uses the generic build arch `aarch64`; the local package label and spksrc `ARCH` are `aarch64`. ARM binaries cannot run on the x86_64 build host, so `validate-spk.sh` checks the ELF class/machine and an embedded version string instead of executing `dockup --version`.
- Synology QuickConnect does not proxy third-party package UIs; the Package Center **Open** button fails with “no access via QuickConnect” even when the package is running on port 8099. Use the NAS LAN IP, DDNS, VPN or a DSM reverse proxy for the UI; do not treat the QuickConnect message as a package/Docker failure.
- `synodsmnotify` path and argument syntax differ between DSM versions; we use `-c SYNO.SDS.DockUp -t <title> @administrators <message>` and must verify the category and recipient on DSM 7.2. A missing command is a non-fatal channel error.
- Telegram and webhook errors can contain the request URL, and Telegram URLs contain the bot token. All channel errors pass through explicit redaction before they reach logs or channel status. The webhook client refuses cross-host redirects so the secret header cannot leak.
- Package scripts must be POSIX `sh`, executable, and return 0 on success; data under `$SYNOPKG_PKGVAR` survives upgrades and "keep data" uninstalls.
- DSM 7 rejects `run-as: root`, `join-groupname: root` and a `tool` `capabilities` entry for unsigned manual packages with “package requires root privileges”. The local package now runs as `sc-dockup` (`"run-as": "package"`, `groupname: synocommunity`) with no privileged fields. The administrator must add `sc-dockup` to a dedicated `docker` group and change `/var/run/docker.sock` to `root:docker` after install; Package Center itself no longer blocks the package.
- `postinst`/`postupgrade` create/chmod the package var directory and chown it to `sc-dockup` only when the script runs as root; DSM 7 normally runs package scripts as the package user. `start-stop-status` logs a missing socket, or a socket not writable by the package shell, without blocking startup, because Container Manager may start later and the administrator may not have granted socket access yet.
- The spksrc overlay is `spksrc/cross/dockup` + `spksrc/spk/dockup`; copy it into a SynoCommunity fork rather than treating this repository as a spksrc checkout. The cross build uses `native/nodejs-22` and `native/go`, builds `web/` before Go, and installs `target/bin/dockup`. The package sets `SYSTEM_GROUP=root` by default (override `DOCKER_GROUP=docker`), because the socket is normally `root:root 0660`; `join-groupname: root` is still provisional and needs DSM/maintainer validation. The port also needs empty `PLIST.auto` markers in both `cross/dockup` and `spk/dockup`; without them spksrc reports "No PLIST for dockup" and the copy stage tries to tar an empty file list. The public source is `github.com/AMV007/docker_control`; the `v0.1.0` tag still needs to be pushed, GitHub extracts it as `docker_control-0.1.0`, and the spksrc `digests` file must be generated after the tag exists. The package overrides the 7.2 toolchain default with `TC_OS_MIN_VER=7.2-64570` so `os_min_ver` matches the local SPK, not the newer 7.2-72806 toolchain build. Local-mirror x64/aarch64 package builds succeeded; ImageMagick `convert` is absent on this host, so the local test used a shim for icon generation and the real build still needs ImageMagick.
- `spksrc` appends `-buildvcs=false` and `-ldflags` after `GO_BUILD_ARGS`; do not put the package path (`./cmd/dockup`) in `GO_BUILD_ARGS`, or Go treats those trailing flags as packages. The DockUp cross Makefile uses a custom `COMPILE_TARGET` that runs `go build $(GO_BUILD_ARGS) ./cmd/dockup`, keeping the package path last.
- The spksrc generic start-stop script waits for the process PID, not `/api/health`; the local lifecycle script remains the stronger reference. The port keeps `SVC_WAIT_TIMEOUT=30` for stop and a `service_prestart` Docker-socket warning, but parity needs a health probe or a custom `SSS_SCRIPT`.
- No real DSM here, so installation scripts are structure-checked and exercised locally against a temporary Unix socket; Package Center/DSM main-menu acceptance remains a user check on the NAS.

### Environment
- Go toolchain is user-local; use the Makefile, which falls back to `$HOME/.local/go/bin/go` and `gofmt` when they are not on `PATH`.
- `web/go.mod` is a deliberate nested module: without it, `go test ./...` walks `web/node_modules` and finds stray Go packages from npm dependencies.
- Presentation/build tools (icons) must be generated with Go/Python stdlib, not ImageMagick (not installed).

### Frontend
- React hooks lint (react-hooks 7) rejects synchronous setState inside effects. Initial session loading uses async fetch callbacks; OS theme state is derived with `useSyncExternalStore`, not copied into an effect.
- The theme preflight script is `web/public/theme-preflight.js` (loaded before the module bundle) and must stay in sync with `ThemeProvider`; both use the `dockup.theme` key and `data-theme` attribute. It is an external same-origin asset so `Content-Security-Policy: script-src 'self'` can be enforced without `unsafe-inline`.
- `AuthProvider` sets the session after setup/login; `LoginGate` must honor the allowlisted `next` query when the session flips, or it will redirect to Containers before the form's navigate runs. Setup requires the token field and sends `{password, token}`; a 403 `invalid_setup_token` is shown under that field.
- `api/client.ts` is the only place that adds `X-DockUp-Request`; do not call `fetch` directly from screens. It also owns the global 401 handler; `AuthProvider` registers it and excludes login/setup/session requests.
- BrowserRouter relies on the Go SPA fallback for direct `/setup`, `/login`, `/containers`, `/history` and `/settings` loads.
- The account name is hidden at mobile widths; keep an explicit `aria-label` on the account trigger so its accessible name survives.
- Playwright artifacts under `.playwright-mcp/` are local only and must stay untracked. `make e2e` writes the setup token to `build/e2e/setup.token`; the spec reads it relative to `web/` and fills the token field.

### Details and history
- `Dialog` has a `panel` variant: it renders a full-height right-side panel with a scrollable body and reuses the existing focus trap, Escape handling and body scroll lock. The mobile overrides live at the end of `app.css`; keep them after the generic dialog rules or the bottom-sheet styles win.
- Container details are fetched fresh from `GET /api/containers/{name}` every time the panel opens and again when `run.finishedAt` changes. The API returns up to 10 history entries; the panel shows the newest 5. Do not reuse the dashboard row object for the inspect fields.
- The dashboard row opens details from either the name button or a non-interactive row click. Interactive descendants (`button`, `a`, `input`, `label`) must keep their own actions.
- The history table uses `du-table du-history-table`; it shares the ≤1023 px card mode and the 1024–1139 px Last update hiding rule, with history-specific column overrides so Status, Trigger and Duration stay visible. Mobile data labels use the same `td::before` pattern as the dashboard.
- `HistoryScreen` requests 20 entries with `container` and `status` query parameters, keeps the page on SSE finish, and builds container options from live inventory plus the current page so removed containers remain selectable.

### Settings
- `SettingsScreen` keeps a deep-cloned `baseline`; dirty detection is a JSON comparison, so server responses must be cloned again after save or the form stays dirty.
- All five tab panels stay mounted with `hidden` when inactive. This keeps every `aria-controls` target valid and preserves local section state (registry test image/results, password fields) across tab switches. Tests must scope text queries to the visible tab panel because hidden panels remain in the DOM.
- The tab strip scrolls on wider mobile widths but wraps below 540 px; without the wrap, 360 px shows only three of five tabs with no overflow cue.
- Notification "Send test" persists dirty settings first and suppresses the success toast for that implicit save. A failed test keeps the edited form and shows the channel error.
- Registry test credentials are sent only for unsaved entries. Saved entries match by host + username + masked password and send `{image}` so the backend reuses stored credentials; the image host must match the credential host.
- The About README link uses the public repository `github.com/AMV007/docker_control` (branch `master`) and the `#install-on-synology` anchor; the Go module path and version ldflag remain `github.com/maxim/dockup`.

### Responsive and accessibility
- The current container table needs about 1068 px. It becomes cards at ≤1023 px and hides the Last update column at 1024–1139 px; the full five-column table fits at ≥1140 px. Lowering these thresholds hides row actions behind an internal scroll.
- In card mode `.du-table-wrap` must stay `position: relative`: the visually hidden `thead` contains an absolutely positioned `sr-only` span that otherwise widens the document at 768 px.
- At 360 px the scheduler badge and stat labels must wrap. Container filter tabs switch to a 2×2 grid at ≤420 px instead of clipping the Problems tab. Settings tabs wrap at ≤540 px.
- Dark-theme accent fills are light, so primary/danger buttons and the skip link use `--on-accent`/`--on-danger` (dark ink). White text fails contrast on `#8dbfff` and `#ffb8b1`. Native checkboxes use `--control-accent` (`#2f7fdf` in dark) so the white check stays above 4:1.
- Account menu: opening moves focus to the menu item, arrows/Home/End move within items, Escape restores the trigger, and focus-out closes it. Dialog Tab handling recaptures focus when the active element is outside the dialog (for example after clicking body text).
- Toast close is 28×28; History empty and filtered-empty states use the same icon card as Containers.

### Frontend dashboard
- The dashboard loads `overview?containers=false` and containers with `Promise.allSettled`. A failed overview keeps the container list and shows a scoped warning; a failed containers request is the screen error. Unchecked containers are normalized to `unknown` by the API, and the hook keeps a defensive fallback for partial or older responses.
- `isProblem` must be the single frontend predicate: server `container.problem` plus last-run names still present. The Problems card is computed from the loaded container array, not `overview.counts.problems`, so the card and filter stay in sync. The fast overview intentionally returns zero counts.
- `useDashboardData` uses a request sequence ref, so only the newest overlapping initial/reload/finish request can update state.
- `useRunStream` keeps the EventSource connection in one effect and uses refs for start/finish callbacks. Do not call `reload()` directly from an effect on `run`; the lint rule rejects the synchronous setState, so the finish callback triggers the refresh from the SSE event boundary.
- The SSE endpoint sends the active snapshot on subscribe. On reconnect the hook fetches a known running run by ID. A 404 means the service restarted and the in-memory run is gone: mark the snapshot failed, clear `busy`, enable Close, and show the error. Ignore a fetched snapshot if the run ID or state changed while it was in flight.
- The run manager persists a general `LastRun` record (time, kind, trigger, result, summary, problem containers) for every trigger. The dashboard card uses the live SSE snapshot when present, then `overview.lastRun`; `schedule.last*` remains scheduler-only. `overview.counts.problems` is the server-side distinct-name union of current check failures/health/dead state and last-run problem names that still map to a current container; the dashboard recomputes the same predicate from the container list for card/filter consistency.
- `overview.timeZone` prefers a real IANA zone from `TZ`, `/etc/timezone` or the `/etc/localtime` target. If it is still `Local`, the UI formats the run timestamp with its own RFC3339 offset and labels it `UTC±HH:MM`. Use `hour12: false` for scheduling times.
- The Toggle input must overlay the 42×24 track and the label must be positioned. A 1×1 absolutely positioned input can sit at the page origin and is neither clickable by Playwright nor reliably hit by a pointer.
- In mobile card mode, `td::before` must occupy grid column 1 and all cell children must be forced to column 2. Without that, `Health: …` and check details auto-flow under the label column.
- The fake engine is seeded by `fake.Seed()` and the demo store marker; browser checks of populated dashboard rows can use the real fake-engine server (Playwright E2E does).
- `FakeEventSource` in `web/src/test/eventSource.ts` resets its instance list per test and emits `open`/`run`/`error`; use it for dashboard SSE tests.
- The last-run card uses relative time as its large value and keeps the result in a badge, avoiding a duplicate result title; its detail shows the trigger and summary.
- While a run is active, confirmation primary buttons are disabled, but the dialog can still be dismissed; only the action that is currently starting blocks closing. Do not guard dismissal with the broad `busy` flag.
- At mobile widths the table header is visually hidden, not `display: none`, so the column names remain in the accessibility tree while rows render as cards.
