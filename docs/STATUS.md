# Status

## Current state

All 18 plan steps are done. The final audit confirms the fake-engine demo, updater/rollback pipeline, scheduler, notifiers, auth, history, responsive UI and DSM 7.2 x86_64 SPK against the requirement matrix in `docs/verification.md`. `make build test lint e2e spk` is green, including the 200-container performance check, run-ID log assertions and the packaging validator inside `make spk`. External NAS checks are listed in `docs/verification.md`; they need the user environment.

## Implementation plan

- [x] 1. Project skeleton, toolchain and app shell
  - **Goal:** a building repository with Go backend, React frontend, embedded placeholder UI, and working build/test/lint commands.
  - **Requirements:** enabler for NFR-6.
  - **Files:** `Makefile`, `go.mod`, `cmd/dockup/main.go`, `internal/version/`, `web/` (Vite + React + TS), ESLint/Prettier/Vitest/Playwright configs, `.gitignore`, `.editorconfig`.
  - **Done:** `make tools` verifies or installs a local Go toolchain; `make build` produces `build/dockup` serving the placeholder UI; `make test` runs at least one Go and one Vitest test; `make lint` (go vet, gofmt check, ESLint, tsc) passes.

- [x] 2. Domain models and persistent store
  - **Goal:** typed domain and settings with defaults/validation, bbolt persistence with history retention.
  - **Requirements:** FR-3.4.5, FR-3.6.1 (schema), FR-3.7.4 (persistence), FR-3.8.3.
  - **Files:** `internal/model/`, `internal/store/`, unit tests.
  - **Done:** models for Container, Policy, Settings, HistoryEntry, Run, CheckResult; store CRUD in transactions; history pruning to 1000; DB file created 0600; tests cover defaults, validation, retention and reopen-after-restart.

- [x] 3. Docker engine adapter and fake engine
  - **Goal:** narrow Docker interface with a real SDK adapter and an in-memory fake, plus image reference parsing.
  - **Requirements:** FR-3.1.1, FR-3.1.2 (data), FR-3.3.3 (inspect inputs), FR-3.3.7 (detection).
  - **Files:** `internal/docker/` (interface, refs, client), `internal/docker/fake/`, tests.
  - **Done:** list/inspect/pull/create/start/stop/remove/rename/wait operations; ref parsing tests (Docker Hub normalization, tags, digests, private hosts); fake engine seeded with standalone, compose, pinned and unsafe containers; adapter mapping tests.

- [x] 4. Recreate planner and update pipeline
  - **Goal:** pure `ContainerJSON → CreateSpec` planner and the update pipeline with health verification and rollback.
  - **Requirements:** FR-3.2.3, FR-3.3.1–FR-3.3.7, FR-3.6.1.
  - **Files:** `internal/updater/planner.go`, `pipeline.go`, `health.go`, fixtures + tests.
  - **Done:** planner tests for env, mounts, anonymous volumes, multiple networks, static IPs, ports, capabilities, labels and compose labels; pipeline tests for success, already-up-to-date, pull failure (container untouched), unhealthy rollback, rollback failure, stopped container, auto-remove refusal; history and progress events written.

- [x] 5. Registry update checker
  - **Goal:** manifest digest checks without pulling layers, with per-registry auth and precise error classes.
  - **Requirements:** FR-3.1.5, FR-3.2.1–FR-3.2.5.
  - **Files:** `internal/registry/`, tests with `go-containerregistry` in-memory registry.
  - **Done:** up-to-date/available/unauthorized/not-found/network results; digest-pinned and local-image handling; Docker Hub/GHCR/private host auth resolution; credential masking; tests green.

- [x] 6. Scheduler
  - **Goal:** interval/daily schedule with maintenance window, deferral, missed-run handling and persistence.
  - **Requirements:** FR-3.4.1–FR-3.4.5.
  - **Files:** `internal/scheduler/`, tests with injectable clock.
  - **Done:** pure next-run computation and window math (including cross-midnight) covered by table tests; ticker triggers the run callback; disabled scheduler and manual bypass behave as specified; state survives restart.

- [x] 7. Notifiers
  - **Goal:** DSM, Telegram and webhook delivery with event selection and failure isolation.
  - **Requirements:** FR-3.5.1–FR-3.5.5.
  - **Files:** `internal/notify/`, tests.
  - **Done:** event formatter; DSM availability detection and exec via a fake runner; Telegram and webhook against `httptest` (success, non-2xx, secret header); channel failures logged without affecting history; tests green.

- [x] 8. Auth and session API
  - **Goal:** first-run setup, login, logout, password change, session cookies, rate limiting and CSRF middleware.
  - **Requirements:** FR-3.7.1–FR-3.7.3.
  - **Files:** `internal/auth/`, `internal/httpapi/auth.go`, `internal/httpapi/middleware.go`, tests.
  - **Done:** setup allowed once; bcrypt hashes; 30-day signed HttpOnly cookie; logout and password change invalidate sessions; 5 failures/minute rate limit; mutations rejected without session, origin or `X-DockUp-Request`; handler tests green.

- [x] 9. Core REST API
  - **Goal:** containers, overview, settings, history and registry test endpoints over the fake engine.
  - **Requirements:** FR-3.1.1, FR-3.1.4, FR-3.1.5, FR-3.2.1, FR-3.2.2, FR-3.2.4, FR-3.3.1 (endpoint), FR-3.4.4 (controls), FR-3.6.2, FR-3.7.4.
  - **Files:** `internal/httpapi/` handlers and routes, tests.
  - **Done:** all non-run endpoints implemented with strict JSON, validation errors and stable error format; secrets masked; settings PUT preserves blank secrets; tests cover success and error paths.

- [x] 10. Run manager, progress and SSE
  - **Goal:** serialized check/update runs with progress snapshots and live SSE streaming.
  - **Requirements:** FR-3.2.2, FR-3.3.2, FR-3.3.8, FR-3.4.4.
  - **Files:** `internal/run/`, `internal/httpapi/runs.go`, SSE handler, tests.
  - **Done:** one run at a time (409 otherwise); run IDs; check/update/update-all/run-now wired to the pipeline; snapshot endpoint; SSE emits progress and survives reconnect; tests green.

- [x] 11. Frontend foundation and auth screens
  - **Goal:** app shell, design tokens/themes, routing, API client and Setup/Login flows.
  - **Requirements:** FR-3.7.1, FR-3.7.2, FR-3.7.5 (theme base), NFR-7 (base).
  - **Files:** `web/src/app`, `components`, `api`, `screens/Setup.tsx`, `screens/Login.tsx`, tests.
  - **Done:** setup → containers and login → containers work against the fake engine; logout; light/dark/system theme persisted; base components (button, field, toggle, badge, dialog, toast); component tests green.

- [x] 12. Containers screen
  - **Goal:** the main dashboard with summary, list, policies, checks, updates and live progress.
  - **Requirements:** FR-3.1.1–FR-3.1.3, FR-3.1.5, FR-3.2.1, FR-3.2.2, FR-3.2.5, FR-3.3.1, FR-3.3.7, FR-3.3.8, FR-3.4.4.
  - **Files:** `web/src/screens/Containers.tsx`, `components/containers/`, `hooks/`, tests.
  - **Done:** summary cards, search/filters, project grouping, optimistic toggles with rollback, check/update with confirmation, unsafe-container messaging, progress drawer with SSE and reconnect, loading/empty/error/table-to-card states. Review fixes: last-run persistence, NAS timezone, local/failed check detail, SSE lost-run recovery, overlapping reload protection, distinct problem counts, overview scoped warning, health/retry/accessibility polish. 16 dashboard tests green, all 40 Vitest green, browser verified with mocked inventory plus a live fake-engine run.

- [x] 13. Container details and history screens
  - **Goal:** inspect details with per-container history and the full history log.
  - **Requirements:** FR-3.1.4, FR-3.6.1–FR-3.6.3.
  - **Files:** `web/src/screens/ContainerDetails.tsx`, `History.tsx`, shared components, tests.
  - **Done:** dashboard rows open a full-height details panel with fresh inspect data, local/remote digests, state, networks/ports/mounts, labels, policy toggle, actions and the last 5 history entries; History supports container/status filters, 20-entry pagination, entry details and SSE-driven refresh; loading/error/empty states; 10 new tests, all 50 Vitest green; browser-verified with mocked inventory at desktop, tablet and mobile widths.

- [x] 14. Settings screen
  - **Goal:** schedule, notifications, registries, security and about sections with validation and test buttons.
  - **Requirements:** FR-3.2.4, FR-3.4.1–FR-3.4.3, FR-3.5.1–FR-3.5.4, FR-3.7.3, FR-3.7.4.
  - **Files:** `web/src/screens/Settings.tsx` + sections, tests.
  - **Done:** five tabs with a shared save/discard bar and dirty-state feedback; client and server field errors switch to the affected tab; schedule preview and health fields; masked Telegram/webhook/registry secrets keep the stored value; notification tests save pending edits first; DSM availability, channel statuses, registry add/remove/test with a required image; password change and logout-all; runtime details and README install link; all tab controls resolve to hidden/visible panels, tabs wrap below 540 px; 12 new tests, all 62 Vitest; Go tests, lint and build green; browser-verified at desktop and 360/390 px widths.

- [x] 15. UX polish and accessibility
  - **Goal:** production-quality states, responsive layout, keyboard access, themes and micro-interactions.
  - **Requirements:** FR-3.1.5 (error/empty states), FR-3.7.5, NFR-7.
  - **Files:** `web/src/styles`, shared components, tests.
  - **Done:** 360/768/1280 px layouts verified with screenshots; light/dark contrast checked at 360 and 1280 px; container/history rows become cards below 1024 px and the 1024–1139 px table hides Last update so actions stay visible; 360 px badge/label wrapping and 2×2 filter tabs; keyboard skip link, settings tabs, account menu and dialog focus recovery; visible focus; AA contrast for dark accent buttons/checkboxes; 28 px toast close; consistent container/history empty states; all 63 Vitest tests plus Go tests, lint and build green.

- [x] 16. Demo mode and full Playwright E2E
  - **Goal:** deterministic seeded demo and end-to-end coverage of the main flows; real-Docker E2E script.
  - **Requirements:** FR-3.8.5, NFR-6, acceptance scenarios of FR-3.1–FR-3.7.
  - **Files:** `internal/docker/fake/seed.go`, `cmd/dockup/demo.go`, `web/playwright/`, `web/playwright.config.ts`, `scripts/e2e-docker.sh`, Makefile, README.
  - **Done:** fake engine seeds a storefront project, an outdated web container, a healthy current API/DB, a worker whose update always rolls back, and an unsafe auto-remove mailer; deterministic registry checks; store seed adds policies, checks, schedule, last run and a scheduler marker; fake `Create` now records pulled image digests and health state; demo banner and `demo: true` already surface the mode. `make e2e` resets `build/e2e/`, installs Chromium, starts a fresh demo server on 8098 and passes 8 serial Playwright tests covering setup, login, list/summary, toggle, check, successful update, rollback, history/detail, settings, theme and mobile card/no-overflow. Fixed the stale-start SSE snapshot race that left the progress drawer running after a fast update, and the settings API returning `registries: null` for an empty list. `scripts/e2e-docker.sh` builds a local registry, publishes two image versions, runs a real check/update and asserts image, env, labels, port, volume and unselected-container isolation; `sh -n` passes. Docs updated.

- [x] 17. SPK packaging
  - **Goal:** installable DSM 7.2 x86_64 package with proper lifecycle scripts, icons and DSM main-menu entry.
  - **Requirements:** FR-3.8.1–FR-3.8.4, NFR-1 (service hardening).
  - **Files:** `packaging/` (INFO, privilege, resource, scripts, UI inside `package.tgz`, port config, icons, `build-spk.sh`, `validate-spk.sh`), Makefile targets, `internal/logging/`, `cmd/dockup/main.go`, README install section.
  - **Done:** (1) `make spk` builds the frontend and a static `CGO_ENABLED=0` binary and produces `build/dist/dockup-0.1.0-x86_64.spk`. (2) INFO targets DSM 7.2 x86_64, declares port 8099, `dsmuidir=ui` and the DSM app key; `ui/config` plus 16–256 px icons are inside `package.tgz`; root icons are 72/256 px. (3) `conf/privilege` runs as root; `conf/resource` + `port_conf/dockup.sc` register 8099/tcp. (4) POSIX lifecycle scripts use SYNOPKG paths with fallbacks, warn if the Docker socket is unavailable, start with `--log`, wait for `/api/health`, write a 0600 PID file, implement DSM status 0/1/3, stop with TERM/KILL and preserve data on upgrade/uninstall. (5) `RotatingWriter` keeps three 5 MB files; main has `--log`; rotation and permissions are covered by tests. (6) Package never launches `--fake-engine`; validator rejects it in lifecycle scripts. (7) `make validate-spk` checks archive layout, INFO version/arch/DSM, icons, UI config, port config, executable bits, `sh -n`, binary version and fake-engine absence. (8) Local lifecycle test passed: start, health, kill -9 status 1, stop, restart, PID cleanup. README/architecture/memory updated.

- [x] 18. Final verification and review-fix loop
  - **Goal:** prove every requirement and fix all findings.
  - **Requirements:** all FR/NFR.
  - **Files:** all, docs.
  - **Done:** (1) Added `docs/verification.md` with a row for every FR/NFR, evidence and external acceptance items. (2) Rechecked the prior review report: the dashboard races, timezone, local/check-error timestamps, manual last-run persistence, stored-status normalization and overview isolation are fixed; no new critical findings. (3) Security audit found no secret/CSRF/auth regressions; Docker calls remain restricted to the documented operations. (4) Fixed NFR-5 traceability by adding `run_id` to updater and run-manager failure logs, with `TestUpdateLogsIncludeRunID`; history already exposes `runId`. (5) Made `make spk` run `validate-spk` so the structure validator is part of the build (NFR-6). (6) Added a 200-container API timing test; measured 8 ms end-to-end, 16.7 MB RSS with 200 fake containers, 72 ms local first content paint and a 10.3 MB static binary. (7) Re-ran `make build test lint e2e spk`, all green, plus `go test -race ./...`; runtime rotation and packaged start/health/crash/stop/restart were exercised. (8) Docs corrected for the actual package layout, logging semantics, test commands and remaining NAS checks.

## Backlog

- ARM (armv8/armv7) builds and package variants.
- Update a whole compose project as one unit with `depends_on` ordering.
- Optional image pruning and old-layer cleanup.
- Email and native Slack notifiers.
- Russian localization.
- Per-container schedules and update only within per-container windows.
- Verify DSM main-menu registration and `synodsmnotify` syntax on the user's NAS after the first install.
- HTTPS/reverse-proxy setup helper for DSM Application Portal.
- Check-history and lightweight metrics (last check duration, registry latency).

## Journal

- 2026-11-27: Step 15 complete — responsive audit fixed the 768 px table clipping by switching rows to cards below 1024 px and hiding Last update at 1024–1139 px; 360 px wrapping/filter fixes; dark-theme accent/checkbox contrast and dialog/account-menu focus; toast/empty-state polish; 63 Vitest tests green.
- 2026-11-27: Step 14 complete — tabbed settings with save/discard and dirty tracking, schedule/health validation, notification and registry test buttons, masked secrets, password change/logout-all, runtime About data; inactive panels stay mounted but hidden, tabs wrap at narrow widths; 62 Vitest tests green and browser-verified at desktop and mobile widths.
- 2026-11-27: Step 13 complete — full-height container details panel with fresh inspect data, policy/actions and recent history; History route with container/status filters, pagination, entry details and live refresh; 50 Vitest tests green.
- 2026-11-27: Step 12 review fixes — general last-run persistence and distinct problem counts, NAS timezone formatting, local/failed check errors with timestamps, SSE 404 recovery, overlapping-reload protection, scoped overview errors, shared summary formatting, neutral badge tones, health/retry/accessibility polish; 40 Vitest and all Go tests green.
- 2026-11-27: Step 11 complete — React Router shell with guarded routes, session bootstrap, setup/login/logout, safe post-login redirects, rate-limit countdown, persisted light/dark/system themes with OS tracking, typed fetch client with CSRF handling, accessible base components; 20 Vitest tests green.
- 2026-11-27: Step 10 complete — one serialized run at a time, run IDs and 20-run retention, check/update/update-all/run-now endpoints, per-container steps and summaries, SSE snapshots with heartbeat, post-update check refresh, installed/failed/check-error notifications, graceful shutdown with detached rollback; scheduler and HTTP SSE tests green.
- 2026-11-27: Step 9 complete — overview counts and Docker status, authenticated container list/detail and UI/label policy resolution, masked settings with blank-secret preservation, paginated history, notifier test buttons and registry credential probe; fake-engine API tests green.

- 2026-11-27: Step 8 complete — atomic first-run setup, bcrypt cost 12, HMAC session tokens with epoch invalidation, 5/min per-IP login limiter, HttpOnly/SameSite cookies with HTTPS detection, CSRF middleware, strict JSON bodies; store, manager, limiter and HTTP handler tests green.

- 2026-11-27: Step 7 complete — event formatting, DSM exec adapter, Telegram bot API and webhook with optional secret header, filtered delivery, 15 s timeouts, channel statuses, token/URL redaction; httptest and fake-exec tests green.

- 2026-11-27: Step 6 complete — pure next-run/window math, 30 s ticker, persisted last/next run and result, next-run reset after a finished run; table and runner tests green.

- 2026-11-27: Step 5 complete — manifest digest checks via go-containerregistry, per-registry basic auth, error classification, in-memory registry tests.

- 2026-11-27: Step 4 complete — recreate planner, pipeline, health/rollback, static IP disconnect/reconnect, unsafe container refusal; tests green.

- 2026-11-27: Step 3 complete — Docker SDK adapter, inspect mapping, image refs, health wait logic, fake engine; tests green.
- 2026-11-27: Step 2 complete — models, settings validation/masking/secret merge, bbolt store, history pagination and retention; tests green.
- 2026-11-27: Step 1 complete — Go 1.27.4 installed locally, Vite/React skeleton embedded into the binary, build/test/lint green.
- 2026-11-27: Requirements clarified with the user; docs, architecture, screens and 18-step plan created.
