#!/bin/sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
VERSION="$(cat "$ROOT/VERSION")"
SPK_REV="$(cat "$ROOT/packaging/SPK_REV")"
SPK_VERSION="$VERSION-$SPK_REV"
ARCH="${1:-x86_64}"
X86_64_PLATFORMS="apollolake avoton braswell broadwell broadwellnk broadwellnkv2 broadwellntbap bromolow denverton epyc7002 epyc7003 epyc7003ntb geminilake geminilakenk grantley icelaked kvmx64 purley r1000 r1000nk v1000 v1000nk"
AARCH64_PLATFORMS="rtd1296 rtd1619b armada37xx"
case "$ARCH" in
  x86_64)
    INFO_ARCH="$X86_64_PLATFORMS"
    ;;
  aarch64)
    INFO_ARCH="$AARCH64_PLATFORMS"
    ;;
  universal)
    INFO_ARCH="$X86_64_PLATFORMS $AARCH64_PLATFORMS"
    ;;
  *)
    echo "Unsupported SPK architecture: $ARCH" >&2
    exit 1
    ;;
esac
SPK="${2:-$ROOT/build/dist/dockup-$SPK_VERSION-$ARCH.spk}"
fail() {
  echo "SPK validation failed: $*" >&2
  exit 1
}

[ -f "$SPK" ] || fail "package not found: $SPK"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM

[ "$(od -An -tx1 -N2 "$SPK" | tr -d ' \n')" != "1f8b" ] || fail "SPK must be an uncompressed tar archive"
tar -xf "$SPK" -C "$TMP"
for path in INFO PACKAGE_ICON.PNG PACKAGE_ICON_256.PNG package.tgz conf/privilege conf/resource scripts/start-stop-status scripts/preinst scripts/postinst scripts/preuninst scripts/postuninst scripts/preupgrade scripts/postupgrade; do
  [ -e "$TMP/$path" ] || fail "missing $path"
done

value() {
  sed -n "s/^$1=\"\(.*\)\"$/\1/p" "$TMP/INFO"
}

[ "$(value package)" = "dockup" ] || fail "INFO package must be dockup"
[ "$(value arch)" = "$INFO_ARCH" ] || fail "INFO arch must be $INFO_ARCH"
[ "$(value version)" = "$SPK_VERSION" ] || fail "INFO version must match VERSION with revision ($SPK_VERSION)"
[ "$(value adminport)" = "8099" ] || fail "INFO adminport must be 8099"
[ "$(value dsmuidir)" = "ui" ] || fail "INFO dsmuidir must be ui"
[ -n "$(value dsmappname)" ] || fail "INFO dsmappname is required"
[ "$(value os_min_ver)" = "7.2-64570" ] || fail "INFO os_min_ver must target DSM 7.2"
[ ! -d "$TMP/ui" ] || fail "UI must live inside package.tgz, not the SPK root"
grep -q '"run-as": "package"' "$TMP/conf/privilege" || fail "conf/privilege must run as the package user"
if grep -q '"join-groupname"' "$TMP/conf/privilege"; then
  fail "conf/privilege must not join a privileged group; use cap_dac_override"
fi
grep -q '"username": "sc-dockup"' "$TMP/conf/privilege" || fail "conf/privilege must use sc-dockup"
grep -q '"groupname": "synocommunity"' "$TMP/conf/privilege" || fail "conf/privilege must use the synocommunity group"
grep -q '"capabilities": "cap_dac_override"' "$TMP/conf/privilege" || fail "conf/privilege must grant cap_dac_override for the Docker socket"
grep -q 'port_conf/dockup.sc' "$TMP/conf/resource" || fail "conf/resource must register the port config"
for script in "$TMP"/scripts/*; do
  if grep -q -- '--fake-engine' "$script"; then
    fail "$(basename "$script") must not enable the fake engine"
  fi
done

png_size() {
  od -An -tu1 -j16 -N8 "$1" | awk '{print $1 * 16777216 + $2 * 65536 + $3 * 256 + $4 "x" $5 * 16777216 + $6 * 65536 + $7 * 256 + $8}'
}

binary_arch() {
  class="$(od -An -tu1 -j4 -N1 "$1" | tr -d ' ')"
  machine="$(od -An -tx1 -j18 -N2 "$1" | tr -d ' \n')"
  case "$class:$machine" in
    2:3e00) printf 'x86_64' ;;
    2:b700) printf 'aarch64' ;;
    *) printf 'unknown' ;;
  esac
}
[ "$(png_size "$TMP/PACKAGE_ICON.PNG")" = "72x72" ] || fail "PACKAGE_ICON.PNG must be 72x72"
[ "$(png_size "$TMP/PACKAGE_ICON_256.PNG")" = "256x256" ] || fail "PACKAGE_ICON_256.PNG must be 256x256"

for script in "$TMP"/scripts/*; do
  [ -x "$script" ] || fail "$(basename "$script") must be executable"
  sh -n "$script" || fail "$(basename "$script") has a syntax error"
done

mkdir -p "$TMP/target"
tar -xzf "$TMP/package.tgz" -C "$TMP/target"
[ -x "$TMP/target/dockup" ] || fail "package.tgz must contain an executable dockup"
case "$ARCH" in
  universal)
    [ -x "$TMP/target/dockup-x86_64" ] || fail "universal package is missing dockup-x86_64"
    [ -x "$TMP/target/dockup-aarch64" ] || fail "universal package is missing dockup-aarch64"
    [ "$(binary_arch "$TMP/target/dockup-x86_64")" = "x86_64" ] || fail "dockup-x86_64 has the wrong architecture"
    [ "$(binary_arch "$TMP/target/dockup-aarch64")" = "aarch64" ] || fail "dockup-aarch64 has the wrong architecture"
    sh -n "$TMP/target/dockup" || fail "universal launcher has a syntax error"
    grep -q 'uname -m' "$TMP/target/dockup" || fail "universal launcher must detect the CPU"
    grep -q 'dockup-x86_64' "$TMP/target/dockup" || fail "universal launcher must select x86_64"
    grep -q 'dockup-aarch64' "$TMP/target/dockup" || fail "universal launcher must select aarch64"
    grep -q '"relpath": "dockup-x86_64"' "$TMP/conf/privilege" || fail "conf/privilege must grant capability to dockup-x86_64"
    grep -q '"relpath": "dockup-aarch64"' "$TMP/conf/privilege" || fail "conf/privilege must grant capability to dockup-aarch64"
    LC_ALL=C grep -aFq -- "$VERSION" "$TMP/target/dockup-x86_64" || fail "x86_64 binary version does not match VERSION"
    LC_ALL=C grep -aFq -- "$VERSION" "$TMP/target/dockup-aarch64" || fail "aarch64 binary version does not match VERSION"
    if grep -q -- '--fake-engine' "$TMP/target/dockup"; then
      fail "universal launcher must not enable the fake engine"
    fi
    ;;
  *)
    [ "$(binary_arch "$TMP/target/dockup")" = "$ARCH" ] || fail "binary architecture does not match $ARCH"
    grep -q '"relpath": "dockup"' "$TMP/conf/privilege" || fail "conf/privilege must grant capability to dockup"
    LC_ALL=C grep -aFq -- "$VERSION" "$TMP/target/dockup" || fail "binary version does not match VERSION"
    ;;
esac
[ -f "$TMP/target/ui/config" ] || fail "package.tgz is missing ui/config"
[ -f "$TMP/target/port_conf/dockup.sc" ] || fail "package.tgz is missing port_conf/dockup.sc"
for size in 16 24 32 48 64 72 256; do
  icon="$TMP/target/ui/images/icon_$size.png"
  [ -f "$icon" ] || fail "package.tgz is missing icon_$size.png"
  [ "$(png_size "$icon")" = "${size}x${size}" ] || fail "icon_$size.png must be ${size}x${size}"
done
grep -q '"port": "8099"' "$TMP/target/ui/config" || fail "main-menu config must use port 8099"
grep -Fq "$(value dsmappname)" "$TMP/target/ui/config" || fail "dsmappname must match the main-menu config"
grep -q 'dst.ports="8099/tcp"' "$TMP/target/port_conf/dockup.sc" || fail "port config must declare 8099/tcp"

echo "Validated $SPK"
echo "  version: $SPK_VERSION"
echo "  arch:    $ARCH"
echo "  platforms: $INFO_ARCH"
echo "  DSM:     $(value os_min_ver)"
