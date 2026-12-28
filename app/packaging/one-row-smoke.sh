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
pkill -9 -fx "$bundle/Contents/MacOS/$name" || true # quitting asks first; the one that stays has an argument, so it isn't this
sleep 15
look "after it was closed"

# Where macOS refuses the login item, the launchd job is the app's own program: still one, opened or not.
one() {
	local said
	said="$(ps -axo pid=,ppid=,comm= | awk '$2 == 1' | grep -E "Homelab Wizard.app/Contents/(MacOS|Library|Helpers)/" || true)" # a job it runs is its own child, and ends
	[ "$(printf '%s\n' "$said" | grep -c .)" = 1 ] && printf '%s' "$said" | grep -q "/Contents/MacOS/$name\$" || { echo "$1: not one Homelab Wizard:" >&2; echo "$said" >&2; exit 1; }
	echo "ok: $1, one Homelab Wizard"
}
one "the login item, or its job"
cat >"$work/off.m" <<'M'
#import <ServiceManagement/ServiceManagement.h>
int main(void) { @autoreleasepool { [[SMAppService agentServiceWithPlistName:@"com.homelab.agent.plist"] unregisterAndReturnError:nil]; } }
M
# Only a program at the app's own place may take its login item out, so it stands there for a moment.
cp "$bundle/Contents/MacOS/$name" "$work/own"
launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true
sleep 5
clang -fobjc-arc -mmacosx-version-min=13.0 -framework Foundation -framework ServiceManagement -o "$bundle/Contents/MacOS/$name" "$work/off.m"
codesign --force --sign - "$bundle"
"$bundle/Contents/MacOS/$name" || true
rm -rf "$bundle"
ditto "$(ls -d "$mnt"/*.app | head -1)" "$bundle"
rm -f "$HOME/Library/LaunchAgents/$label.plist"
"$cli" --root "$root" --no-color schedule install --apply
sleep 20
look "the app as a launchd job"
one "the launchd job"
open "$bundle"
sleep 15
look "the launchd job, opened"
one "opened from Finder"
launchctl kill SIGTERM "gui/$(id -u)/$label" # as homelab quit: it ends cleanly, and stays ended
sleep 15
open "$bundle"
sleep 15
one "quit, and opened again"
launchctl bootout "gui/$(id -u)/$label" || true
rm -f "$HOME/Library/LaunchAgents/$label.plist"
sleep 5

cat >"$work/main.m" <<'M'
#import <ServiceManagement/ServiceManagement.h>
static void say(const char *what, SMAppService *s, NSError *e) {
	printf("%s: status %d, error %s\n", what, (int)s.status, e ? [NSString stringWithFormat:@"%@ %ld %@", e.domain, (long)e.code, e.localizedDescription].UTF8String : "none");
}
int main(int argc, char **argv) {
	@autoreleasepool {
		NSError *e = nil;
		SMAppService *m = SMAppService.mainAppService;
		say("the app at login, before", m, nil);
		[m registerAndReturnError:&e]; say("registered", m, e); e = nil;
		SMAppService *a = [SMAppService agentServiceWithPlistName:@"com.homelab.agent.plist"];
		say("the agent, before", a, nil);
		[a registerAndReturnError:&e]; say("registered", a, e);
	}
}
M
# The same app under the same signature rules, its program swapped for one that only asks.
ditto "$bundle" "$work/Homelab Wizard.app"
rm -rf "$bundle"
ditto "$work/Homelab Wizard.app" "$bundle"
clang -fobjc-arc -mmacosx-version-min=13.0 -framework Foundation -framework ServiceManagement -o "$bundle/Contents/MacOS/$name" "$work/main.m"
codesign --force --sign - "$bundle"
"$bundle/Contents/MacOS/$name" || true
sleep 3
look "the app itself at login"
