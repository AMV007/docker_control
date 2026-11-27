# DockUp spksrc port

This directory is a staging overlay for a future `SynoCommunity/spksrc` pull request. It is not a standalone spksrc checkout and it is not used by the local `make spk` build. A local-mirror build assembled both packages; the public tag, digests and DSM install are still pending. ImageMagick `convert` is required for the package icons; the local host used a shim, so the official build still needs ImageMagick.

## Layout

```text
cross/dockup/Makefile          Go build plus the React frontend build
cross/dockup/PLIST.auto        auto-generate the installed-file list
spk/dockup/Makefile            DSM package metadata and service variables
spk/dockup/PLIST.auto          auto-generate the package PLIST
spk/dockup/src/icon.png        256 px package icon
spk/dockup/src/service-setup.sh
```

Both `PLIST.auto` markers are required: the cross one lets spksrc build the installed-file list, and the package one turns that list into the final `PLIST` used by the copy stage.

Copy the two package directories into a fork of `SynoCommunity/spksrc`:

```sh
cp -R spksrc/cross/dockup  /path/to/spksrc/cross/
cp -R spksrc/spk/dockup    /path/to/spksrc/spk/
```

## Source prerequisite

The cross Makefile points at:

```text
https://github.com/AMV007/docker_control/archive/refs/tags/v0.1.0.tar.gz
```

The repository is public, but the `v0.1.0` tag does not exist yet. Create and push it before the spksrc build can download the source. GitHub names the extracted directory after the repository and tag (`docker_control-0.1.0`), which is why `PKG_DIR` is not `dockup-0.1.0`. Change `PKG_DIST_SITE`, `PKG_DIST_FILE`, `PKG_DIR` and `HOMEPAGE` together if the final repository URL or name differs.

## Build

From the spksrc root:

```sh
make -C spk/dockup ARCH=x64 TCVERSION=7.2
make -C spk/dockup ARCH=aarch64 TCVERSION=7.2
```

Spksrc uses `x64` for Intel/AMD and `aarch64` for 64-bit ARM. The package rejects ARMv5/ARMv7/i686/PPC through `UNSUPPORTED_ARCHS`; Container Manager does not ship a 32-bit ARM package. `OS_MIN_VER` is pinned to `7.2-64570` to match the local package rather than the newer default build of the 7.2 toolchain.

The cross build uses `native/nodejs-22` and `native/go`. The frontend is built with `npm ci --include=dev && npm run build` before `go build ./cmd/dockup`, and the binary is installed as `target/bin/dockup`.

`GO_BUILD_ARGS` deliberately contains only flags. spksrc appends `-buildvcs=false` and `-ldflags` after that value, so putting `./cmd/dockup` in `GO_BUILD_ARGS` would make Go treat the trailing flags as package paths. The port uses a small custom `COMPILE_TARGET` to keep `./cmd/dockup` last.

## Docker socket access

DockUp needs write access to `/var/run/docker.sock`. The package uses:

```make
SERVICE_USER = auto
DOCKER_GROUP ?= root
SYSTEM_GROUP = $(DOCKER_GROUP)
```

This creates the package service user `sc-dockup` and asks DSM to join it to the group that owns the Docker socket. The default assumes a root-owned `root:root 0660` socket. If the NAS exposes the socket through a dedicated `docker` group, build with:

```sh
make -C spk/dockup ARCH=x64 TCVERSION=7.2 DOCKER_GROUP=docker
```

Before publishing, verify on the target NAS:

```sh
ls -ln /var/run/docker.sock
getent group docker
```

SynoCommunity normally requires non-root services, and DSM 7 blocks `run-as: root` for unsigned packages. The `SYSTEM_GROUP=root` approach still needs maintainer approval and a real DSM test; do not submit it as a silently rooted package. If root-group membership is rejected, the port needs a reviewed privileged-helper or socket-permission design instead.

## Service behaviour

The service command is:

```text
/var/packages/dockup/target/bin/dockup \
  --port 8099 \
  --data /var/packages/dockup/var/dockup.db \
  --log /var/packages/dockup/var/dockup.log
```

`service_prestart` logs a missing or inaccessible Docker socket but does not prevent startup, so DockUp can start before Container Manager or recover after the socket appears. The generic spksrc start-stop script waits for the process PID, not `/api/health`; the local `packaging/scripts/start-stop-status` adds the health wait. Add a health probe before publication if package-center start/repair behavior needs the same guarantee.

Spksrc generates the package privilege, port/firewall resource and DSM main-menu configuration from the Makefile. Do not copy the local `packaging/conf`, `packaging/port_conf` or `packaging/ui` files into this overlay. The local package remains the signed/manual-install path; the spksrc port is the source-build path.

## Before opening a pull request

1. Push the `v0.1.0` tag to `AMV007/docker_control` and verify the archive URL and extracted directory name.
2. Generate `cross/dockup/digests` with `make -C cross/dockup ARCH=x64 TCVERSION=7.2 digests` and commit it; spksrc verifies MD5/SHA1/SHA256 before every build.
3. Build both architectures from a clean spksrc checkout.
4. Install both packages on DSM 7.2 x86_64/aarch64, verify `sc-dockup` can access the Docker socket, then test setup, inventory, one successful update and one rollback.
5. Ask SynoCommunity maintainers about Docker socket access before submitting.
6. Update `README.md` and `docs/STATUS.md` in this repository after the port is validated.
