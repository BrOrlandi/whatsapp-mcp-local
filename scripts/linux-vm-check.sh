#!/usr/bin/env bash
# Opens a Linux AppImage of the app in the Ubuntu VM of the test Mac, moves
# its window from page to page, and says whether the app is still up: the
# regression check for 1.9.6, whose every panel page closed the app on Linux
# (WebKitGTK crashed on the view transition, #15). See docs/testes-integracao.md,
# "Linux".
#
#   scripts/linux-vm-check.sh v1.9.6                     # a release, downloaded here with gh
#   scripts/linux-vm-check.sh build/bin/WhatsApp-MCP-aarch64.AppImage   # a build of this checkout
#
# Settings, from .env.integration or the environment:
#   TEST_MAC        the test Mac, user@host for ssh
#   VM_LINUX        the Ubuntu VM's id in VMPal (vmpal list)
#   VM_LINUX_ARCH   aarch64 (default, Apple silicon) or x86_64
#   VM_LINUX_INBOX  where vmpal send-files puts a file in the VM (default ~/Desktop)
#   CHECK_PAGES     the pages to open, in order (default "/status /configuracoes /ajuda /conectar /status")
#
# Prints PASS (the app survived every page) or FAIL (it died, with the log and
# any crash the system recorded), and saves a screenshot of the VM in
# build/bin/linux-check/. Exit 0 on PASS, 1 on FAIL, 2 when it could not test.
set -euo pipefail
cd "$(dirname "$0")/.."
[ -f .env.integration ] && { set -a; . ./.env.integration; set +a; }
: "${TEST_MAC:?set TEST_MAC (in .env.integration)}"
: "${VM_LINUX:?set VM_LINUX, the Ubuntu VM id from vmpal list (in .env.integration)}"
target="${1:?usage: $0 vX.Y.Z | path/to/WhatsApp-MCP-<arch>.AppImage}"
arch="${VM_LINUX_ARCH:-aarch64}"
inbox="${VM_LINUX_INBOX:-~/Desktop}"
pages="${CHECK_PAGES:-/status /configuracoes /ajuda /conectar /status}"
vmpal=/Applications/VMPal.app/Contents/Helpers/VMPalMachine.app/Contents/MacOS/VMPalMachine
ssh_mac() { ssh -o BatchMode=yes -o ConnectTimeout=15 "$TEST_MAC" "$@"; }
out=build/bin/linux-check   # ignored by git
mkdir -p "$out"

if [ -f "$target" ]; then
  label="$(basename "${target%.AppImage}")-local"
else
  # A release: its AppImage, downloaded here (Ubuntu has no curl).
  label="$target-$arch"
  mkdir -p "$out/$label"
  gh release download "$target" -R BrOrlandi/whatsapp-mcp-local -p "WhatsApp-MCP-$arch.AppImage" -D "$out/$label" --clobber
  target="$out/$label/WhatsApp-MCP-$arch.AppImage"
fi
# A name of its own, so a file already on the VM's desktop is never the one run.
name="wamcp-check-$label.AppImage"
echo "==> sending $label to the VM"
scp -q "$target" "$TEST_MAC:/tmp/$name"
ssh_mac "'$vmpal' --cli send-files '$VM_LINUX' '/tmp/$name'"
source="file:$inbox/$name"

# What runs inside the VM. It goes base64-encoded, so no quoting survives
# three shells (here, the test Mac's, the VM's).
guest=$(cat <<'GUEST'
set -u
# Run as the person logged in on the screen, whoever vmpal exec runs as.
if [ "$(id -u)" = 0 ]; then
  u=$(ps -o user= -C gnome-shell | head -1)
  [ -n "$u" ] || { echo "COULD NOT TEST: nobody is logged in on the screen (turn on automatic login)"; exit 2; }
  exec runuser -u "$u" -- bash "$0" "$@"
fi
source="$1"; pages="$2"
work=/tmp/wamcp-linux-check; mkdir -p "$work"; app="$work/app.AppImage"; log="$work/app.log"
f="${source#file:}"; f="${f/#\~/$HOME}"
[ -f "$f" ] || f="$(find "$HOME" -maxdepth 3 -name "$(basename "$f")" 2>/dev/null | head -1)"
[ -f "$f" ] || { echo "COULD NOT TEST: $(basename "$source") not found in the VM"; exit 2; }
mv -f "$f" "$app"
# The panel's API, with Python: Ubuntu comes without curl.
api() { python3 - "$@" <<'PY'
import json, sys, urllib.request as u
path = sys.argv[1]
body = json.dumps({"path": sys.argv[2]}).encode() if len(sys.argv) > 2 else None
r = u.Request("http://127.0.0.1:47821" + path, data=body,
              headers={"Origin": "http://127.0.0.1:47821", "Content-Type": "application/json"})
try:
    print(u.urlopen(r, timeout=5).read().decode())
except Exception as e:
    print(e, file=sys.stderr); sys.exit(1)
PY
}
chmod +x "$app"
# The graphical session's: the app needs its display and bus.
uid=$(id -u); export XDG_RUNTIME_DIR="/run/user/$uid" DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$uid/bus"
export DISPLAY="${DISPLAY:-:0}"; [ -S "$XDG_RUNTIME_DIR/wayland-0" ] && export WAYLAND_DISPLAY=wayland-0
# GNOME's Xwayland, for a window that asks for X11, takes its own key.
for x in "$XDG_RUNTIME_DIR"/.mutter-Xwaylandauth.*; do [ -f "$x" ] && export XAUTHORITY="$x"; done
pgrep -u "$uid" -x gnome-shell >/dev/null || { echo "COULD NOT TEST: no graphical session for $(id -un) (turn on automatic login)"; exit 2; }
# One app at a time: a second one hands over to the first and quits.
pat='^[^ ]*whatsapp-mcp-app( |$)'
pkill -f "$pat"; for _ in $(seq 10); do pgrep -f "$pat" >/dev/null || break; sleep 1; done
pkill -9 -f "$pat"; sleep 1
extra=; ldconfig -p 2>/dev/null | grep -q 'libfuse.so.2' || extra=--appimage-extract-and-run
since=$(date '+%Y-%m-%d %H:%M:%S')
setsid "$app" $extra >"$log" 2>&1 </dev/null &
for _ in $(seq 90); do api /healthz >/dev/null 2>&1 && break; sleep 1; done
sleep 8   # the window loads its first page
alive() { pgrep -f "$pat" >/dev/null; }
result=PASS; why=
alive || { result=FAIL; why="died before any navigation"; }
if [ "$result" = PASS ]; then
  for p in $pages; do
    api /api/app/open "$p" >/dev/null 2>&1 || echo "(the app did not take $p)"
    sleep 4
    alive || { result=FAIL; why="died on the way to $p"; break; }
  done
fi
echo "version: $(api /api/status 2>/dev/null | grep -o '"version":"[^"]*"')"
echo "$result${why:+: $why}"
echo "--- app log (last lines)"; tail -n 20 "$log"
echo "--- crashes since $since"
journalctl --since "$since" --no-pager 2>/dev/null | grep -iE 'segfault|SIGSEGV|webkit|whatsapp-mcp|core dump' | tail -n 15
coredumpctl list --since "$since" --no-pager 2>/dev/null | tail -n 5
[ "$result" = PASS ]
GUEST
)
b64=$(printf '%s' "$guest" | base64 | tr -d '\n')

echo "==> running $label in the VM (pages: $pages)"
set +e
ssh_mac "'$vmpal' --cli exec '$VM_LINUX' -- bash -c 'echo $b64 | base64 -d > /tmp/wamcp-check.sh; bash /tmp/wamcp-check.sh \"$source\" \"$pages\"'" | tee "$out/$label.txt"
status=${PIPESTATUS[0]}
set -e
ssh_mac "'$vmpal' --cli ui '$VM_LINUX' screenshot -o /tmp/wamcp-linux-check.png" && \
  scp -q "$TEST_MAC:/tmp/wamcp-linux-check.png" "$out/$label.png" && echo "screenshot: $out/$label.png"
grep -q '^PASS' "$out/$label.txt" && exit 0
grep -q '^FAIL' "$out/$label.txt" && exit 1
echo "could not test (exit $status)"; exit 2
