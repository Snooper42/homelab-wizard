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

# What else macOS takes, with nothing registered: the app's own program as a plain launchd job, and the app itself as
# the thing opened at login. Printed only.
launchctl bootout "gui/$(id -u)/$label" 2>/dev/null || true
rm -f "$HOME/Library/LaunchAgents/$label.plist"
pkill -x "$name" || true
sleep 5
plain="$HOME/Library/LaunchAgents/com.homelab.plain.plist"
cat >"$plain" <<P
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>com.homelab.plain</string>
<key>ProgramArguments</key><array><string>$bundle/Contents/MacOS/$name</string><string>--login-item</string></array>
<key>AssociatedBundleIdentifiers</key><array><string>com.wails.homelab-wizard</string></array>
<key>RunAtLoad</key><true/></dict></plist>
P
launchctl bootstrap "gui/$(id -u)" "$plain" || true
sleep 15
label=com.homelab.plain look "the app's program as a plain job"
open "$bundle"
sleep 10
label=com.homelab.plain look "the plain job, opened"
launchctl bootout "gui/$(id -u)/com.homelab.plain" || true
rm -f "$plain"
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
