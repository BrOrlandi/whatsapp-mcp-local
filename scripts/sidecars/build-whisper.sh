#!/usr/bin/env bash
# Builds whisper-cli from whisper.cpp as one self-contained program: Metal on
# macOS (arm64 and x86_64 in one universal binary), plain CPU on Linux and
# Windows (cross-compiled with MinGW-w64), without OpenMP or shared libraries,
# so it runs on any machine of its kind without a runtime to install.
#
#   scripts/sidecars/build-whisper.sh <out-dir>               # native macOS or Linux
#   WHISPER_CROSS_WINDOWS=1 scripts/sidecars/build-whisper.sh <out-dir>  # Windows cross on Linux
#
# Windows cross-compilation requires x86_64-w64-mingw32-gcc and
# x86_64-w64-mingw32-g++ (Debian/Ubuntu: mingw-w64). The result is a
# statically linked whisper-cli.exe with no MSVC runtime dependency.
set -euo pipefail

VERSION="${WHISPER_VERSION:-1.9.2}"
OUT="$(mkdir -p "$1" && cd "$1" && pwd)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
curl -fsSL "https://github.com/ggml-org/whisper.cpp/archive/refs/tags/v${VERSION}.tar.gz" | tar -xz -C "$WORK"
src="$WORK/whisper.cpp-${VERSION}"

flags=(
  -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF
  -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF -DWHISPER_SDL2=OFF -DWHISPER_CURL=OFF
  -DGGML_NATIVE=OFF -DGGML_OPENMP=OFF
)
case "$(uname -s)" in
  Darwin)
    flags+=(-DGGML_METAL=ON -DGGML_METAL_EMBED_LIBRARY=ON -DCMAKE_OSX_ARCHITECTURES="arm64;x86_64" -DCMAKE_OSX_DEPLOYMENT_TARGET=11.0)
    ;;
  Linux)
    if [ "${WHISPER_CROSS_WINDOWS:-}" = "1" ]; then
      # Cross-compile for Windows/amd64 using MinGW-w64. Static libgcc,
      # libstdc++ and winpthreads are linked into the binary, so it needs no
      # MSVC runtime (no MSVCP140, VCRUNTIME140 or VCOMP140 to install).
      # CPU baseline: AVX2/FMA/F16C, available on any x86 CPU since ~2013.
      # Without CMAKE_SYSTEM_PROCESSOR, ggml does not know the target is x86
      # and builds its generic code, about 3.5 times slower, ignoring them.
      flags+=(
        -DCMAKE_SYSTEM_NAME=Windows -DCMAKE_SYSTEM_PROCESSOR=x86_64
        -DCMAKE_C_COMPILER=x86_64-w64-mingw32-gcc
        -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-g++
        -DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON
        -DCMAKE_EXE_LINKER_FLAGS="-static -lstdc++ -lwinpthread"
      )
    else
      # Without -march=native, the CPU features a 2013-or-later x86 machine
      # has; arm64 always has NEON.
      if [ "$(uname -m)" = x86_64 ]; then
        flags+=(-DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON)
      fi
      flags+=(-DCMAKE_EXE_LINKER_FLAGS="-static-libgcc -static-libstdc++")
    fi
    ;;
esac
cmake -S "$src" -B "$WORK/build" "${flags[@]}" >"$WORK/configure.log" 2>&1 || { tail -20 "$WORK/configure.log" >&2; exit 1; }
if grep -q "Unknown CPU architecture" "$WORK/configure.log"; then
  echo "ggml would build its generic, slow code: the target CPU is not set" >&2
  exit 1
fi
cmake --build "$WORK/build" --config Release -j "$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)" --target whisper-cli >/dev/null
bin="whisper-cli"
[ "${WHISPER_CROSS_WINDOWS:-}" = "1" ] && bin="whisper-cli.exe"
cp "$WORK/build/bin/$bin" "$OUT/"
strip "$OUT/$bin" 2>/dev/null || true
cp "$src/LICENSE" "$OUT/whisper.cpp-LICENSE.txt"
ls -l "$OUT/$bin"
