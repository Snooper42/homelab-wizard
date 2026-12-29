#!/usr/bin/env bash
# One Homelab Wizard, as macOS itself lists it: the real download, in Applications, on a Mac whose homelab has the old
# helper. Opened once, the app registers its login item, and Login Items and the processes are read back from macOS.
#
#   app/packaging/one-row-smoke.sh <file.dmg>
#
# For a machine of its own (GitHub's Mac): it needs /Applications, ~/Homelab and Login Items to itself.
set -euo pipefail

dmg="$1"
label=com.homelab.agent
bundle="/Applications/Homelab Wizard.app"
root="$HOME/Homelab"
note="$HOME/Library/Application Support/Homelab Wizard/login-item.json"
for p in "$bundle" "$root"; do [ ! -e "$p" ] || { echo "$p is there already: this needs a Mac of its own." >&2; exit 1; }; done

mnt="$(mktemp -d)"
work="$(mktemp -d)"
cp "$dmg" "$work/app.dmg"
for try in $(seq 1 10); do
	hdiutil attach -nobrowse -readonly -mountpoint "$mnt" "$work/app.dmg" >/dev/null && break
	[ "$try" -lt 10 ] || exit 1
	sleep 5
done
trap 'hdiutil detach "$mnt" -quiet || true' EXIT
ditto "$(ls -d "$mnt"/*.app | head -1)" "$bundle"
name="$(defaults read "$bundle/Contents/Info" CFBundleExecutable)"
cli="$bundle/Contents/Helpers/homelab"

# What Login Items knows of the homelab, and what runs.
items() { sudo sfltool dumpbtm | awk 'BEGIN { RS = ""; ORS = "\n\n" } tolower($0) ~ /homelab/'; }
look() {
	echo "== $1: Login Items"
	items
	echo "== $1: running"
	ps -axo pid=,ppid=,rss=,comm= | grep -iE "homelab" | grep -v grep || true
	echo "== $1: names in memory lists"
	lsappinfo list | grep -iE "homelab" || true
	echo "== $1: the job"
	launchctl print "gui/$(id -u)/$label" 2>&1 | grep -E "^	(path|program|state|bundle id|managed_by|type) =" || true
}

mkdir -p "$root"
tar -xzf "$bundle/Contents/Resources/homelab-kit.tar.gz" -C "$root"
[ -f "$root/.env" ] || cp "$root/.env.example" "$root/.env"
# No media drive: the background part waits for it, and starts no apps here.
sed -i '' "s|^MEDIA_ROOT=.*|MEDIA_ROOT=$work/not-mounted|" "$root/.env"
# The helper versions before this one ran, as an update finds it.
"$cli" --root "$root" --no-color schedule install --apply
agent="$HOME/Library/LaunchAgents/$label.plist"
launchctl bootout "gui/$(id -u)/$label"
sleep 8
plutil -replace ProgramArguments -json "[\"$bundle/Contents/Library/LoginItems/Homelab Wizard Agent.app/Contents/MacOS/homelab\",\"--root\",\"$root\",\"--no-color\",\"agent\"]" "$agent"
launchctl bootstrap "gui/$(id -u)" "$agent"
sleep 5
look "the old helper"

failed= # said at the end, so one run shows everything that is wrong
# one: a single Homelab Wizard runs, the app's own program. A job it started is its child, and ends.
one() {
	local said
	for _ in $(seq 1 45); do
		said="$(ps -axo pid=,ppid=,comm= | awk '$2 == 1' | grep -E "Homelab Wizard.app/Contents/(MacOS|Library|Helpers)/" || true)"
		if [ "$(printf '%s\n' "$said" | grep -c .)" = 1 ] && printf '%s' "$said" | grep -q "/Contents/MacOS/$name\$"; then
			echo "ok: $1, one Homelab Wizard"
			return
		fi
		sleep 1
	done
	echo "$1: not one Homelab Wizard:" >&2
	echo "$said" >&2
	failed=1
}
# listed: what macOS opens at login is the app alone. It keeps a record of the old helper, switched off, once its file
# is gone; one that is on, or whose file is there, is a second Homelab Wizard.
listed() {
	local on
	on="$(items | awk '/^ *Type:/ { type = $2 " " $3 } /^ *Disposition:/ && !/disabled/ { print type, $0 }' | tr -s ' ')"
	if [ "$(printf '%s\n' "$on" | grep -c .)" = 1 ] && [[ "$on" == "app "*"[enabled, allowed, "* ]] && [ ! -e "$agent" ]; then
		echo "ok: $1, Login Items has the app alone"
		return
	fi
	echo "$1: Login Items has more than the app, or not the app: $on" >&2
	ls -l "$agent" >&2 || true
	failed=1
}
# running: the one that stays, by its number.
running() { launchctl print "gui/$(id -u)/$label" | awk '$1 == "pid" { print $3 }'; }

rm -f "$note"
open "$bundle"
for _ in $(seq 1 60); do [ ! -f "$note" ] || break; sleep 1; done
sleep 10
cat "$note" || true
echo
look "opened once after an update"
one "the update's first start"
listed "the update's first start"

was="$(running)"
kill -9 "$was"
sleep 12
[ -n "$(running)" ] && [ "$(running)" != "$was" ] || { echo "it didn't come back after a crash" >&2; failed=1; }
one "after a crash"

# As homelab quit, and as an update started from a phone: it ends by itself, its window never opened since the crash, and
# stays ended. Opening the app would wake one that only waits, so nothing does before it is looked at.
was="$(running)"
launchctl kill SIGTERM "gui/$(id -u)/$label"
for _ in $(seq 1 20); do kill -0 "$was" 2>/dev/null || break; sleep 1; done
if kill -0 "$was" 2>/dev/null; then echo "asked to end with its window closed, it still runs: an update from a phone can't go in" >&2; failed=1; else echo "ok: it ended with its window closed"; fi
open "$bundle"
sleep 5
one "quit, and opened again"

# The next version in its place, then a session with no job yet: opening the app starts it.
launchctl bootout "gui/$(id -u)/$label"
sleep 12
rm -rf "$bundle"
ditto "$(ls -d "$mnt"/*.app | head -1)" "$bundle"
open "$bundle"
sleep 5
one "a new session"
[ -n "$(running)" ] || { echo "the app's window runs alone, without its job" >&2; failed=1; }
look "at the end"
listed "at the end"
[ -z "$failed" ]
