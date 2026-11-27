# Status

## Current state

Steps 1–28 are done. The review-fix pass added the one-time setup token, a persisted update journal with startup recovery and cancellation-safe rollback, shared problem semantics, an expired-session redirect, resilient log rotation, SPA asset 404s, cross-host webhook redirect protection, an overview fast mode and hardened lifecycle PID/health/stop handling. Step 20 adds x86_64 and aarch64 SPK variants with Synology platform lists, bounded Docker list inspections, a strict CSP and an MIT source license; step 21 documents manual and SynoCommunity installation plus the spksrc publication workflow; step 22 adds the root `build.sh` wrapper for local SPK builds; step 23 adds the staged `spksrc/cross/dockup` and `spksrc/spk/dockup` overlay, validates its Makefile dry-run and builds both architectures against a local source mirror; step 24 fixes the local SPK outer archive to an uncompressed tar and adds the `0.1.0-1` package revision; step 25 switches the local package from `run-as: root` to `run-as: package` (`sc-dockup`) with Docker socket-group membership, fixing DSM 7's unsigned-package root rejection; step 26 adds the revisioned filenames and a universal package with both binaries plus a CPU-selecting launcher alongside the separate architecture packages; step 27 removed the local `join-groupname: root` and tried `cap_dac_override`, but Package Center also rejected that as a root privilege; step 28 removes all privileged fields, bumps the package to `0.1.0-3`, and makes Docker socket access an explicit administrator setup step. The official tagged build and DSM install remain external. The spksrc draft still uses a provisional root-group fallback that needs maintainer approval and real DSM validation. The fake-engine demo, updater/rollback pipeline, scheduler, notifiers, auth, history, responsive UI and all SPK variants are covered by `docs/verification.md`. `make build test lint e2e spk`, `go test -race ./...` and shell syntax checks are green; the Playwright suite includes setup-token entry and the packaging validator runs inside `make spk`. External NAS checks are listed in `docs/verification.md`; they need the user environment.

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
  - **Done:** (1) `make spk` builds the frontend and a static `CGO_ENABLED=0` binary and produces an architecture-specific `.spk`; current names include the package revision, for example `build/dist/dockup-0.1.0-3-x86_64.spk`. (2) INFO targets DSM 7.2 x86_64, declares port 8099, `dsmuidir=ui` and the DSM app key; `ui/config` plus 16–256 px icons are inside `package.tgz`; root icons are 72/256 px. (3) `conf/privilege` initially ran as root; step 25 replaces that with the `sc-dockup` package user plus socket-group membership. `conf/resource` + `port_conf/dockup.sc` register 8099/tcp. (4) POSIX lifecycle scripts use SYNOPKG paths with fallbacks, warn if the Docker socket is unavailable, start with `--log`, wait for `/api/health`, write a 0600 PID file, implement DSM status 0/1/3, stop with TERM/KILL and preserve data on upgrade/uninstall. (5) `RotatingWriter` keeps three 5 MB files; main has `--log`; rotation and permissions are covered by tests. (6) Package never launches `--fake-engine`; validator rejects it in lifecycle scripts. (7) `make validate-spk` checks archive layout, INFO version/arch/DSM, icons, UI config, port config, executable bits, `sh -n`, binary version and fake-engine absence. (8) Local lifecycle test passed: start, health, kill -9 status 1, stop, restart, PID cleanup. README/architecture/memory updated.

- [x] 18. Final verification and review-fix loop
  - **Goal:** prove every requirement and fix all findings.
  - **Requirements:** all FR/NFR.
  - **Files:** all, docs.
  - **Done:** (1) Added `docs/verification.md` with a row for every FR/NFR, evidence and external acceptance items. (2) Rechecked the prior review report: the dashboard races, timezone, local/check-error timestamps, manual last-run persistence, stored-status normalization and overview isolation are fixed; no new critical findings. (3) Security audit found no secret/CSRF/auth regressions; Docker calls remain restricted to the documented operations. (4) Fixed NFR-5 traceability by adding `run_id` to updater and run-manager failure logs, with `TestUpdateLogsIncludeRunID`; history already exposes `runId`. (5) Made `make spk` run `validate-spk` so the structure validator is part of the build (NFR-6). (6) Added a 200-container API timing test; measured 8 ms end-to-end, 16.7 MB RSS with 200 fake containers, 72 ms local first content paint and a 10.3 MB static binary. (7) Re-ran `make build test lint e2e spk`, all green, plus `go test -race ./...`; runtime rotation and packaged start/health/crash/stop/restart were exercised. (8) Docs corrected for the actual package layout, logging semantics, test commands and remaining NAS checks.

- [x] 19. Post-review hardening
  - **Goal:** fix the findings from the independent full-project review and verify the modified tree end to end.
  - **Requirements:** FR-3.1.3, FR-3.3.5, FR-3.6.2, FR-3.7.1, FR-3.7.2, FR-3.8.2, FR-3.8.4, NFR-1, NFR-2, NFR-6.
  - **Files:** `internal/auth/setup_token*`, `internal/model/update_journal.go`, `internal/store/journal.go`, `internal/updater/`, `internal/httpapi/`, `internal/webui/`, `internal/logging/`, `internal/notify/`, `packaging/scripts/start-stop-status`, `web/src/`, `docs/`.
  - **Done:** setup now requires a 0600 one-time token and removes it after use/stale password; updates journal before stop/rename and reconcile at startup (including Docker-unavailable retention); stop/rename cancellation uses detached recovery; dashboard card/filter share one problem predicate and `/api/overview?containers=false` removes the duplicate list; expired sessions redirect to Login with `next`; rotation recovers from reopen failure; missing hashed assets return 404; cross-host webhook redirects are refused; lifecycle checks PID ownership/health and escalates TERM/KILL. Added focused Go/Vitest/Playwright coverage. `make build test lint e2e spk`, `go test -race ./...` and `sh -n` pass; 66 Vitest and 8 Playwright tests green. Docs status updated; real Docker/DSM/NAS checks remain external.

- [x] 20. Multi-architecture packaging and final hardening
  - **Goal:** ship installable SPKs for x86_64 and aarch64, close the remaining local review items and prepare the source for publication.
  - **Requirements:** FR-3.8.1, NFR-1, NFR-3, NFR-4, NFR-6.
  - **Files:** `Makefile`, `packaging/build-spk.sh`, `packaging/validate-spk.sh`, `packaging/INFO`, `internal/docker/client.go`, `internal/docker/client_test.go`, `internal/httpapi/middleware.go`, `internal/httpapi/security_test.go`, `web/index.html`, `web/public/theme-preflight.js`, `LICENSE`, `README.md`, `AGENTS.md`, `docs/`.
  - **Done:** `make spk` cross-compiles static `x86_64` and `aarch64` binaries and builds an architecture-specific `.spk` for each; `INFO.arch` gets the matching Synology platform list, and the validator checks that list, the ELF class/machine and the embedded version string instead of executing cross binaries. The Docker list now uses an eight-worker bounded inspect pool and one image inspect per image ID, with concurrency and deduplication tests. A strict CSP (`script-src 'self'`, no inline scripts) is served on every response; the theme preflight moved to `web/public/theme-preflight.js`, with a header test. The source is MIT licensed. The package later moved to a non-root service user plus socket-group membership in step 25; SynoCommunity still requires a source-based spksrc port and maintainer pre-approval.

- [x] 21. Installation and publication documentation
  - **Goal:** make the two supported installation routes and the SynoCommunity submission path explicit.
  - **Requirements:** FR-3.8.1, NFR-4, NFR-6.
  - **Files:** `README.md`, `docs/TZ.md`, `docs/architecture.md`, `docs/memory.md`, `docs/STATUS.md`, `docs/verification.md`.
  - **Done:** README now has separate “Manual SPK install (without SynoCommunity)” and “Install from SynoCommunity” sections, including Package Sources, DSM 7 warnings, setup-token flow, manual-update expectations and the architecture table. The “Publish to SynoCommunity” section explains that `packages.synocommunity.com` is generated from `SynoCommunity/spksrc`, lists the public-source/license/spksrc/root blockers, and gives the fork/branch, `ARCH=x64|aarch64` build, real-DSM testing, PR, CI publication and maintainer activation flow. The local ARM64 package label and spksrc `ARCH` use `aarch64` (Synology calls the family `armv8`), and local `INFO.arch` now uses the DSM 7.2 platform lists required by Package Center. ARMv7 was dropped because Synology Container Manager is not available for 32-bit ARM NAS models, so that package could not use Docker.

- [x] 22. Root local-build wrapper
  - **Goal:** make local SPK builds one command, with architecture selection and output checks.
  - **Requirements:** NFR-6.
  - **Files:** `build.sh`, `README.md`, `AGENTS.md`, `docs/architecture.md`, `docs/memory.md`, `docs/STATUS.md`, `docs/verification.md`.
  - **Done:** `./build.sh` builds both supported architecture SPKs plus the universal package by default; `./build.sh x86_64`, `./build.sh aarch64`, `./build.sh all`, `SPK_UNIVERSAL=0` and `--clean` are supported. It validates arguments, checks `make`/Node/npm, runs `make tools`, delegates to `make spk`, and fails if an expected package is missing. It prints file sizes and SHA-256 hashes.

- [x] 23. Draft spksrc source port
  - **Goal:** stage the source-based SynoCommunity package without changing the local SPK output.
  - **Requirements:** FR-3.8.1, NFR-6.
  - **Files:** `spksrc/cross/dockup/Makefile`, `spksrc/spk/dockup/Makefile`, `spksrc/spk/dockup/src/service-setup.sh`, `spksrc/spk/dockup/src/icon.png`, `spksrc/cross/dockup/PLIST.auto`, `spksrc/spk/dockup/PLIST.auto`, `spksrc/README.md`, `README.md`, `docs/STATUS.md`, `docs/architecture.md`, `docs/memory.md`, `docs/verification.md`.
  - **Done:** added a staged `cross/dockup` Go+React build and an `spk/dockup` package overlay for a future `SynoCommunity/spksrc` PR. The cross Makefile uses `native/nodejs-22`, `npm ci --include=dev`, `npm run build`, `GO_BIN_DIR`, `-trimpath` and the version ldflag; the package Makefile targets DSM 7.2, only x64/aarch64, port 8099, `SERVICE_USER=auto`, `SYSTEM_GROUP=root` (overridable with `DOCKER_GROUP`), generated port/firewall/UI resources and a service prestart socket warning. `make -n` for `ARCH=x64 TCVERSION=7.2` parsed and generated the expected INFO/privilege/service commands. A local-mirror `spk-stage2` build produced `dockup_x64-7.2_0.1.0-1.spk` and `dockup_aarch64-7.2_0.1.0-1.spk` with expected INFO/privilege/service and `bin/dockup`; `PLIST.auto` markers are required; local icon generation used a shim because ImageMagick is absent. The official archive URL/digests, Docker-socket group access and DSM install remain external. The source is public at `AMV007/docker_control`, but the `v0.1.0` tag and the spksrc `digests` file are not published yet.

- [x] 24. Fix DSM SPK package format
  - **Goal:** fix the Package Center “invalid file format” rejection of the locally built SPK and make the metadata follow Synology revision rules.
  - **Requirements:** FR-3.8.1, NFR-6.
  - **Files:** `packaging/INFO`, `packaging/build-spk.sh`, `packaging/validate-spk.sh`, `README.md`, `docs/architecture.md`, `docs/memory.md`, `docs/verification.md`, `docs/STATUS.md`.
  - **Done:** the outer `.spk` is now an uncompressed POSIX tar, matching the working spksrc package; only `package.tgz` stays gzip-compressed. `INFO.version` now carries the Synology revision (`0.1.0-1`) generated from `VERSION` plus `SPK_REV=1`. The validator rejects gzip-compressed outer archives and checks the revision. Rebuilt and validated the local packages with `make spk`: `dockup-0.1.0-1-x86_64.spk` (4.1 MB) and `dockup-0.1.0-1-aarch64.spk` (3.7 MB); `./build.sh` prints the current SHA-256 for each build. DSM installation remains the external acceptance check.

- [x] 25. Run the local package as a non-root service user
  - **Goal:** fix DSM 7's rejection of the manually installed package because it requested root, while preserving Docker access.
  - **Requirements:** FR-3.8.1, NFR-1, NFR-6.
  - **Files:** `packaging/conf/privilege`, `packaging/build-spk.sh`, `packaging/validate-spk.sh`, `packaging/scripts/postinst`, `packaging/scripts/postupgrade`, `packaging/scripts/start-stop-status`, `Makefile`, `README.md`, `docs/TZ.md`, `docs/architecture.md`, `docs/memory.md`, `docs/verification.md`, `docs/STATUS.md`.
  - **Done:** the local package now uses `"run-as": "package"` with `username=sc-dockup`, `groupname=synocommunity`, and `join-groupname=root` by default. `DOCKER_GROUP=docker` is supported through `build-spk.sh`/`make spk` for NAS models with a dedicated Docker group. `postinst`/`postupgrade` chown the package var directory when run as root; the service warns if the socket is missing or not writable. The validator checks the non-root privilege, user, group and socket group, and `make spk` rebuilt the architecture packages successfully. Real DSM install and Docker-socket access remain external checks.

- [x] 26. Add a universal SPK alongside the architecture packages
  - **Goal:** let a manual installer use one package on either x86_64 or aarch64 without replacing the separate release artifacts.
  - **Requirements:** FR-3.8.1, NFR-6.
  - **Files:** `packaging/launcher/dockup`, `packaging/SPK_REV`, `packaging/build-spk.sh`, `packaging/validate-spk.sh`, `Makefile`, `build.sh`, `README.md`, `docs/architecture.md`, `docs/memory.md`, `docs/verification.md`, `docs/STATUS.md`.
  - **Done:** `make spk` now builds `dockup-0.1.0-1-x86_64.spk`, `dockup-0.1.0-1-aarch64.spk` and `dockup-0.1.0-1-universal.spk`; `SPK_UNIVERSAL=0` disables the universal artifact. The universal payload contains both static binaries and a POSIX `dockup` launcher selecting by `uname -m`; `INFO.arch` is the union of both DSM 7.2 platform lists. `validate-spk.sh universal` checks both ELF architectures, the launcher and the union list. The launcher was exercised on the x86_64 build host with `dockup --version`. Package filenames now include `packaging/SPK_REV` so `0.1.0-1` cannot be confused with the earlier unversioned files. Both separate and universal packages pass `make spk` and `make test lint`; DSM install remains external.


- [x] 27. Remove the privileged group from the local package
  - **Goal:** make the revisioned universal package installable after Package Center rejected `join-groupname: root`.
  - **Requirements:** FR-3.8.1, NFR-1, NFR-6.
  - **Files:** `packaging/conf/privilege`, `packaging/build-spk.sh`, `packaging/validate-spk.sh`, `packaging/scripts/start-stop-status`, `packaging/SPK_REV`, `Makefile`, `build.sh`, `README.md`, `docs/TZ.md`, `docs/architecture.md`, `docs/memory.md`, `docs/verification.md`, `docs/STATUS.md`.
  - **Done:** the local package no longer contains `join-groupname` or `run-as: root`; `conf/privilege` grants `cap_dac_override` to `dockup` (or both universal binaries) through `tool` entries. The revision is now `0.1.0-2`. The validator rejects `join-groupname`, checks the capability entries and the non-root user. `make spk` rebuilt and validated all three packages. Real Package Center install and Docker-socket access remain external checks.


- [x] 28. Remove all privileged package requests
  - **Goal:** make Package Center accept the local SPK; DSM rejected both `join-groupname: root` and a `tool` `capabilities` entry.
  - **Requirements:** FR-3.8.1, NFR-1, NFR-6.
  - **Files:** `packaging/conf/privilege`, `packaging/build-spk.sh`, `packaging/validate-spk.sh`, `packaging/INFO`, `packaging/SPK_REV`, `packaging/scripts/start-stop-status`, `README.md`, `docs/TZ.md`, `docs/architecture.md`, `docs/memory.md`, `docs/verification.md`, `docs/STATUS.md`.
  - **Done:** `conf/privilege` now contains only `run-as: package`, `username: sc-dockup` and `groupname: synocommunity`; there is no `join-groupname`, `tool` or `capabilities`. The package revision is `0.1.0-3`. Docker access is granted after install by adding `sc-dockup` to a dedicated `docker` group and changing the socket to `root:docker`, as documented in README step 2a. The validator rejects all privileged fields. `make spk`, `make test` and `make lint` pass; Package Center install and socket access remain external.

## Backlog

- Build and install the staged spksrc port on real DSM 7.2 x64/aarch64, resolve the Docker-socket/root-group approval, push the `v0.1.0` tag to `AMV007/docker_control`, generate `cross/dockup/digests`, then open the SynoCommunity PR; the local prebuilt multi-arch SPKs are not a substitute.
- Update a whole compose project as one unit with `depends_on` ordering.
- Optional image pruning and old-layer cleanup.
- Email and native Slack notifiers.
- Russian localization.
- Per-container schedules and update only within per-container windows.
- Verify DSM main-menu registration and `synodsmnotify` syntax on the user's NAS after the first install.
- HTTPS/reverse-proxy setup helper for DSM Application Portal.
- Check-history and lightweight metrics (last check duration, registry latency).

## Journal

- 2026-11-27: Step 28 complete — removed `join-groupname`, `tool` and `capabilities` from the local package after Package Center rejected the capability; bumped to `0.1.0-3` and documented the administrator-created `docker` group for socket access.
- 2026-11-27: Step 27 complete — removed `join-groupname: root` from the local package, granted `cap_dac_override` to the service binary, bumped the local revision to `0.1.0-2`, and rebuilt/validated all three SPKs; Package Center install and Docker access remain external.
- 2026-11-27: Step 26 complete — added the universal SPK with both binaries and a CPU-selecting launcher, revisioned package filenames via `packaging/SPK_REV`, and universal-aware `make spk`/`./build.sh` verification; separate packages remain the release format.
- 2026-11-27: Step 25 complete — replaced local `run-as: root` with `run-as: package` (`sc-dockup`), socket-group membership, var ownership handling and socket writability diagnostics; both architectures rebuilt and validated, real DSM install remains external.
- 2026-11-27: Step 24 complete — fixed local Package Center “invalid file format” by writing the outer SPK as uncompressed tar and adding the `-1` revision to `INFO.version`; validator rejects gzipped packages, both architectures rebuilt and validated, DSM install remains external.
- 2026-11-27: Step 23 complete — staged spksrc overlay with Go+React cross build, DSM 7.2 package metadata, service setup, icon and port README; dry-run parsed for x64, local-mirror x64/aarch64 package builds succeeded, and official tagged build/DSM install plus Docker-group approval remain external.
- 2026-11-27: Step 22 complete — root `./build.sh` wrapper with both-arch default, single-arch/all selection, `--clean`, and size/SHA-256 output; docs updated.
- 2026-11-27: Step 21 complete — README manual/SynoCommunity install and spksrc publication workflow; ARM64 label corrected to `aarch64`, `INFO.arch` switched to Synology platform lists, and ARMv7 dropped because Container Manager has no 32-bit ARM package.
- 2026-11-27: Step 20 complete — multi-arch SPK packaging (x86_64/aarch64), bounded Docker inspect concurrency, strict CSP with external theme preflight, MIT license, docs and review-report status updated; `make spk` builds and validates all variants.
- 2026-11-27: Step 19 complete — post-review hardening: setup token, update journal/crash recovery, cancellation-safe stop/rename, shared problem predicate/fast overview, 401 session redirect, rotation/asset/webhook/lifecycle fixes; 66 Vitest and 8 Playwright tests, `make build test lint e2e spk`, race tests and shell syntax green; docs updated.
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
