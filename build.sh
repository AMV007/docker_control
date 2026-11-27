#!/usr/bin/env bash
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT"

usage() {
  cat <<'EOF'
Usage: ./build.sh [options] [arch ...]

Build DockUp SPK packages locally.

Architectures:
  x86_64       Intel/AMD 64-bit
  aarch64      64-bit ARM (Synology armv8)
  all          both architectures (default)

Options:
  -c, --clean  remove previous build output before building
  -h, --help   show this help

Examples:
  ./build.sh
  ./build.sh x86_64
  ./build.sh --clean aarch64
EOF
}

clean=0
archs=()

for arg in "$@"; do
  case "$arg" in
    -h|--help)
      usage
      exit 0
      ;;
    -c|--clean)
      clean=1
      ;;
    all)
      archs+=(x86_64 aarch64)
      ;;
    x86_64|aarch64)
      archs+=("$arg")
      ;;
    *)
      echo "Unsupported argument: $arg" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [ "${#archs[@]}" -eq 0 ]; then
  read -r -a archs <<<"${SPK_ARCHS:-x86_64 aarch64}"
fi

unique=()
for arch in "${archs[@]}"; do
  case " ${unique[*]-} " in
    *" $arch "*) ;;
    *) unique+=("$arch") ;;
  esac
done
archs=("${unique[@]}")

for arch in "${archs[@]}"; do
  case "$arch" in
    x86_64|aarch64) ;;
    *)
      echo "Unsupported architecture: $arch (expected x86_64 or aarch64)" >&2
      exit 2
      ;;
  esac
done

for cmd in make node npm; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Missing required command: $cmd" >&2
    exit 1
  fi
done

make tools

if [ "$clean" -eq 1 ]; then
  echo "Cleaning build output..."
  make clean
fi

echo "Building SPK: ${archs[*]}"
make spk SPK_ARCHS="${archs[*]}"

echo
echo "Built packages:"
for arch in "${archs[@]}"; do
  package="build/dist/dockup-$(cat VERSION)-$arch.spk"
  if [ ! -f "$package" ]; then
    echo "Expected package was not created: $package" >&2
    exit 1
  fi
  ls -lh "$package"
  sha256sum "$package"
done
