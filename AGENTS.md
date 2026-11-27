# DockUp — agent guide

DockUp is a Synology DSM 7.2 SPK package for x86_64 and aarch64 that auto-updates Docker containers via the Docker Engine API. Go backend with an embedded React SPA; per-container opt-in; health-checked recreation with rollback; scheduler with maintenance window; DSM/Telegram/webhook notifications; update history. See `README.md` for the product overview.

## Commands

```sh
./build.sh      # build both local SPK packages
make tools      # verify/install local Go toolchain
make dev-api    # backend :8099 with --fake-engine
make dev-web    # Vite dev server
make test       # Go tests + Vitest + frontend type check
make lint       # go vet, gofmt check, ESLint, tsc
make build      # static binary with embedded UI (build/dockup)
make e2e        # Playwright E2E (fake engine)
make spk        # build/dist/dockup-<version>-{x86_64,aarch64}.spk
make validate-spk
```

Single test examples: `go test ./internal/updater/...`, `npm --prefix web run test -- Containers`. Playwright E2E is serial and starts from a fresh database; run the whole `make e2e` target.

## Where to read

| Need | File |
| --- | --- |
| Product, requirement IDs, acceptance scenarios, out of scope | `docs/TZ.md` |
| Screens, states, flows, requirement mapping | `docs/screens.md` |
| Layers, modules, DI, data flow, API, storage, packaging, testing | `docs/architecture.md` |
| Current step, plan, backlog, journal | `docs/STATUS.md` |
| Requirement coverage and external acceptance | `docs/verification.md` |
| Environment facts, decisions, gotchas | `docs/memory.md` |
| Install and dev instructions | `README.md` |

Before a step, read its entry in `docs/STATUS.md`, then only the requirement IDs and architecture/screens sections it needs. Do not load every doc by default.

## Mandatory rules

- Follow the step order in `docs/STATUS.md`; one step at a time, ending green (build + tests + lint) and committed locally.
- Tests are mandatory for the recreate planner, updater pipeline, scheduler math, auth, notifiers and API handlers. A behavior change without a test is incomplete.
- Never test updates against real containers unless the user explicitly authorizes it; use the fake engine. `scripts/e2e-docker.sh` is for a separate Docker host.
- The packaged service must never enable `--fake-engine`; demo mode must stay visibly marked.
- Preserve the old container until the new one is healthy; never leave a container renamed/stopped after a failed update.
- Secrets are never logged or returned by the API. Do not run the service as a non-root user without a verified Docker socket permission path.
- Docs are the source of truth: update `docs/TZ.md` / `screens.md` / `architecture.md` in the same step as the behavior change, then `STATUS.md` and `memory.md`.
- UI is English; code, comments and docs are English. Chat with the user is Russian.
- Commit messages are short English, no AI/Claude mentions, no co-author trailers. Do not push.

## Subagents

Use subagents for bounded research, independent review or test analysis when it clearly saves time. Keep delegation inside the current plan step, never parallel edits to the same files; the main agent integrates, verifies and owns docs and commits.
