#!/bin/bash
# Every READY FOR MAC VERIFICATION item in docs/Known Issues.md that can be
# checked without a person, in one run, with what each should show beside
# it. It only reads: it changes no app, setting or record of the
# household's (the live check runs in a throwaway workspace of its own).
# Paste the whole output back; each block names its issue.
#
#   scripts/verify-mac.sh            run it
#   scripts/verify-mac.sh --cloud    the live check also backs up into the
#                                    Proton Drive folder and restores from it
#
# What still needs a person is listed at the end, not run.
set -uo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

check() { # check <issue> <what it should show> <command...>
	local issue="$1" expect="$2"
	shift 2
	echo
	echo "=== $issue"
	echo "--- expect: $expect"
	echo "--- run: $*"
	"$@" 2>&1
	echo "--- exit: $?"
}

echo "Homelab Wizard Mac verification, $(date '+%a %b %-d %Y, %-I:%M %p %Z'), $(sw_vers -productName 2>/dev/null || uname -s) $(sw_vers -productVersion 2>/dev/null || uname -r), commit $(git rev-parse --short HEAD 2>/dev/null || echo unknown)"

check "ISSUE-0003, 0005, 0015, 0016, 0018 (the live check)" \
	"every row PASS" \
	./homelab doctor --live "$@"

check "ISSUE-0007" \
	"the After a restart section matches System Settings (FileVault, Automatically log in, Start up after a power failure)" \
	bash -c './homelab doctor 2>&1 | sed -n "/After a restart/,/^$/p"'

check "ISSUE-0025" \
	"no 'answers from the internet' line" \
	bash -c './homelab doctor 2>&1 | grep -i "answers from the internet" || echo "(none)"'

check "ISSUE-0025" \
	"home only: Vaultwarden, Paperless-ngx, with no warning under it" \
	./homelab domain status

check "ISSUE-0028" \
	"nothing about AdGuard's upstream" \
	bash -c './homelab doctor 2>&1 | grep -i "upstream" || echo "(none)"'

check "ISSUE-0030" \
	"no 'uses Tailscale's DNS for itself' warning" \
	bash -c './homelab doctor 2>&1 | grep -i -E "tailscale|home dns" || echo "(none)"'

check "ISSUE-0027, 0029, 0030" \
	"the Mac's addresses, port 53, what moved; ends with 'What to give the phones and computers', the Tailscale address under 'Devices with Tailscale on'" \
	./homelab adguard check

check "ISSUE-0027" \
	"names the address your devices use" \
	cat data/adguard-dns.json

check "ISSUE-0001" \
	"no Lua errors" \
	bash -c './homelab logs nginx-proxy-manager --tail 500 2>&1 | grep -i "lua" || echo "(none)"'

check "ISSUE-0001" \
	"nginx_proxy_manager with a recent last pull" \
	./homelab compose crowdsec exec crowdsec cscli bouncers list

cat <<'EOF'

=== Still needs a person (not run; each in docs/Known Issues.md › its Verify)
- ISSUE-0005: log out and back in, then ./homelab schedule status reads com.homelab.agent installed
- ISSUE-0006: quit OrbStack and wait for the healthchecks.io alert
- ISSUE-0011, 0030: on mobile data, ./homelab notify test reaches the phone; the passwords address opens
- ISSUE-0015: the menu bar item appears once, its links open; ./homelab wire --apply twice says each link is made
- ISSUE-0017: Update now from the app; ./homelab update ntfy then ./homelab rollback ntfy --apply
- ISSUE-0018: Settings › This Mac › Storage matches df -h ~ /Volumes/Media; unplug the drive and its line goes
- ISSUE-0032: pair a second computer from Settings › Devices; Start or Stop there changes the Mac
EOF
