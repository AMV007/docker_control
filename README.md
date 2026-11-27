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
- Packaging: Synology SPK (DSM 7.2; x86_64 and aarch64 variants).

## Repository layout

```
build.sh            local SPK build wrapper
cmd/dockup/         service entry point
internal/           backend packages (see docs/architecture.md)
web/                React app
packaging/          SPK metadata, lifecycle scripts, UI registration and validation
spksrc/             draft SynoCommunity spksrc overlay (cross/dockup, spk/dockup)
docs/               requirements, screens, architecture, status, memory
scripts/            real-Docker E2E helper
```

## Development

Prerequisites: Linux, Node.js 20+, Go 1.26+. Docker is optional (needed only for the real-Docker E2E script).

```sh
./build.sh             # build both SPK packages plus the universal one (installs Go/UI deps as needed)
./build.sh x86_64      # build one SPK
make tools             # checks/installs local Go toolchain if needed (see Makefile)
make dev-api           # backend on :8099 with --fake-engine
make dev-web           # Vite dev server with API proxy
make test              # Go + Vitest + frontend type checks
make lint              # go vet, gofmt check, ESLint, tsc
make build             # static binary + embedded UI in build/
make e2e               # Playwright against the seeded fake engine
make spk               # build/dist/dockup-<version>-<rev>-{x86_64,aarch64,universal}.spk
make validate-spk      # rebuild and validate all SPK variants
```

Run without Docker using the seeded fake engine:

```sh
./build/dockup --fake-engine --port 8099
```

Demo mode stores its database in `data/dockup.db`. Use `--data /path/to/dockup.db` to override it. The first browser visit asks for a one-time setup token and an admin password (minimum 10 characters); there is no default password. Read the token with `cat data/setup.token` (the service logs its path). The file is created with mode 0600 and removed after setup.

`--fake-engine` seeds five containers (a three-service storefront project, a worker that always fails its post-update health check, and an unsafe auto-remove mailer), deterministic registry checks, auto-update policies, schedule settings and a previous run. Every response is marked `demo: true` and the UI shows the demo banner.

`make e2e` starts a fresh demo instance on port 8098, resets `build/e2e/`, and runs Playwright against Chromium. The browser is downloaded once into `$HOME/.cache/ms-playwright`; override `E2E_BROWSERS_PATH` if browsers live elsewhere. The E2E test reads the generated `build/e2e/setup.token`. It covers setup, login, listing, policy toggles, checks, a successful update, a rolled-back update, history, settings, themes and the 360 px mobile layout.

### Real-Docker E2E

`scripts/e2e-docker.sh` is for a disposable machine with a reachable Docker daemon. It builds a local `registry:2`, publishes two versions of a tiny health-checked image, starts one selected and one unselected container, runs a real check and update through DockUp, then asserts the image ID, environment, labels, port and named volume were preserved and that the unselected container stayed untouched. It needs the repository build prerequisites plus Docker, and uses ports 5001, 18080 and 8097. Override them with `DOCKUP_E2E_REGISTRY_PORT`, `DOCKUP_E2E_APP_PORT`, `DOCKUP_E2E_PORT` and the password with `DOCKUP_E2E_PASSWORD`.

## Install on Synology

Prerequisite: DSM 7.2 with Docker or Container Manager installed and its socket available at `/var/run/docker.sock`. The package requests no root privileges: it runs as the DSM package user `sc-dockup`, and the NAS administrator grants that user Docker socket access after installation (step 2a). Choose the package matching the NAS CPU:

| NAS CPU | Package | Synology `INFO.arch` platforms |
| --- | --- | --- |
| Intel/AMD 64-bit | `dockup-<version>-<rev>-x86_64.spk` | `apollolake`, `geminilake`, `r1000`, `v1000`, `kvmx64`, ... |
| 64-bit ARM (Synology `armv8`) | `dockup-<version>-<rev>-aarch64.spk` | `rtd1296`, `rtd1619b`, `armada37xx` |
| Either, if unsure | `dockup-<version>-<rev>-universal.spk` | union of both lists |

`make spk` builds the two architecture packages plus a universal package in `build/dist/` by default; `SPK_UNIVERSAL=0 make spk` disables the universal one. The universal package contains both static binaries and a launcher that selects by `uname -m`; it is a manual-install convenience, not the format used for SynoCommunity publication. The `INFO.arch` field lists DSM 7.2 platform codes, not just a single CPU name; `make validate-spk` checks the lists and both ELF architectures. `INFO.version` carries the Synology revision (`0.1.0-3`), and the outer `.spk` is an uncompressed tar; only the inner `package.tgz` is gzip-compressed. If Package Center reports **Invalid file format**, first confirm that the package matches the NAS CPU architecture (x86_64 vs armv8). The local package must not contain `"run-as": "root"`, `join-groupname`, `tool` or `capabilities`; Package Center rejects all of them. It runs as `sc-dockup`; Docker access is granted by the administrator after installation through the dedicated `docker` group.

ARMv7 is not supported: Synology Container Manager ships only x86_64 and armv8 packages, and the older Docker package is x86_64-only. A 32-bit ARM package would install but could not talk to Docker.

### A. Manual SPK install (without SynoCommunity)

1. Build the packages on a Linux x86_64 machine with `./build.sh` (or `make spk`), or copy the matching `.spk` from `build/dist/`. If you are unsure about the NAS CPU, use the universal package.
2. In DSM, open **Package Center → Manual Install**, select the `.spk`, and accept the third-party/unsigned-package warning. DSM 7 always shows a warning for packages that are not signed by Synology. If an older DSM still exposes a trust-level setting, allow packages from any publisher; DSM 7 normally does not require this. Use the `0.1.0-3` files; the earlier `0.1.0-1` and `0.1.0-2` packages requested root-group or capability privileges and are rejected by Package Center.
2a. Grant the package user access to the Docker socket. In an SSH session with an administrator account:
   ```sh
   sudo synogroup --add docker 2>/dev/null || true
   sudo synogroup --memberadd docker sc-dockup
   sudo chown root:docker /var/run/docker.sock
   sudo synopkg restart dockup
   ```
   On older DSM builds use `--member` instead of `--memberadd`. The dedicated `docker` group avoids adding `sc-dockup` to the privileged `root` group. The group and socket ownership normally survive reboots and DSM upgrades; if Container Manager recreates the socket as `root:root`, repeat the `chown` and restart DockUp.
3. Open **DockUp** from the DSM main menu (or `http://<nas>:8099`).
4. Read the one-time token from `/var/packages/dockup/var/setup.token`, enter it with the new admin password, and create the password. The file is owner-only (0600), so File Station cannot read it directly. With SSH, use `sudo cat /var/packages/dockup/var/setup.token`. Without SSH, create a one-time root Task Scheduler task that copies it to a shared folder:
   ```sh
   cp /var/packages/dockup/var/setup.token /volume1/Public/dockup-token.txt
   chmod 644 /volume1/Public/dockup-token.txt
   ```
   Replace `/volume1/Public` with a shared folder that exists on the NAS, open the file in File Station, then delete it after setup. The token file is removed by DockUp after the password is created.
5. Tick the containers to keep updated and set a schedule/window in **Settings**.

### No-SSH Docker access setup

SSH is not required. DSM's **Task Scheduler** can run the same one-time root setup from the web UI:

1. Open **Control Panel → Task Scheduler → Create → Scheduled Task → User-defined script**.
2. On **General**, name the task (for example `DockUp Docker access`) and select user **root**. Set the schedule to **Manually** for the one-time setup.
3. On **Task Settings**, paste:
   ```sh
   synogroup --add docker 2>/dev/null || true
   synogroup --memberadd docker sc-dockup
   chown root:docker /var/run/docker.sock
   /usr/syno/bin/synopkg restart dockup 2>/dev/null || /usr/syno/bin/synopkg start dockup
   ```
4. Save the task, select it in the task list and click **Run**.
5. Open DockUp again.

If Container Manager recreates the socket as `root:root` after a reboot, edit the task and add a **Boot-up** trigger, or create a second boot task with a short wait before `chown`:

   ```sh
   while [ ! -S /var/run/docker.sock ]; do sleep 2; done
   synogroup --add docker 2>/dev/null || true
   synogroup --memberadd docker sc-dockup 2>/dev/null || true
   chown root:docker /var/run/docker.sock
   /usr/syno/bin/synopkg restart dockup 2>/dev/null || /usr/syno/bin/synopkg start dockup
   ```

### QuickConnect and the Open button

Synology QuickConnect does not proxy third-party package UIs. When DSM is configured for QuickConnect, the Package Center **Open** button can show “this package has no access via QuickConnect” even though DockUp is running. Open `http://<NAS-LAN-IP>:8099` directly from the local network, or use DDNS/VPN/DSM Application Portal for remote access; QuickConnect is not a supported route for this port.

### Why this cannot be fully automatic

DSM 7 rejects unsigned packages that request `run-as: root`, `join-groupname` for `root`/`administrators`, or a privileged `tool` capability. The Docker socket is `root:root 0660`, so the one-time administrator task is the supported way to grant access without making the package privileged. A fully automatic install requires a Synology-signed package or a separately supplied container image launched with `/var/run/docker.sock` mounted; the current SPK does not do either.

Manual installs do not receive automatic package updates. Install a newer `.spk` over the old one; the database and logs under `/var/packages/dockup/var/` are preserved. The packaged service always starts without `--fake-engine`. Runtime logs are written to `/var/packages/dockup/var/dockup.log` and rotated at 5 MB, keeping three files; the database is `/var/packages/dockup/var/dockup.db`.

### B. Install from SynoCommunity

DockUp is **not published in SynoCommunity yet**. After the package is accepted there, installation is:

1. **Package Center → Settings → Package Sources → Add**.
2. Name: `SynoCommunity`; Location: `https://packages.synocommunity.com`.
3. Open **Package Center → Community**, search for **DockUp**, and click **Install**.
4. Accept the DSM 7 third-party warning and complete the setup-token flow from step A4.

Packages installed this way are updated through Package Center. Do not add the repository expecting DockUp to appear until the submission described below has been merged and activated.

## Publish to SynoCommunity

`packages.synocommunity.com` is a package repository, not an upload target. You cannot upload an `.spk` there directly. Packages are built from source by the public [`SynoCommunity/spksrc`](https://github.com/SynoCommunity/spksrc) repository, then published and activated by SynoCommunity maintainers.

### What must be true before submission

- The source repository is public at [`AMV007/docker_control`](https://github.com/AMV007/docker_control), has the MIT `LICENSE`, and has a reproducible build for the supported architectures. The private GitLab origin remains the working remote. `spksrc/cross/dockup/Makefile` downloads `https://github.com/AMV007/docker_control/archive/refs/tags/v0.1.0.tar.gz`; the GitHub `v0.1.0` tag still has to be created and pushed, then `cross/dockup/digests` must be generated.
- A draft spksrc overlay is staged in `spksrc/cross/dockup` and `spksrc/spk/dockup`; see [`spksrc/README.md`](spksrc/README.md). It has been dry-run and built locally for `x64` and `aarch64` against a local source mirror, but not yet from the public `v0.1.0` tag or installed on DSM. The local `make spk` output is a prebuilt convenience package, not a substitute for the spksrc source port.
- The Docker-socket design still needs maintainer approval. The local package runs entirely as `sc-dockup` and requests no root, group or capability; the administrator grants socket access through a dedicated `docker` group after install. The spksrc draft still uses a root-group fallback that needs maintainer approval and a real DSM test. Docker socket access is root-equivalent, so do not submit either model as a silently privileged package.
- DSM 7.2 architectures are tested: `x64` (Intel/AMD) and `aarch64` (64-bit ARM). ARMv7 is not supported because Container Manager is not available for 32-bit ARM NAS models.

### Submission workflow

1. Ask maintainers first in a GitHub issue or the SynoCommunity Discord `#package-dev` channel, especially about Docker socket/root access.
2. Fork `SynoCommunity/spksrc`, create a branch (for example `add-dockup`), and copy the staged overlay:
   ```sh
   cp -R spksrc/cross/dockup  /path/to/spksrc/cross/
   cp -R spksrc/spk/dockup    /path/to/spksrc/spk/
   ```
   The cross Makefile builds the React UI with `native/nodejs-22` and the Go binary with `native/go`; the package Makefile declares the service, port and the provisional root-group fallback.
3. Generate the source checksums after the tag exists, then build the spksrc package for the supported archs (spksrc uses `x64`, not the local `x86_64` label):
   ```sh
   make -C cross/dockup ARCH=x64 TCVERSION=7.2 digests
   make -C spk/dockup ARCH=x64 TCVERSION=7.2
   make -C spk/dockup ARCH=aarch64 TCVERSION=7.2
   ```
4. Install each built `.spk` from `packages/` on a matching DSM 7.2 NAS. Verify Package Center install/upgrade, start/stop, the setup token, Docker inventory, one update and one rollback, settings persistence and notifications.
5. Commit with the `DockUp:` prefix, push, and open a pull request against `SynoCommunity/spksrc:master`. Follow the repository PR template and include the exact DSM/model/architecture test matrix. Address review comments with additional commits instead of force-pushing.
6. After merge, SynoCommunity CI builds and publishes the packages; a maintainer activates the test build and then the version in the SynoCommunity admin panel. Users then install through option B.

Useful references: [contributing](https://docs.synocommunity.com/contributing/), [build workflow](https://docs.synocommunity.com/developer-guide/basics/build-workflow/), [Go package type](https://docs.synocommunity.com/developer-guide/package-types/go/), [publishing](https://docs.synocommunity.com/developer-guide/publishing/), and [repository activation](https://docs.synocommunity.com/developer-guide/publishing/repository-activation/).

## Security

- The local service and the spksrc draft run as the DSM package user `sc-dockup`. The local package requests no root or capability; the administrator grants it access to the Docker socket through the dedicated `docker` group. The spksrc draft is still provisionally joined to the socket group (configurable with `DOCKER_GROUP`). The web UI is protected by a password (bcrypt), a one-time first-run setup token stored with mode 0600, rate-limited login, signed HttpOnly session cookies and CSRF checks. The setup token is never logged or returned by the API.
- Bind the port to your LAN only or put DockUp behind the DSM reverse proxy with HTTPS. Do not expose port 8099 to the internet.
- Secrets (Telegram token, registry passwords, webhook secret) are stored in a 0600 database and never returned by the API.

See [docs/architecture.md](docs/architecture.md) for internals, [docs/TZ.md](docs/TZ.md) for requirements and [docs/verification.md](docs/verification.md) for verification evidence and the remaining NAS checks.

## License

MIT. See [LICENSE](LICENSE).
