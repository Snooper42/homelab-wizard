#!/usr/bin/env bash
# What macOS lists for an app without Apple's certificate that opens itself at login and stays by a launchd job loaded
# for the session only, from outside ~/Library/LaunchAgents. A stand-in app; printed only.
set -uo pipefail
app="/Applications/Row Probe.app"; id=com.snooper42.row-probe; work="$(mktemp -d)"
mkdir -p "$app/Contents/MacOS"
cat >"$app/Contents/Info.plist" <<P1
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>$id</string><key>CFBundleName</key><string>Row Probe</string>
<key>CFBundleExecutable</key><string>row-probe</string><key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>1.0</string></dict></plist>
P1
cat >"$work/main.m" <<'M'
#import <Cocoa/Cocoa.h>
#import <ServiceManagement/ServiceManagement.h>
int main(int argc, char **argv) { @autoreleasepool {
	NSString *mode = argc > 1 ? @(argv[1]) : @"";
	SMAppService *m = SMAppService.mainAppService;
	NSError *e = nil;
	if ([mode isEqual:@"on"]) [m registerAndReturnError:&e];
	if ([mode isEqual:@"off"]) [m unregisterAndReturnError:&e];
	if ([mode isEqual:@"stay"]) { [NSApplication sharedApplication]; [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory]; [NSApp run]; }
	printf("%s: status %d, %s\n", argc > 1 ? argv[1] : "", (int)m.status, e ? e.description.UTF8String : "no error");
} return 0; }
M
clang -fobjc-arc -mmacosx-version-min=13.0 -framework Cocoa -framework ServiceManagement -o "$app/Contents/MacOS/row-probe" "$work/main.m"
codesign --force --sign - "$app"
bin="$app/Contents/MacOS/row-probe"
plist() { cat <<P2
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>Label</key><string>$1</string><key>ProgramArguments</key><array><string>$bin</string><string>stay</string></array>
<key>RunAtLoad</key><true/><key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict></dict></plist>
P2
}
settings() { # the words System Settings itself shows, where this Mac lets a script read them
	open "x-apple.systempreferences:com.apple.LoginItems-Settings.extension"; sleep 8
	osascript -e 'with timeout of 40 seconds' -e 'tell application "System Events" to tell process "System Settings" to get value of every static text of entire contents of window 1' -e 'end timeout' 2>&1 | cut -c1-1500
	osascript -e 'quit app "System Settings"' || true
}
look() {
	echo "== $1"
	sudo sfltool dumpbtm | awk 'BEGIN { RS = ""; ORS = "\n\n" } tolower($0) ~ /row.probe/' | grep -E "Name|Type|Disposition|Identifier|URL|Executable"
	ps -axo pid=,ppid=,comm= | grep "row-probe" | grep -v grep
	settings
}
"$bin" on; sleep 3; look "opens at login"
mkdir -p "$HOME/Library/Application Support/Row Probe"
s="$HOME/Library/Application Support/Row Probe/stay.plist"; plist "$id.session" >"$s"
launchctl bootstrap "gui/$(id -u)" "$s"; echo "bootstrap: $?"; sleep 6
look "and a job for the session"
pkill -9 -f "row-probe stay"; sleep 12; ps -axo pid=,ppid=,comm= | grep "row-probe" | grep -v grep; echo "after a crash (above)"
launchctl bootout "gui/$(id -u)/$id.session"; sleep 2
launchctl submit -l "$id.submitted" -- "$bin" stay; echo "submit: $?"; sleep 6
look "and a job submitted"
launchctl remove "$id.submitted"
a="$HOME/Library/LaunchAgents/$id.agent.plist"; mkdir -p "$HOME/Library/LaunchAgents"; plist "$id.agent" >"$a"
launchctl bootstrap "gui/$(id -u)" "$a"; sleep 6
look "and an ordinary LaunchAgent"
