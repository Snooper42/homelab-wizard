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
"$cli" --root "$root" --no-color schedule install --apply
sleep 5
look "the old helper"

rm -f "$note"
open "$bundle"
for _ in $(seq 1 90); do [ ! -f "$note" ] || break; sleep 1; done
sleep 10
echo "== the app noted:"
cat "$note" || true
echo
look "opened once"

# The window's own program was started by hand: closed, the one at login is alone.
osascript -e 'quit app "Homelab Wizard"' || true
sleep 15
look "after it was closed"
