# DockUp — Synology Docker Auto-Updater

## 1. Product

**Target users:** Synology DSM 7.2 owners who run containers through Container Manager — both standalone containers and Projects (docker compose) — and want updates without SSH, YAML editing or a separate updater container.

**Problem:** Container Manager has no scheduled auto-update. Watchtower has no DSM-native UI, no per-container overview on the NAS, limited progress visibility and no automatic rollback.

**Value proposition:** a DSM package that:
- shows every container, including Container Manager Projects, with a clear update status;
- updates only containers the user explicitly enabled with a checkbox;
- checks registries without downloading images and installs updates only inside a maintenance window;
- recreates containers with the same configuration and rolls back automatically when the new container fails its health check;
- reports results through DSM notifications, Telegram or a webhook and keeps an update history.

**First minute:** install the `.spk` → open the DSM icon → enter the one-time setup token from the package `var` directory → create a password → see the container list with update status → tick the containers to keep updated → set a nightly window. The dashboard shows the next run and what will change.

**Engagement:** the dashboard is worth reopening because it answers "what is outdated, what happened last night, and is everything healthy" in one screen, and because automatic rollback makes hands-off updates safe.

## 2. Platform and constraints

- Synology DSM 7.2 on x86_64 or aarch64, Container Manager with Docker Engine 24+. ARMv7 is not supported because Synology Container Manager is not available for 32-bit ARM NAS models.
- Distributed as an SPK package; the background service runs as the DSM package user `sc-dockup` and requests no root, privileged group or Linux capability. The administrator grants it access to `/var/run/docker.sock` after installation through a dedicated `docker` group.
- Web UI at `http://<nas>:8099`, English UI, its own login (no DSM SSO).
- Data and logs live under `/var/packages/dockup/var`. The first-run setup token lives at `/var/packages/dockup/var/setup.token`, is created with mode 0600 while no password exists, and is removed after setup.
- Development environment has neither Docker nor DSM. Verification uses unit tests, a fake Docker engine and Playwright E2E; the user validates the final `.spk` on the NAS.
- No cloud dependency. Outbound traffic only for registry checks and configured notification channels.

## 3. Functional requirements

### 3.1 Containers

#### FR-3.1.1 Container inventory
The dashboard lists every Docker container with name, image reference, tag, state, health, project (if any), auto-update toggle, update status and last update time.
- **WHEN** the UI opens **THEN** the list is loaded from the Docker engine and each row shows its current state and update status
- **WHEN** the Docker socket is unavailable **THEN** the UI shows an actionable error with a retry action instead of an empty list

#### FR-3.1.2 Container Manager Projects
Containers carrying `com.docker.compose.project` labels are listed, grouped and labeled with project and service names, and can be enabled and updated individually.
- **WHEN** a container belongs to a compose project **THEN** its project and service are visible and it can be enabled with the same checkbox as a standalone container
- **WHEN** a project container is updated **THEN** its labels and name are preserved and the compose file is not modified

#### FR-3.1.3 Search and filters
The list can be searched by name, image or project and filtered by All, Enabled, Updates available and Problems.
- **WHEN** the user types a query **THEN** matching is case-insensitive across name, image and project
- **WHEN** a filter is active **THEN** the summary counts stay global while the rows are filtered
- **WHEN** the Problems filter is active **THEN** it includes current check failures, `unhealthy` or `dead` containers, and containers named in the last completed run's problem list

#### FR-3.1.4 Container details
A details panel shows image reference, local image ID/digest, remote digest, state, health, restart policy, project, relevant labels and recent update history.
- **WHEN** the user opens details **THEN** the data comes from a fresh inspect call and recent history entries for that container are shown

#### FR-3.1.5 Update status vocabulary
Each container has exactly one update status: `unknown` (not checked yet), `up-to-date`, `available`, `check-failed`, `pinned` (digest-pinned image) or `local` (no registry available for the image).
- **WHEN** a check has not run **THEN** status is `unknown`
- **WHEN** the image reference is `repo@sha256:...` **THEN** status is `pinned` and automatic updates are refused

### 3.2 Update detection

#### FR-3.2.1 Check a single container
Checking queries the registry manifest digest for the container's image tag without pulling layers and compares it with the local image digest.
- **WHEN** the remote digest differs from the local digest **THEN** status becomes `available` and both digests are shown
- **WHEN** digests match **THEN** status becomes `up-to-date`

#### FR-3.2.2 Check all enabled containers
A single action checks every auto-update-enabled container sequentially.
- **WHEN** the check starts **THEN** per-container progress is streamed to the UI
- **WHEN** the check finishes **THEN** a summary shows checked, outdated, failed and skipped counts

#### FR-3.2.3 Unsupported image sources
Images without a reachable registry manifest are reported precisely and never fail the whole run.
- **WHEN** the registry returns not-found or unauthorized **THEN** the container shows `local` or `check-failed` with the registry error
- **WHEN** one container fails its check **THEN** the remaining containers are still checked

#### FR-3.2.4 Private registry credentials
Credentials can be configured per registry host and are used for both checks and pulls.
- **WHEN** credentials exist for the image's registry **THEN** they are used for the manifest request and the image pull
- **WHEN** the settings are read through the API **THEN** passwords are never returned
- **WHEN** the user tests a registry entry **THEN** the result reports reachability, authentication and the resolved digest

#### FR-3.2.5 Check errors are visible
Check failures are shown per container with the reason and a retry action.
- **WHEN** a check fails **THEN** the row keeps its previous update information but shows the error and timestamp

### 3.3 Update execution

#### FR-3.3.1 Manual update
The user can update one container on demand.
- **WHEN** the user confirms an update **THEN** the image is pulled, compared with the running image ID, and the container is recreated only if the image actually changed
- **WHEN** the pulled image is identical **THEN** the result is "already up to date" and the container is not restarted
- **WHEN** the pull fails **THEN** the running container is left untouched

#### FR-3.3.2 Automatic update
Auto-updates run only for enabled containers with an `available` status.
- **WHEN** a scheduled run finds updates **THEN** containers are updated sequentially, one at a time
- **WHEN** updates for several containers are pending **THEN** a failure of one does not stop the others

#### FR-3.3.3 Configuration preservation
A recreated container preserves its runtime configuration: env, command, entrypoint, user, working dir, labels, exposed ports, port bindings, bind mounts, named and anonymous volumes, networks and aliases, static IP, restart policy, healthcheck, stop signal/timeout, capabilities, devices, security options, sysctls, ulimits, log config, extra hosts and DNS settings.
- **WHEN** a container with anonymous volumes is recreated **THEN** the same volume names are mounted at the same paths
- **WHEN** a container is attached to several networks **THEN** it is reattached with the same aliases and static addresses

#### FR-3.3.4 Health verification
After recreation the new container must prove it is healthy before the old one is discarded.
- **WHEN** the image defines a HEALTHCHECK **THEN** DockUp waits for `healthy` up to the configured timeout (default 180 s)
- **WHEN** the image has no HEALTHCHECK **THEN** the container must stay running for the settle period (default 30 s)
- **WHEN** the container exits, restart-loops, becomes `unhealthy` or times out **THEN** the update is treated as failed

#### FR-3.3.5 Automatic rollback
A failed update restores the previous container.
- **WHEN** health verification fails **THEN** the new container is stopped and removed, the old container is renamed back and started, and the history entry is `rolled_back`
- **WHEN** rollback itself fails **THEN** the history entry is `failed`, the error is shown in the UI and a critical notification is sent

#### FR-3.3.6 Desired state is preserved
A container that was stopped before the update stays stopped after it; a running container ends up running.
- **WHEN** a stopped container is updated **THEN** it is recreated with the new image but not started and no health wait is performed

#### FR-3.3.7 Unsafe containers are refused
Containers with auto-remove (`--rm`), Swarm service tasks, or a `container:<id>` network namespace cannot be recreated safely and are not updated automatically.
- **WHEN** the user enables such a container **THEN** the UI explains why automatic updates are unsupported and keeps the toggle disabled

#### FR-3.3.8 Live progress
Every check or update run exposes live progress.
- **WHEN** a run is active **THEN** the UI shows its current step (pulling, recreating, health check, cleanup, rollback) and a log stream
- **WHEN** the connection drops **THEN** the UI can reload the current run state without losing the run

### 3.4 Scheduling

#### FR-3.4.1 Schedule modes
The scheduler can be enabled with either an interval (every 1–168 hours) or a daily time (HH:MM).
- **WHEN** the scheduler is disabled **THEN** no automatic runs occur but manual actions still work

#### FR-3.4.2 Maintenance window
Automatic updates happen only inside the configured window (start/end, NAS local time); a window may cross midnight.
- **WHEN** the window is disabled **THEN** automatic runs may happen at any time
- **WHEN** the current time is outside the window **THEN** automatic updates wait for the next window start; manual actions are not restricted

#### FR-3.4.3 Deferred and missed runs
A run that becomes due outside the window is deferred, not dropped.
- **WHEN** the scheduled time falls outside the window **THEN** the next run is the next window start
- **WHEN** the NAS or service was unavailable at the scheduled time **THEN** the run happens on the first tick inside the next window

#### FR-3.4.4 Run controls and visibility
The UI shows the next run, last run result and NAS timezone, and offers "Check now" and "Run now".
- **WHEN** the user presses "Check now" **THEN** all enabled containers are checked immediately without pulling or updating
- **WHEN** the user presses "Run now" **THEN** a full check-and-update run starts immediately, bypassing the window

#### FR-3.4.5 Schedule persistence
Schedule settings and the last run survive service restarts and package upgrades.
- **WHEN** the service restarts **THEN** the next run is recomputed from persisted state without duplicating an already finished run

### 3.5 Notifications

#### FR-3.5.1 DSM notifications
Results can be delivered to the DSM notification center.
- **WHEN** DSM notifications are enabled and `synodsmnotify` is available **THEN** administrators receive a summary after a run with installed updates or failures
- **WHEN** the command is missing **THEN** the settings page reports it and the update result is not affected

#### FR-3.5.2 Telegram
Telegram delivery is configured with a bot token and chat ID.
- **WHEN** Telegram is enabled **THEN** update summaries and critical failures are sent as plain-text-safe messages
- **WHEN** the user presses "Send test" **THEN** a test message is delivered or a precise error is shown

#### FR-3.5.3 Webhook
A generic webhook receives a JSON POST.
- **WHEN** a webhook URL is configured **THEN** DockUp posts `{event, title, message, timestamp, containers}`
- **WHEN** a secret is configured **THEN** it is sent in the `X-DockUp-Secret` header
- **WHEN** the user presses "Send test" **THEN** the response status is shown

#### FR-3.5.4 Event selection
The user chooses which events notify: installed updates, failures/rollbacks, and check errors.
- **WHEN** an event type is disabled **THEN** no channel receives it

#### FR-3.5.5 Delivery isolation
Notification failures never affect update results.
- **WHEN** a channel fails **THEN** the error is logged and shown in the channel's status; the update history entry stays unchanged

### 3.6 History

#### FR-3.6.1 Update history record
Every update attempt is stored with container, project, image, from/to digest and image ID, status (`success`, `rolled_back`, `failed`, `skipped`), trigger (`manual`, `schedule`, `update-all`), start/finish time, duration and message.
- **WHEN** an update finishes **THEN** its history entry is written before the UI reports completion

#### FR-3.6.2 History screen
History is filterable by container and status, paginated and shows details per entry.
- **WHEN** more entries exist than the page size **THEN** the user can page through them
- **WHEN** the retention limit (last 1000 entries) is exceeded **THEN** the oldest entries are pruned

#### FR-3.6.3 Per-container history
Container details show the most recent history entries for that container.
- **WHEN** a container has no update history **THEN** the details panel shows an explanatory empty state

### 3.7 Access and settings

#### FR-3.7.1 First-run setup
Until an admin password is set, the UI offers only the setup screen; setup requires a one-time local token in addition to the new password.
- **WHEN** the package is opened for the first time **THEN** the user reads the token from `/var/packages/dockup/var/setup.token` and creates a password (minimum 10 characters, confirmation required)
- **WHEN** the setup token is missing or wrong **THEN** the setup request is rejected without creating a password
- **WHEN** a password already exists **THEN** the stale token file is deleted, the setup endpoint is rejected and the login screen is shown
- **WHEN** setup succeeds **THEN** the token file is deleted and a session cookie is issued

#### FR-3.7.2 Sessions
Access requires a login; sessions use an HttpOnly, SameSite cookie valid for 30 days.
- **WHEN** the user logs in with the correct password **THEN** a signed session cookie is issued
- **WHEN** five logins fail within a minute from one address **THEN** further attempts are rate-limited
- **WHEN** the password changes **THEN** existing sessions are invalidated

#### FR-3.7.3 API protection
All mutating endpoints require an authenticated session, a same-origin check and the `X-DockUp-Request: 1` header; secrets are masked in responses and the database file is mode 0600.
- **WHEN** a request lacks the session or header **THEN** it is rejected with 401/403
- **WHEN** settings are saved **THEN** blank secret fields keep the previous values instead of clearing them

#### FR-3.7.4 Settings persistence and validation
Schedule, notification, registry and timeout settings are validated and persisted; the page shows Docker connectivity, app version, data location and NAS timezone.
- **WHEN** an invalid value is submitted **THEN** the field shows a specific validation error and nothing is saved
- **WHEN** settings are saved **THEN** the scheduler and notifiers pick them up without a service restart

#### FR-3.7.5 Appearance and responsiveness
The UI supports light, dark and system themes, works from 360 px width, and is keyboard accessible.
- **WHEN** the viewport is narrow **THEN** the container table becomes readable cards
- **WHEN** the theme is "system" **THEN** it follows the OS preference live

### 3.8 Package lifecycle

#### FR-3.8.1 Installation
The `.spk` installs through Package Center (manual install) on DSM 7.2 for x86_64 or aarch64, starts automatically, and adds a DSM main-menu icon that opens the UI. The package matching the NAS CPU architecture is required; `INFO.arch` lists the corresponding DSM 7.2 platform codes.
- **WHEN** installation finishes **THEN** the service is running and port 8099 responds
- **WHEN** the DSM icon is clicked **THEN** the UI opens in a browser window

#### FR-3.8.2 Service control
Package Center can start, stop and report the service status.
- **WHEN** the service crashes **THEN** Package Center status shows it stopped and the log explains why

#### FR-3.8.3 Upgrade
Upgrading the package preserves settings, policies and history.
- **WHEN** a new `.spk` version is installed over an old one **THEN** the database and logs under the package `var` directory are retained

#### FR-3.8.4 Logging
Runtime logs are written to `/var/packages/dockup/var/dockup.log` with rotation (5 MB × 3 files).
- **WHEN** the log exceeds 5 MB **THEN** it is rotated and the last three files are kept

#### FR-3.8.5 Demo mode
The fake engine is available only with an explicit `--fake-engine` flag for development and E2E testing and is never enabled by the packaged service.
- **WHEN** the app runs with the fake engine **THEN** the UI shows a visible "Demo mode" banner

## 4. Non-functional requirements

- **NFR-1 Security:** the service runs as the unprivileged DSM package user `sc-dockup`, with only socket-group membership for Docker access; password hashing uses bcrypt; secrets are never logged or returned; the one-time setup token is stored with mode 0600 and only its path is logged; all mutations are CSRF-protected; responses enforce a strict same-origin Content-Security-Policy; Docker API calls are restricted to the operations listed in architecture.md.
- **NFR-2 Reliability:** a failed update never leaves the original container removed; a persisted update journal restores an original container after a service crash; the database uses transactions; concurrent runs are prevented; update steps are idempotent on retry.
- **NFR-3 Performance:** with 200 containers, the list API responds in under 2 s on the NAS, the UI first paint is under 1.5 s on LAN, memory stays below 128 MB and the binary is under 80 MB.
- **NFR-4 Compatibility:** DSM 7.2 on x86_64 or aarch64, Docker Engine 20.10+ (API 1.41+), compose v2 project labels, Docker Hub / GHCR / generic registry v2 with anonymous or basic auth.
- **NFR-5 Observability:** structured logs (`slog` JSON) include a run ID; every update attempt is traceable from UI to log.
- **NFR-6 Testability:** unit tests cover the recreate planner, scheduler window math, auth including the setup token, the update journal and crash recovery, store, notifiers and API handlers; Playwright covers the main flows against the fake engine; an SPK structure validator runs in the build; a real-Docker E2E script is provided for a Docker host.
- **NFR-7 Accessibility:** semantic landmarks, labeled controls, visible focus, contrast AA, keyboard-only operation of the main flows.

## 5. Out of scope

- DSM 6 and CPU architectures other than x86_64 and aarch64, including ARMv7 (Synology Container Manager is not available for it); only the two supported SPK variants are built.
- Docker Swarm services and tasks.
- Editing or regenerating compose files; updating a whole project as one unit (project containers are updated individually in v1).
- Image and volume pruning.
- Rollback to an arbitrary older version (only to the container that was running before the update).
- Native email/Slack integrations (webhook covers them).
- Multi-user accounts, roles, DSM SSO/session integration.
- Localization: English UI only in v1.
- HTTPS termination (use the DSM reverse proxy) and non-default ports in the UI.
- Updating Container Manager itself or Synology system containers.
