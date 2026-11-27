#!/bin/sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
VERSION="$(cat VERSION)"
STAGE="$ROOT/build/spk"
ROOT_DIR="$STAGE/root"
TARGET_DIR="$STAGE/package"
OUT_DIR="$ROOT/build/dist"
OUT="$OUT_DIR/dockup-$VERSION-x86_64.spk"

if [ ! -x "$ROOT/build/dockup" ]; then
  echo "build/dockup is missing; run make build first" >&2
  exit 1
fi

rm -rf "$STAGE"
mkdir -p "$ROOT_DIR" "$TARGET_DIR/ui" "$TARGET_DIR/port_conf" "$OUT_DIR"

install -m 0755 "$ROOT/build/dockup" "$TARGET_DIR/dockup"
cp -R "$ROOT/packaging/ui/." "$TARGET_DIR/ui/"
install -m 0644 "$ROOT/packaging/port_conf/dockup.sc" "$TARGET_DIR/port_conf/dockup.sc"
find "$TARGET_DIR" -type d -exec chmod 0755 {} +
find "$TARGET_DIR" -type f -exec chmod 0644 {} +
chmod 0755 "$TARGET_DIR/dockup"

install -m 0644 "$ROOT/packaging/INFO" "$ROOT_DIR/INFO"
install -m 0644 "$ROOT/packaging/PACKAGE_ICON.PNG" "$ROOT_DIR/PACKAGE_ICON.PNG"
install -m 0644 "$ROOT/packaging/PACKAGE_ICON_256.PNG" "$ROOT_DIR/PACKAGE_ICON_256.PNG"
cp -R "$ROOT/packaging/conf" "$ROOT_DIR/conf"
cp -R "$ROOT/packaging/scripts" "$ROOT_DIR/scripts"
find "$ROOT_DIR/conf" "$ROOT_DIR/scripts" -type d -exec chmod 0755 {} +
find "$ROOT_DIR/conf" -type f -exec chmod 0644 {} +
find "$ROOT_DIR/scripts" -type f -exec chmod 0755 {} +

tar --owner=0 --group=0 --numeric-owner -czf "$STAGE/package.tgz" -C "$TARGET_DIR" .
install -m 0644 "$STAGE/package.tgz" "$ROOT_DIR/package.tgz"

tar --owner=0 --group=0 --numeric-owner -czf "$OUT" -C "$ROOT_DIR" INFO package.tgz PACKAGE_ICON.PNG PACKAGE_ICON_256.PNG conf scripts
echo "Built $OUT"
