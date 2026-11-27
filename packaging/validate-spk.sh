#!/bin/sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
VERSION="$(cat "$ROOT/VERSION")"
SPK="${1:-$ROOT/build/dist/dockup-$VERSION-x86_64.spk}"
fail() {
  echo "SPK validation failed: $*" >&2
  exit 1
}

[ -f "$SPK" ] || fail "package not found: $SPK"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM

tar -xzf "$SPK" -C "$TMP"
for path in INFO PACKAGE_ICON.PNG PACKAGE_ICON_256.PNG package.tgz conf/privilege conf/resource scripts/start-stop-status scripts/preinst scripts/postinst scripts/preuninst scripts/postuninst scripts/preupgrade scripts/postupgrade; do
  [ -e "$TMP/$path" ] || fail "missing $path"
done

value() {
  sed -n "s/^$1=\"\(.*\)\"$/\1/p" "$TMP/INFO"
}

[ "$(value package)" = "dockup" ] || fail "INFO package must be dockup"
[ "$(value arch)" = "x86_64" ] || fail "INFO arch must be x86_64"
[ "$(value version)" = "$VERSION" ] || fail "INFO version must match VERSION ($VERSION)"
[ "$(value adminport)" = "8099" ] || fail "INFO adminport must be 8099"
[ "$(value dsmuidir)" = "ui" ] || fail "INFO dsmuidir must be ui"
[ -n "$(value dsmappname)" ] || fail "INFO dsmappname is required"
[ "$(value os_min_ver)" = "7.2-64570" ] || fail "INFO os_min_ver must target DSM 7.2"
[ ! -d "$TMP/ui" ] || fail "UI must live inside package.tgz, not the SPK root"
grep -q '"run-as": "root"' "$TMP/conf/privilege" || fail "conf/privilege must run as root"
grep -q 'port_conf/dockup.sc' "$TMP/conf/resource" || fail "conf/resource must register the port config"
for script in "$TMP"/scripts/*; do
  if grep -q -- '--fake-engine' "$script"; then
    fail "$(basename "$script") must not enable the fake engine"
  fi
done

png_size() {
  od -An -tu1 -j16 -N8 "$1" | awk '{print $1 * 16777216 + $2 * 65536 + $3 * 256 + $4 "x" $5 * 16777216 + $6 * 65536 + $7 * 256 + $8}'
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
[ "$("$TMP/target/dockup" --version)" = "$VERSION" ] || fail "binary version does not match VERSION"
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
echo "  version: $VERSION"
echo "  arch:    x86_64"
echo "  DSM:     $(value os_min_ver)"
