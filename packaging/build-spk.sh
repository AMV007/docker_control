#!/bin/sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
VERSION="$(cat VERSION)"
SPK_REV="$(cat "$ROOT/packaging/SPK_REV")"
SPK_VERSION="$VERSION-$SPK_REV"
ARCH="${1:-x86_64}"
X86_64_PLATFORMS="apollolake avoton braswell broadwell broadwellnk broadwellnkv2 broadwellntbap bromolow denverton epyc7002 epyc7003 epyc7003ntb geminilake geminilakenk grantley icelaked kvmx64 purley r1000 r1000nk v1000 v1000nk"
AARCH64_PLATFORMS="rtd1296 rtd1619b armada37xx"
case "$ARCH" in
  x86_64)
    INFO_ARCH="$X86_64_PLATFORMS"
    BIN="${2:-$ROOT/build/dockup-x86_64}"
    ;;
  aarch64)
    INFO_ARCH="$AARCH64_PLATFORMS"
    BIN="${2:-$ROOT/build/dockup-aarch64}"
    ;;
  universal)
    INFO_ARCH="$X86_64_PLATFORMS $AARCH64_PLATFORMS"
    BIN_X86="${2:-$ROOT/build/dockup-x86_64}"
    BIN_ARM="${3:-$ROOT/build/dockup-aarch64}"
    ;;
  *)
    echo "Unsupported SPK architecture: $ARCH" >&2
    exit 1
    ;;
esac
tool_entry() {
  printf '    {\n      "relpath": "%s",\n      "user": "package",\n      "group": "package",\n      "capabilities": "cap_dac_override",\n      "permission": "0755"\n    }' "$1"
}

STAGE="$ROOT/build/spk/$ARCH"
ROOT_DIR="$STAGE/root"
TARGET_DIR="$STAGE/package"
OUT_DIR="$ROOT/build/dist"
OUT="$OUT_DIR/dockup-$SPK_VERSION-$ARCH.spk"

if [ "$ARCH" = universal ]; then
  [ -x "$BIN_X86" ] || { echo "$BIN_X86 is missing; build the x86_64 binary first" >&2; exit 1; }
  [ -x "$BIN_ARM" ] || { echo "$BIN_ARM is missing; build the aarch64 binary first" >&2; exit 1; }
elif [ ! -x "$BIN" ]; then
  echo "$BIN is missing; build the $ARCH binary first" >&2
  exit 1
fi

rm -rf "$STAGE"
mkdir -p "$ROOT_DIR" "$TARGET_DIR/ui" "$TARGET_DIR/port_conf" "$OUT_DIR"

if [ "$ARCH" = universal ]; then
  install -m 0755 "$ROOT/packaging/launcher/dockup" "$TARGET_DIR/dockup"
  install -m 0755 "$BIN_X86" "$TARGET_DIR/dockup-x86_64"
  install -m 0755 "$BIN_ARM" "$TARGET_DIR/dockup-aarch64"
else
  install -m 0755 "$BIN" "$TARGET_DIR/dockup"
fi
cp -R "$ROOT/packaging/ui/." "$TARGET_DIR/ui/"
install -m 0644 "$ROOT/packaging/port_conf/dockup.sc" "$TARGET_DIR/port_conf/dockup.sc"
find "$TARGET_DIR" -type d -exec chmod 0755 {} +
find "$TARGET_DIR" -type f -exec chmod 0644 {} +
chmod 0755 "$TARGET_DIR/dockup"
[ "$ARCH" != universal ] || chmod 0755 "$TARGET_DIR/dockup-x86_64" "$TARGET_DIR/dockup-aarch64"

sed -e "s/^version=\"[^\"]*\"$/version=\"$SPK_VERSION\"/" \
    -e "s/^arch=\"[^\"]*\"$/arch=\"$INFO_ARCH\"/" \
    "$ROOT/packaging/INFO" >"$ROOT_DIR/INFO"
chmod 0644 "$ROOT_DIR/INFO"
install -m 0644 "$ROOT/packaging/PACKAGE_ICON.PNG" "$ROOT_DIR/PACKAGE_ICON.PNG"
install -m 0644 "$ROOT/packaging/PACKAGE_ICON_256.PNG" "$ROOT_DIR/PACKAGE_ICON_256.PNG"
cp -R "$ROOT/packaging/conf" "$ROOT_DIR/conf"
if [ "$ARCH" = universal ]; then
  TOOL_ENTRIES="$(tool_entry dockup-x86_64),
$(tool_entry dockup-aarch64)"
else
  TOOL_ENTRIES="$(tool_entry dockup)"
fi
awk -v tools="$TOOL_ENTRIES" '{ if ($0 == "@TOOL_ENTRIES@") print tools; else print }' \
  "$ROOT/packaging/conf/privilege" >"$ROOT_DIR/conf/privilege"
cp -R "$ROOT/packaging/scripts" "$ROOT_DIR/scripts"
find "$ROOT_DIR/conf" "$ROOT_DIR/scripts" -type d -exec chmod 0755 {} +
find "$ROOT_DIR/conf" -type f -exec chmod 0644 {} +
find "$ROOT_DIR/scripts" -type f -exec chmod 0755 {} +

tar --owner=0 --group=0 --numeric-owner -czf "$STAGE/package.tgz" -C "$TARGET_DIR" .
install -m 0644 "$STAGE/package.tgz" "$ROOT_DIR/package.tgz"

tar --owner=0 --group=0 --numeric-owner -cf "$OUT" -C "$ROOT_DIR" INFO package.tgz PACKAGE_ICON.PNG PACKAGE_ICON_256.PNG conf scripts
echo "Built $OUT"
