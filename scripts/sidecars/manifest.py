#!/usr/bin/env python3
"""Pins a set of transcription archives in internal/sidecar/manifest.json.

    scripts/sidecars/manifest.py sidecars-N <dir with the archives> [--keep <archive>...]

Writes the manifest with each archive's sha256 and size and its address in the
release sidecars-N of this repository, and copies it into the folder, to be
published with the archives.

Every archive must be in the folder, except those named with --keep: a system
whose archive did not change keeps its entry from the current manifest, still
pointing at the release that published it, so the app does not fetch the same
programs again. A missing archive that was not named stops it.
"""
import hashlib
import json
import os
import shutil
import sys

REPO = "BrOrlandi/whatsapp-mcp-local"
ARCHIVES = {
    "transcription_darwin_universal.tar.gz": ("darwin/universal", "metal"),
    "transcription_linux_amd64.tar.gz": ("linux/amd64", "cpu"),
    "transcription_linux_arm64.tar.gz": ("linux/arm64", "cpu"),
    "transcription_windows_amd64.zip": ("windows/amd64", "cpu"),
    # whisper.cpp's official CUDA build, from sidecars-1: it needs the Visual
    # C++ runtime, and the app only takes it where that runtime is (see
    # sidecar.Candidates). Nothing here builds it, so it is always --keep.
    "transcription_windows_amd64_cuda.zip": ("windows/amd64/cuda", "cuda"),
}

args = sys.argv[1:]
keep = set()
if "--keep" in args:
    i = args.index("--keep")
    keep = set(args[i + 1:])
    args = args[:i]
if len(args) != 2:
    sys.exit(__doc__)
tag, folder = args
unknown = keep - set(ARCHIVES)
if unknown:
    sys.exit(f"--keep names archives this script does not know: {', '.join(sorted(unknown))}")

path = os.path.join(os.path.dirname(__file__), "..", "..", "internal", "sidecar", "manifest.json")
with open(path) as f:
    current = json.load(f)["packages"]

packages = {}
for name, (key, accel) in ARCHIVES.items():
    full = os.path.join(folder, name)
    if not os.path.exists(full):
        if name not in keep:
            sys.exit(f"{name} is not in {folder}: build it, or name it with --keep to keep the current entry")
        if key not in current:
            sys.exit(f"{name}: --keep, but the current manifest has no {key}")
        packages[key] = current[key]
        print(f"kept {key}: {current[key]['url']}", file=sys.stderr)
        continue
    if name in keep:
        sys.exit(f"{name} is in {folder} and named with --keep: one or the other")
    with open(full, "rb") as f:
        body = f.read()
    packages[key] = {
        "url": f"https://github.com/{REPO}/releases/download/{tag}/{name}",
        "sha256": hashlib.sha256(body).hexdigest(),
        "size": len(body),
        "accel": accel,
    }
with open(path, "w") as f:
    json.dump({"version": tag, "packages": packages}, f, indent=1)
    f.write("\n")
shutil.copy(path, os.path.join(folder, "manifest.json"))
print(os.path.normpath(path))
