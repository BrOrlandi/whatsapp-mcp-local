#!/usr/bin/env bash
# Packs what transcription needs on one system into the archive the app
# downloads when transcription is turned on: whisper-cli and ffmpeg, with
# their licences. Prints the archive's name, size and sha256, for
# internal/sidecar/manifest.json.
#
#   scripts/sidecars/package.sh darwin universal <dir with whisper-cli and ffmpeg> <out-dir>
#   scripts/sidecars/package.sh linux amd64 …
#   scripts/sidecars/package.sh windows amd64 <dir with whisper-cli.exe and ffmpeg.exe> <out-dir>
#
# For Windows, scripts/sidecars/build-windows.sh builds both programs and
# runs this. The CUDA package is not built here: the manifest keeps the one of
# sidecars-1 (whisper.cpp's official build, which needs the Visual C++
# runtime), and the app only takes it where that runtime is.
set -euo pipefail
os="$1" arch="$2" in="$3" out="$(mkdir -p "$4" && cd "$4" && pwd)"
if [ -n "${5:-}" ]; then
  echo "no package variant is built here (the CUDA one is kept from sidecars-1)" >&2
  exit 1
fi
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
name="transcription_${os}_${arch}"
if [ "$os" = windows ]; then
  mkdir -p "$stage/pkg"
  cp "$in/whisper-cli.exe" "$in/ffmpeg.exe" "$in/whisper.cpp-LICENSE.txt" "$stage/pkg/"
  (cd "$stage/pkg" && zip -q -r "$out/$name.zip" .)
  file="$out/$name.zip"
else
  mkdir -p "$stage/pkg"
  cp "$in/whisper-cli" "$in/ffmpeg" "$stage/pkg/"
  if [ "$os" = darwin ]; then
    # The app checks the signature after download. SIGN_IDENTITY is the
    # Developer ID; without it, a local build is signed ad hoc.
    if [ -n "${SIGN_IDENTITY:-}" ]; then
      codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$stage/pkg/whisper-cli" "$stage/pkg/ffmpeg"
    else
      codesign --force --sign - "$stage/pkg/whisper-cli" "$stage/pkg/ffmpeg"
    fi
  fi
  [ -f "$in/whisper.cpp-LICENSE.txt" ] && cp "$in/whisper.cpp-LICENSE.txt" "$stage/pkg/"
  tar -czf "$out/$name.tar.gz" -C "$stage/pkg" .
  file="$out/$name.tar.gz"
fi
if command -v sha256sum >/dev/null; then sum="$(sha256sum "$file" | cut -d' ' -f1)"; else sum="$(shasum -a 256 "$file" | cut -d' ' -f1)"; fi
size="$(wc -c < "$file" | tr -d ' ')"
echo "$(basename "$file") $size $sum"
