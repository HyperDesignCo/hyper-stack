#!/bin/bash
# Builds redis-server for macOS (Apple Silicon and Intel in one file) from the
# official source. Redis publishes no macOS build; this one is signed and
# notarized with the Hyper Stack programs (scripts/mac-app.sh) and attached to
# every release as redis-darwin.tar.gz. Runs on a Mac with Xcode.
#
#   scripts/mac-redis.sh <output folder>
set -euo pipefail

# Keep in step with RedisVersion in internal/runtime/direct/extras.go. The
# checksum is from github.com/redis/redis-hashes.
version=8.12.2
sha256=4e8d8d5d9922eff2357a1c091bf1dc88438c3cded5dd1a826b38d0a8dd667c00

out="$1"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
curl -fsSL "https://download.redis.io/releases/redis-$version.tar.gz" -o "$work/src.tar.gz"
echo "$sha256  $work/src.tar.gz" | shasum -a 256 -c -

for arch in arm64 x86_64; do
  mkdir "$work/$arch"
  tar -xzf "$work/src.tar.gz" -C "$work/$arch" --strip-components 1
  # libc malloc and no TLS: nothing to bundle beside the system libraries.
  MACOSX_DEPLOYMENT_TARGET=14.0 make -C "$work/$arch" -j"$(sysctl -n hw.ncpu)" BUILD_TLS=no MALLOC=libc \
    CC="clang -arch $arch" CXX="clang++ -arch $arch" redis-server >"$work/build-$arch.log" 2>&1 || { tail -60 "$work/build-$arch.log"; exit 1; }
done
mkdir -p "$out"
lipo -create "$work/arm64/src/redis-server" "$work/x86_64/src/redis-server" -output "$out/redis-server"
chmod +x "$out/redis-server"
lipo -info "$out/redis-server"
otool -L "$out/redis-server"
"$out/redis-server" --version
