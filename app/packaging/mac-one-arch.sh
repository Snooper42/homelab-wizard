#!/usr/bin/env bash
# One processor's Homelab Wizard, from the app built for both: its programs without the other processor's half, and
# Library's own Python (scripts/pack-python.sh), so nothing needs installing. Not signed yet.
#
#   app/packaging/mac-one-arch.sh <the app> <arm64|amd64> <folder>
set -euo pipefail

app="$1"; arch="$2"; dest="$3"
case "$arch" in arm64) mach=arm64 ;; amd64) mach=x86_64 ;; *) echo "no Mac runs on $arch" >&2; exit 2 ;; esac
one="$dest/$(basename "$app")"
rm -rf "$one"
mkdir -p "$dest"
ditto "$app" "$one"
# Links aren't followed: Helpers/homelab is one to the agent's program, thinned once.
find "$one/Contents" -type f -perm -u+x | while IFS= read -r f; do
	case "$(lipo -archs "$f" 2>/dev/null || true)" in
	*" "*) lipo -thin "$mach" -output "$f.thin" "$f" && chmod 755 "$f.thin" && mv "$f.thin" "$f" ;;
	esac
done
[ "$(lipo -archs "$one/Contents/MacOS/$(defaults read "$PWD/$one/Contents/Info" CFBundleExecutable)")" = "$mach" ]
"$(dirname "$0")/../../scripts/pack-python.sh" "$arch" "$one/Contents/Resources/python/$arch"
