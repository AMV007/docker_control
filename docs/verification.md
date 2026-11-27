# Verification

Checked on 2026-11-27 against `docs/TZ.md`, `docs/architecture.md` and `docs/screens.md`.
Status meanings: **Verified** = automated test or exercised locally; **Local only** = structure or lifecycle verified here, DSM acceptance remains; **External** = requires the NAS, real Docker or a live notification endpoint.

## Functional requirements

| ID | Status | Evidence |
| --- | --- | --- |
| FR-3.1.1 | Verified | `internal/httpapi/api_test.go`, `web/src/screens/Containers.test.tsx` (error + retry), Playwright list test |
| FR-3.1.2 | Verified | Compose labels in `api_test.go` and `planner_test.go`; grouped and toggle flow in Playwright |
| FR-3.1.3 | Verified | `web/src/screens/Containers.test.tsx` search/filter and global summary tests |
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
| FR-3.3.5 | Verified | Rollback and rollback-failure pipeline tests; Playwright rollback flow |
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
| FR-3.5.3 | Verified | Webhook payload, secret header and status tests |
| FR-3.5.4 | Verified | Event-selection dispatcher tests |
| FR-3.5.5 | Verified | Channel failures are isolated from run results and history |
| FR-3.6.1 | Verified | History persistence and pipeline tests, including status, trigger and run ID |
| FR-3.6.2 | Verified | History API pagination/filter tests and `History.test.tsx` |
| FR-3.6.3 | Verified | Detail endpoint and `ContainerDetails.test.tsx` history/empty state |
| FR-3.7.1 | Verified | Auth manager and API setup tests |
| FR-3.7.2 | Verified | Bcrypt, cookie, session epoch and rate-limit tests |
| FR-3.7.3 | Verified | CSRF/origin/header tests, secret masking tests, database mode test |
| FR-3.7.4 | Verified | Settings validation/persistence tests; live scheduler/notifier reload paths |
| FR-3.7.5 | Verified | Theme tests, component accessibility tests, Playwright 360 px layout |
| FR-3.8.1 | Local only | SPK structure, main-menu config, icon sizes and port declaration validate; installation and automatic start require DSM |
| FR-3.8.2 | Local only | Lifecycle start/health/crash status/stop/restart exercised locally; Package Center status requires DSM |
| FR-3.8.3 | Local only | Upgrade scripts create/retain `var` and never delete data; actual DSM upgrade requires NAS |
| FR-3.8.4 | Verified | `internal/logging/rotate_test.go` checks 5 MB threshold, three files and 0600 mode |
| FR-3.8.5 | Verified | `make spk` rejects `--fake-engine` in lifecycle scripts; Playwright demo banner and API demo flag |

## Non-functional requirements

| ID | Status | Evidence |
| --- | --- | --- |
| NFR-1 | Verified | Auth/CSRF/masking/permission tests; Docker adapter exposes only list/inspect/pull/create/start/stop/remove/rename/network/wait operations; notification errors redact secrets |
| NFR-2 | Verified | Pipeline rollback/failure tests, run-manager serialization tests and bbolt transactions |
| NFR-3 | Verified locally | 200-container service list 8 ms end-to-end; service RSS 16.7 MB with 200 fake containers; binary 10.3 MB and gzip JS 105 KB; headless Chromium first contentful paint 72 ms. NAS-specific timings remain an external check |
| NFR-4 | Local only | Static x86_64 build, Docker SDK API negotiation, registry v2 tests; real Docker Engine and DSM install require the NAS |
| NFR-5 | Verified | JSON slog includes `run_id`; history exposes `runId`; update-log regression test added (`TestUpdateLogsIncludeRunID`) |
| NFR-6 | Verified | Go/Vitest/Playwright suites, SPK validator run by `make spk`, and `scripts/e2e-docker.sh` provided |
| NFR-7 | Verified | Semantic landmarks, labeled controls, keyboard/focus and reduced-motion tests; Playwright covers the mobile main flow |

## Command evidence

- `make build`, `make test`, `make lint`, `make e2e` and `make spk` pass locally; `make spk` runs `packaging/validate-spk.sh`.
- The SPK is `build/dist/dockup-0.1.0-x86_64.spk`, 4.0 MB, containing `INFO`, 72/256 px icons, `conf/`, executable scripts and 4.0 MB `package.tgz`.
- `package.tgz` contains the 9.8 MiB static `dockup` binary, `ui/config`, seven main-menu icons and `port_conf/dockup.sc`.
- Local lifecycle run: start, `/api/health`, kill -9 -> status 1, stop, restart, PID removal and 0600 log mode.

## External acceptance still required

1. Install the unsigned SPK on DSM 7.2 x86_64, verify automatic start, port 8099, the DSM main-menu icon and start/stop in Package Center.
2. Verify the main-menu popup, firewall/port-forwarding registration and boot behavior with Container Manager.
3. Upgrade over a running install and confirm settings, policies, history, database and logs remain.
4. Verify the DSM notification category and recipient (`SYNO.SDS.DockUp`, administrators) on DSM 7.2.
5. Run `scripts/e2e-docker.sh` on a disposable Docker host for real pull/recreate/volume preservation.
6. Spot-check RSS and first paint on the NAS; the local measurements are already well below the NFR-3 thresholds.
