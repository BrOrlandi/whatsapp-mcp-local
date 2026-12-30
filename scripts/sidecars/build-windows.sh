#!/usr/bin/env bash
# Builds the Windows transcription package, transcription_windows_amd64.zip:
# whisper-cli.exe and ffmpeg.exe cross-compiled with MinGW-w64 in a pinned
# Debian 13 image, statically linked, so they run on a Windows without the
# Visual C++ runtime. Fails if either program imports a runtime library.
#
#   scripts/sidecars/build-windows.sh <out-dir>
#
# Needs Docker. Debian 13 because its MinGW-w64 (12, with GCC 14) is the
# first that builds whisper.cpp 1.9; the image is pinned by digest, and the
# toolchain's versions are printed for the release notes. ffmpeg also needs
# the host C compiler, for the tools it builds and runs during the build.
set -euo pipefail
IMAGE="debian:trixie@sha256:3cda3ca472ce45507a5109c6a3907093e24d9ae67d55954c9a07a45665dafba2"
root="$(cd "$(dirname "$0")/../.." && pwd)"
out="$(mkdir -p "$1" && cd "$1" && pwd)"
docker run --rm -v "$root:/src:ro" -v "$out:/out" -w /src "$IMAGE" bash -euo pipefail -c '
  apt-get update -qq >/dev/null
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends \
    mingw-w64 gcc libc6-dev cmake make patch curl ca-certificates xz-utils zip >/dev/null
  echo "toolchain: $(x86_64-w64-mingw32-gcc --version | head -1), mingw-w64 $(dpkg-query -W -f="\${Version}" mingw-w64-common), $(cmake --version | head -1)"
  rm -rf /out/win && mkdir -p /out/win
  WHISPER_CROSS_WINDOWS=1 scripts/sidecars/build-whisper.sh /out/win
  scripts/sidecars/build-ffmpeg.sh /out/win x86_64-w64-mingw32-
  for exe in /out/win/whisper-cli.exe /out/win/ffmpeg.exe; do
    dlls="$(x86_64-w64-mingw32-objdump -p "$exe" | sed -n "s/.*DLL Name: //p" | sort -u | tr "\n" " ")"
    echo "$(basename "$exe") imports: $dlls"
    if echo "$dlls" | grep -qiE "msvcp|vcruntime|vcomp|libstdc|libgcc|libwinpthread"; then
      echo "$(basename "$exe") needs a runtime library a clean Windows lacks" >&2
      exit 1
    fi
  done
  scripts/sidecars/package.sh windows amd64 /out/win /out
'
