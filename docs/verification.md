# Verification

Checked on 2026-11-27 against `docs/TZ.md`, `docs/architecture.md` and `docs/screens.md`.
Status meanings: **Verified** = automated test or exercised locally; **Local only** = structure or lifecycle verified here, DSM acceptance remains; **External** = requires the NAS, real Docker or a live notification endpoint.

## Functional requirements

| ID | Status | Evidence |
| --- | --- | --- |
| FR-3.1.1 | Verified | `internal/httpapi/api_test.go`, `web/src/screens/Containers.test.tsx` (error + retry), Playwright list test |
| FR-3.1.2 | Verified | Compose labels in `api_test.go` and `planner_test.go`; grouped and toggle flow in Playwright |
| FR-3.1.3 | Verified | `web/src/screens/Containers.test.tsx` search/filter, global summary and shared problem-predicate tests; API `problem` flag test |
| FR-3.1.4 | Verified | `web/src/screens/ContainerDetails.test.tsx` and detail endpoint tests |
| FR-3.1.5 | Verified | Model/status tests, stored-check normalization in `containers.go`, pinned/local cases in UI tests |
| FR-3.2.1 | Verified | `internal/registry/checker_test.go`; single-check API and UI tests |
| FR-3.2.2 | Verified | `internal/run/manager_test.go`; progress and summary covered by Playwright check flow |
| FR-3.2.3 | Verified | Registry not-found/unauthorized tests; local-image error rendering in `Containers.test.tsx` |
| FR-3.2.4 | Verified | Registry auth tests, settings masking tests, credential use in pull and check paths |
| FR-3.2.5 | Verified | Failed-check error and timestamp rendering tests |
| FR-3.3.1 | Verified | `internal/updater/pipeline_test.go` manual update, identical image and pull failure |
| FR-3.3.2 | Verified | Sequential automatic run tests and update-all manager tests |
| FR-3.3.3 | Verified | `internal/updater/planner_test.go` covers env, mounts, volumes, networks, IPs, ports, labels and host config |
| FR-3.3.4 | Verified | Health tests plus success, timeout, exit and rollback pipeline tests |
| FR-3.3.5 | Verified | Rollback and rollback-failure pipeline tests, including stop/rename cancellation recovery and startup journal reconciliation; Playwright rollback flow |
| FR-3.3.6 | Verified | Stopped-container pipeline test |
| FR-3.3.7 | Verified | Unsafe planner/API tests; UI disabled toggle with explanation |
| FR-3.3.8 | Verified | Run manager progress tests; `useRunStream` tests; reconnect and stale-run handling |
| FR-3.4.1 | Verified | Schedule table tests for interval, daily and disabled modes |
| FR-3.4.2 | Verified | Window math tests, including cross-midnight, and manual bypass |
| FR-3.4.3 | Verified | Deferred/missed-run scheduler tests |
| FR-3.4.4 | Verified | Overview fields, next-run timezone rendering and Check/Run now UI tests |
| FR-3.4.5 | Verified | Store round-trip and scheduler restart tests |
| FR-3.5.1 | Local only | Dispatcher tests cover missing/present runner; actual `synodsmnotify` category must be checked on DSM |
| FR-3.5.2 | Verified | Telegram httptest success and error/redaction tests |
| FR-3.5.3 | Verified | Webhook payload, secret header, status and cross-host redirect refusal tests |
| FR-3.5.4 | Verified | Event-selection dispatcher tests |
| FR-3.5.5 | Verified | Channel failures are isolated from run results and history |
| FR-3.6.1 | Verified | History persistence and pipeline tests, including status, trigger and run ID |
| FR-3.6.2 | Verified | History API pagination/filter tests and `History.test.tsx` |
| FR-3.6.3 | Verified | Detail endpoint and `ContainerDetails.test.tsx` history/empty state |
| FR-3.7.1 | Verified | Auth manager and API setup tests cover missing/wrong token, token cleanup after setup, stale-token removal when a password exists, and the one-time setup flow |
| FR-3.7.2 | Verified | Bcrypt, cookie, session epoch and rate-limit tests; frontend 401 expiry test redirects to Login with `next` |
| FR-3.7.3 | Verified | CSRF/origin/header tests, secret masking tests, database mode test |
| FR-3.7.4 | Verified | Settings validation/persistence tests; live scheduler/notifier reload paths |
| FR-3.7.5 | Verified | Theme tests, component accessibility tests, Playwright 360 px layout |
| FR-3.8.1 | Local only | Two SPK variants (`x86_64`, `aarch64`) pass structure, ELF architecture, Synology platform-list, main-menu config, icon size and port declaration checks; the `spksrc/` source overlay parses in dry-run and builds local x64/aarch64 packages from a local source mirror; installation, automatic start and the official tagged build require matching DSM hardware and the public tag/digests |
| FR-3.8.2 | Local only | Lifecycle start/health/crash status/stop/restart exercised locally; PID ownership, health fail-closed, TERM/KILL escalation and stop verification are in `start-stop-status` and `sh -n`; Package Center status requires DSM |
| FR-3.8.3 | Local only | Upgrade scripts create/retain `var` and never delete data; actual DSM upgrade requires NAS |
| FR-3.8.4 | Verified | `internal/logging/rotate_test.go` checks 5 MB threshold, three files, 0600 mode and recovery after a failed reopen |
| FR-3.8.5 | Verified | `make spk` rejects `--fake-engine` in lifecycle scripts; Playwright demo banner and API demo flag |

## Non-functional requirements

| ID | Status | Evidence |
| --- | --- | --- |
| NFR-1 | Verified | Auth/CSRF/masking/setup-token/permission tests; strict CSP (`script-src 'self'`) and security-header test; Docker adapter exposes only list/inspect/pull/create/start/stop/remove/rename/network/wait operations; notification errors redact secrets and cross-host redirects are refused |
| NFR-2 | Verified | Pipeline rollback/failure tests, cancellation recovery, startup update-journal reconciliation, run-manager serialization tests and bbolt transactions |
| NFR-3 | Local only | 200-container fake-engine service list 8 ms end-to-end; service RSS 16.7 MB with 200 fake containers; x86_64 binary 9.9 MB and gzip JS 107 KB; headless Chromium first contentful paint 72 ms. The dashboard avoids a duplicate list, the full list uses an eight-worker bounded inspect pool with image deduplication, and a concurrency test covers it. These do not measure real Docker/NAS inspect latency; real 200-container timings remain external |
| NFR-4 | Local only | Static x86_64 and aarch64 cross-builds pass ELF/platform-list/package validation; Docker SDK API negotiation and registry v2 tests pass. Real Docker Engine and DSM installation on each architecture require matching NAS hardware |
| NFR-5 | Verified | JSON slog includes `run_id`; history exposes `runId`; update-log regression test added (`TestUpdateLogsIncludeRunID`) |
| NFR-6 | Verified | Go/Vitest/Playwright suites, including setup-token, journal recovery, log-rotation recovery, unauthorized-session, Docker-inspect concurrency, CSP and multi-arch package tests; SPK validator runs for all variants in `make spk`; `scripts/e2e-docker.sh` provided |
| NFR-7 | Verified | Semantic landmarks, labeled controls, keyboard/focus and reduced-motion tests; Playwright covers the mobile main flow |

## Command evidence

- `./build.sh x86_64` and the default two-architecture `./build.sh` pass locally; `make build`, `make test`, `make lint`, `make e2e` and `make spk` also pass; `make spk` cross-compiles and runs `packaging/validate-spk.sh` for all variants, including universal. `go test -race ./...` and `sh -n` on all lifecycle scripts also pass.
- SPK variants: `dockup-0.1.0-3-x86_64.spk` (4.1 MB), `dockup-0.1.0-3-aarch64.spk` (3.7 MB) and `dockup-0.1.0-3-universal.spk` (7.6 MB). Each is an uncompressed POSIX tar containing `INFO` with version `0.1.0-3` and its matching Synology platform list (`x86_64` → all DSM 7.2 x64 platforms, `aarch64` → `rtd1296 rtd1619b armada37xx`, universal → the union), `conf/privilege` with only `run-as: package`/`sc-dockup` (no `join-groupname`, `tool` or `capabilities`), 72/256 px icons, executable scripts and a gzip-compressed `package.tgz` payload.
- `package.tgz` contains a 9.9 MiB x86_64 / 9.2 MiB aarch64 static `dockup` binary, `ui/config`, seven main-menu icons and `port_conf/dockup.sc`. The universal package contains both binaries and a `dockup` launcher; running it on the x86_64 build host printed version `0.1.0`.
- Local lifecycle run after hardening: start, `/api/health`, setup-token creation/mode, stop, PID removal, port closed; earlier kill -9 -> status 1 and restart checks remain valid. Full DSM Package Center lifecycle is external.
- spksrc draft: `make -n -C /tmp/spksrc/spk/dockup ARCH=x64 TCVERSION=7.2 spk-stage2` (after copying the overlay into a sparse `SynoCommunity/spksrc` clone) parsed and generated INFO (`arch` x64 platform list, `os_min_ver 7.2-64570`, admin port 8099), `conf/privilege` (`run-as package`, `join-groupname root`, `username sc-dockup`) and the service command. The `cross/dockup` cross-stage2 dry-run showed the `npm ci`/`npm run build` precompile, `go build -o .../dockup -trimpath -buildvcs=false -ldflags "-s -w -X ...Version=0.1.0" ./cmd/dockup` command and install to `target/bin/dockup`. The exact frontend recipe ran on the committed source with Node 22.23.5, and the exact Go command produced working x86_64 and aarch64 static binaries with version `0.1.0`. A local-mirror `spk-stage2` build produced `dockup_x64-7.2_0.1.0-1.spk` (4.2 MB) and `dockup_aarch64-7.2_0.1.0-1.spk` (3.7 MB); both had INFO (`os_min_ver 7.2-64570`, port 8099), privilege (`join-groupname root`), the service script with `SVC_WAIT_TIMEOUT=30`, and a static `bin/dockup`. The local host lacks ImageMagick `convert`, so icon generation used a shim; the official tag/digests and DSM install were not performed.

## External acceptance still required

1. Install the matching unsigned SPK on DSM 7.2 (x86_64 first; aarch64 when matching hardware is available), verify automatic start, port 8099, the DSM main-menu icon and start/stop in Package Center.
2. Verify the main-menu popup, firewall/port-forwarding registration and boot behavior with Container Manager.
3. Upgrade over a running install and confirm settings, policies, history, database and logs remain.
4. Verify the DSM notification category and recipient (`SYNO.SDS.DockUp`, administrators) on DSM 7.2.
5. Run `scripts/e2e-docker.sh` on a disposable Docker host for real pull/recreate/volume preservation.
6. Read the setup token from `/var/packages/dockup/var/setup.token`, complete first-run setup on the NAS, and confirm the file disappears and only the login screen remains on the next open.
7. Kill the service between stop/rename and health in an authorized disposable environment, restart it, and confirm the update journal restores the original container; also spot-check real 200-container list latency and first paint on the NAS.
8. Push the `v0.1.0` tag to `AMV007/docker_control`, generate `cross/dockup/digests`, build `spksrc/spk/dockup` for `ARCH=x64` and `ARCH=aarch64` from a real spksrc checkout, and install both packages on matching DSM 7.2 hardware.
9. Install with Package Center on DSM 7.2, then grant `sc-dockup` access to the Docker socket through a dedicated `docker` group (`synogroup --add docker`, `synogroup --memberadd docker sc-dockup`, `chown root:docker /var/run/docker.sock`, restart DockUp). Confirm the UI can list containers. If the socket is still inaccessible, replace the manual group step with a reviewed privileged-helper design; do not submit until SynoCommunity maintainers approve the approach.
