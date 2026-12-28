#!/usr/bin/env bash
# Opens the DMG as a person does: mounted, the app dragged to Applications
# (here ~/Applications), then started. Checks what rides inside the bundle
# (the CLI, the menu bar helper, the homelab files, an intact signature),
# that the app is still running after 20 seconds, and keeps a screenshot.
#
#   app/packaging/dmg-smoke.sh <file.dmg> [screenshot.png]
set -euo pipefail

dmg="$1"
shot="${2:-build/dmg-smoke.png}"
mnt="$(mktemp -d)"
# hdiutil create can leave macOS's disk image helper holding the file it
# wrote, so attaching it is refused ("Resource temporarily unavailable";
# GitHub's macOS 15 runners from late October 2026). A copy, checked to be
# the same bytes, is held by nothing; it is attached instead, waiting out a
# helper still busy for up to about 50 seconds.
work="$(mktemp -d)"
cp "$dmg" "$work/smoke.dmg"
cmp -s "$dmg" "$work/smoke.dmg" || { echo "the copy of $dmg is not the same file" >&2; exit 1; }
for try in $(seq 1 10); do
	if out="$(hdiutil attach -nobrowse -readonly -mountpoint "$mnt" "$work/smoke.dmg" 2>&1 >/dev/null)"; then break; fi
	case "$out" in *"Resource temporarily unavailable"*) ;; *) echo "$out" >&2; exit 1 ;; esac
	if [ "$try" -eq 10 ]; then
		echo "$out" >&2
		echo "What holds the disk image:" >&2
		lsof "$dmg" "$work/smoke.dmg" >&2 || true
		exit 1
	fi
	sleep "${DMG_ATTACH_WAIT:-5}"
done
trap 'hdiutil detach "$mnt" -quiet || true' EXIT

app="$(ls -d "$mnt"/*.app | head -1)"
[ -L "$mnt/Applications" ] || { echo "The DMG has no Applications shortcut to drag the app onto." >&2; exit 1; }
dest="$HOME/Applications"
mkdir -p "$dest"
bundle="$dest/$(basename "$app")"
rm -rf "$bundle"
ditto "$app" "$bundle"

codesign --verify --deep --strict "$bundle"
"$bundle/Contents/Helpers/homelab" version
for f in Contents/Helpers/homelab-tray Contents/Resources/homelab-kit.tar.gz Contents/Library/LaunchAgents/com.homelab.agent.plist; do
	[ -e "$bundle/$f" ] || { echo "$f is missing from the app" >&2; exit 1; }
done

plutil -extract NSLocalNetworkUsageDescription raw "$bundle/Contents/Info.plist" >/dev/null || { echo "The app doesn't say why it asks about the home network." >&2; exit 1; }

# Library's own Python, in each processor's own download: it starts, has what music needs, and running it changes
# nothing in the signed app.
case "$dmg" in
*-Apple-Silicon.dmg | *-Intel.dmg)
	python="$(ls "$bundle"/Contents/Resources/python/*/bin/"Homelab Wizard Library")"
	# Any answer proves its certificates, a refusal too: GitHub limits how often a shared build machine may ask.
	"$python" -c 'import sys, ssl, urllib.error, urllib.request, beets.ui, mediafile, numpy, PIL.Image
try:
    urllib.request.urlopen("https://api.github.com/zen", timeout=30).read()
except urllib.error.HTTPError as e:
    print("GitHub answered", e.code)
print("Python", sys.version.split()[0], "starts, has beets, and reaches a secure address")'
	codesign --verify --deep --strict "$bundle"
	;;
esac

# A homelab folder an older app made is offered this one's files, by the
# CLI as it sits in the bundle: it once looked beside itself only, found
# none, and called the old files up to date.
old="$work/Homelab"
mkdir -p "$old"
tar -xzf "$bundle/Contents/Resources/homelab-kit.tar.gz" -C "$old"
python3 - "$old/.homelab-kit.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))
m.update(version="0.17.0", commit="0" * 40)
m.pop("made", None)
json.dump(m, open(sys.argv[1], "w"))
PY
offered="$("$bundle/Contents/Helpers/homelab" --root "$old" --no-color upgrade || true)"
case "$offered" in
	*"from this build of the app"*) echo "an older app's folder is offered the new files" ;;
	*) echo "$offered" >&2; echo "An older app's folder is not offered this app's files." >&2; exit 1 ;;
esac

# Each program runs on the oldest macOS the builds have run on (the menu
# bar helper's 14.0), whatever macOS built it.
oldest=14.0
for f in "Contents/MacOS/$(defaults read "$bundle/Contents/Info" CFBundleExecutable)" Contents/Helpers/homelab-tray "Contents/Library/LoginItems/Homelab Wizard Agent.app/Contents/MacOS/homelab"; do
	mins="$(otool -arch all -l "$bundle/$f" | awk '/LC_BUILD_VERSION/ { b = 1 } b && $1 == "minos" { print $2; b = 0 } /LC_VERSION_MIN_MACOSX/ { m = 1 } m && $1 == "version" { print $2; m = 0 }')"
	[ -n "$mins" ] || { echo "$f names no macOS it needs." >&2; exit 1; }
	for v in $mins; do
		awk -v v="$v" -v o="$oldest" 'BEGIN { split(v, a, "."); split(o, b, "."); exit !(a[1] + 0 < b[1] + 0 || (a[1] + 0 == b[1] + 0 && a[2] + 0 <= b[2] + 0)) }' ||
			{ echo "$f needs macOS $v; the builds run on macOS $oldest and later." >&2; exit 1; }
	done
	echo "$f: macOS $(echo $mins | tr ' ' ',') and later"
done

[ -z "${NO_OPEN:-}" ] || { echo "$(basename "$dmg"): sound (not opened here)"; exit 0; }
name="$(defaults read "$bundle/Contents/Info" CFBundleExecutable)"
open "$bundle"
started=""
for _ in $(seq 1 30); do
	sleep 1
	if pgrep -x "$name" >/dev/null; then started=yes; break; fi
done
[ -n "$started" ] || { echo "$name did not start." >&2; exit 1; }
sleep 20
pgrep -x "$name" >/dev/null || { echo "$name quit within 20 seconds of starting." >&2; exit 1; }

mkdir -p "$(dirname "$shot")"
screencapture -x "$shot"
pkill -x "$name" || true
pkill -f "$bundle/Contents/Helpers/" || true
echo "The DMG's app starts from Applications; screenshot: $shot"

# One Homelab Wizard: macOS starts the app at login, with no window or Dock icon, and it stays. Opened, that same
# program shows its window: never a second one.
while pgrep -x "$name" >/dev/null; do sleep 0.5; done
label=com.homelab.agent
plist="$bundle/Contents/Library/LaunchAgents/$label.plist"
program="$(plutil -extract BundleProgram raw "$plist")"
[ "$program" = "Contents/MacOS/$name" ] || { echo "The login item starts $program, not the app's own program." >&2; exit 1; }
job="$work/$label.plist"
cp "$plist" "$job"
plutil -replace Program -string "$bundle/$program" "$job"
plutil -remove BundleProgram "$job"
kind() { lsappinfo info -only ApplicationType "$1" | tr -d '"' | sed 's/.*=//'; }
# The pages' processes there are now, but those there were before the login item started: this app's own. Put away, it
# has none: they are what a window costs.
all_pages() { pgrep -f com.apple.WebKit.WebContent || true; } # none is an answer too
# Another program's page can start meanwhile (GitHub's Macs, December 27), so each is asked whose it is. One macOS
# doesn't place counts as this app's.
pages() {
	all_pages | grep -vxF -e none -e "$before" | while read -r p; do
		o="$(owner "$p")"
		if [ -z "$o" ] || [ "$o" = "$p" ] || pgrep -x "$name" | grep -qxF "$o"; then echo "$p"; fi
	done || true
}
# The program macOS holds responsible for a process, as Activity Monitor groups them.
owner() {
	python3 -c 'import ctypes, sys
f = ctypes.CDLL(None).responsibility_get_pid_responsible_for_pid
f.argtypes, f.restype = [ctypes.c_int], ctypes.c_int
o = f(int(sys.argv[1]))
print(o if o > 0 else "")' "$1" 2>/dev/null || true
}
# How it stands, and a picture of it, for a run that fails.
stuck() {
	echo "$1" >&2
	echo "It is $(kind "$(pgrep -x "$name" | head -1)"). Pages before: $(echo $before); now:" >&2
	ps -axo pid=,ppid=,etime=,rss=,comm= | grep -E "WebKit|$name" | grep -v grep >&2 || true
	for p in $(all_pages); do echo "Page $p is of $(owner "$p"): $(ps -o comm= -p "$(owner "$p")" 2>/dev/null)" >&2; done
	/usr/bin/log show --last 2m --style compact --predicate "process == \"$name\" AND subsystem == \"com.apple.WebKit\"" 2>/dev/null |
		grep -iE "terminat|reload|launch|crash|didFinish" | tail -40 >&2 || true
	screencapture -x "$shot" || true
	exit 1
}
sleep 5
before="$(all_pages)"
launchctl bootstrap "gui/$(id -u)" "$job"
trap 'launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true; hdiutil detach "$mnt" -quiet || true' EXIT
sleep 10
pid="$(pgrep -x "$name")" || { echo "The login item did not start." >&2; exit 1; }
# Its page loads once, then ends, and stays ended.
for _ in $(seq 1 20); do [ -n "$(pages)" ] || break; sleep 1; done
sleep 3
[ "$(kind "$pid")" = UIElement ] || { echo "Started at login it is $(kind "$pid"): it shows in the Dock." >&2; exit 1; }
[ -z "$(pages)" ] || stuck "Started at login, with no window, it keeps a page."
for turn in first second; do
	open "$bundle"
	sleep 6
	[ "$(pgrep -x "$name")" = "$pid" ] || { echo "The $turn open left $(pgrep -x "$name" | tr '\n' ' ')running, not $pid alone." >&2; exit 1; }
	for _ in $(seq 1 30); do [ -z "$(pages)" ] || break; sleep 1; done
	[ -n "$(pages)" ] || stuck "The $turn open has no page."
	for p in $(pages); do echo "The $turn open's page $p is of ${name} $pid: macOS says $(owner "$p")"; done
	[ "$(kind "$pid")" = Foreground ] || { echo "The $turn open showed no window: it is $(kind "$pid")." >&2; exit 1; }
done
sleep 3 # its page draws
screencapture -x "$shot"
launchctl kill SIGTERM "gui/$(id -u)/$label"
for _ in $(seq 1 30); do pgrep -x "$name" >/dev/null || break; sleep 1; done
if pgrep -x "$name" >/dev/null; then echo "Asked to quit, it stayed." >&2; exit 1; fi
# Opened while it is only starting, as right after an update: its window comes by itself.
asked="$HOME/Library/Application Support/Homelab Wizard/open-asked"
mkdir -p "$(dirname "$asked")"
: >"$asked"
launchctl kickstart "gui/$(id -u)/$label"
sleep 10
pid="$(pgrep -x "$name")" || { echo "It did not start again." >&2; exit 1; }
[ "$(kind "$pid")" = Foreground ] || { echo "Asked to open as it started, it shows no window: it is $(kind "$pid")." >&2; exit 1; }
[ ! -e "$asked" ] || { echo "It left the word to open." >&2; exit 1; }
launchctl kill SIGTERM "gui/$(id -u)/$label"
echo "One Homelab Wizard: started at login, opened twice, one program throughout, and opened as it started"
