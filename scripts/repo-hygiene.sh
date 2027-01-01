#!/usr/bin/env bash
# Repository hygiene: what CI checks on each pull request, and what the
# weekly run (.github/workflows/repo-hygiene.yml) keeps up to date.
#
#   scripts/repo-hygiene.sh                    # the same as --check
#   scripts/repo-hygiene.sh --check            # attribution, links, versions
#   scripts/repo-hygiene.sh --check-deps       # go mod tidy changes nothing
#   scripts/repo-hygiene.sh --check-generated  # the generated docs are current
#   scripts/repo-hygiene.sh --fix              # go mod tidy, regenerate docs
#
# Several can be given at once. --check:
#   - no AI-attribution line (a co-author or session trailer, a "Generated
#     with Claude Code" footer) outside .claude/ and .githooks/
#   - no merge conflict's markers left in a file: in a Go raw string or a
#     page they compile, and pass every test
#   - every internal Markdown link resolves, and no page has a version of
#     its own (homelab validate)
#   - every outside address the code can call is on the privacy page or in
#     docs/Security.md's list of what leaves the computer
#   - VERSION is a plain version number; app/wails.json's productVersion is
#     a placeholder the release build overwrites, so it is only reported
#   - no host name under the owner's GitHub name (their domain shares it);
#     docs and tests say example.com. The app's reverse-DNS ids
#     (com.snooper42..., io.github.snooper42...) and the GitHub Pages site
#     are not host names of the owner's and stay
#
# Exits non-zero when a check fails. Needs Go (and Git).
set -uo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root" || exit 1
check=0 deps=0 generated=0 fix=0
[ $# -eq 0 ] && check=1
for a in "$@"; do
	case "$a" in
	--check) check=1 ;;
	--check-deps) deps=1 ;;
	--check-generated) generated=1 ;;
	--fix) fix=1 ;;
	-h | --help) sed -n '2,27p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
	*) echo "unknown option: $a" >&2; exit 2 ;;
	esac
done

failed=0
fail() { echo "✗ $*"; failed=$((failed + 1)); }
ok() { echo "✓ $*"; }

# The lines that say an AI tool wrote a commit or a pull request. The
# Finances payee *ANTHROPIC CLAUDE* (a card merchant) is product data and
# matches none of them.
attribution='^[[:space:]]*(Co-Authored-By:.*(Claude|anthropic)|Claude-Session:|(🤖[[:space:]]*)?_?Generated (with|by) \[Claude Code\]\()|claude\.ai/code/session_'

if [ "$fix" = 1 ]; then
	for d in . app; do
		(cd "$d" && go mod tidy) && ok "go mod tidy in $d" || fail "go mod tidy in $d"
	done
	go run ./cmd/homelab --root . docs >/dev/null && ok "generated docs rewritten (homelab docs)" || fail "homelab docs"
fi

if [ "$check" = 1 ]; then
	hits="$(git grep -n -I -i -E "$attribution" -- . ':!.claude/' ':!.githooks/' ':!scripts/repo-hygiene.sh' ':!.github/workflows/repo-hygiene.yml' 2>/dev/null || true)"
	if [ -n "$hits" ]; then
		fail "AI-attribution lines outside .claude/ and .githooks/:"
		printf '%s\n' "$hits" | head -20 | sed 's/^/    /'
	else
		ok "no AI-attribution lines"
	fi
	hits="$(git grep -n -I -E '^(<{7}|>{7}|\|{7})( |$)' 2>/dev/null || true)"
	if [ -n "$hits" ]; then
		fail "a merge conflict's markers:"
		printf '%s\n' "$hits" | head -20 | sed 's/^/    /'
	else
		ok "no merge conflict's markers"
	fi
	# The owner's domain contains their GitHub name, so any host name under
	# that name (homelab.<name>.<tld>) is theirs. The pattern names only the
	# GitHub name, which the module path already makes public.
	owner='(^|[^[:alnum:]._-])([[:alnum:]-]+\.)*snooper42\.[[:alpha:]]{2,}'
	hits="$(git grep -n -I -i -o -E "$owner" -- . ':!scripts/repo-hygiene.sh' 2>/dev/null |
		grep -v -i -E '(com|github)\.snooper42\.|snooper42\.github' || true)"
	if [ -n "$hits" ]; then
		fail "host names under the owner's GitHub name (say example.com):"
		printf '%s\n' "$hits" | head -20 | sed 's/^/    /'
	else
		ok "no host names under the owner's GitHub name"
	fi
	if out="$(go run ./cmd/homelab --root . validate 2>&1)"; then
		ok "links and docs versions ($(printf '%s\n' "$out" | tail -1 | sed 's/^[ ✓]*//'))"
	else
		fail "homelab validate:"
		printf '%s\n' "$out" | grep -v '^\s*✓' | tail -20 | sed 's/^/    /'
	fi
	# The hosts written in the code that runs on the household's computer.
	# Left out: the ones only ever opened in a browser or named, never called.
	opened='^(www\.apple\.com|www\.w3\.org|slsa\.dev|token\.actions\.githubusercontent\.com|account\.protonvpn\.com|aistudio\.google\.com|calibre-ebook\.com|(one\.)?dash\.cloudflare\.com|dashboard\.plaid\.com|docs\.docker\.com|docs\.ntfy\.sh|fpl\.com|hardcover\.app|healthchecks\.io|hc-ping\.com|login\.tailscale\.com|ollama\.com|orbstack\.dev|platform\.(claude|openai)\.com|tailscale\.com|torbox\.app|www\.docker\.com|www\.python\.org|host\.docker\.internal|reddit\.com|youtube\.com)$'
	hosts="$(git grep -h -I -o -E '(https?|tls)://[A-Za-z0-9.-]+\.[a-z]{2,}' -- 'internal/*.go' 'cmd/*.go' 'app/*.go' 'web/src' 'tools/media/*.py' ':!*_test.go' ':!*/test_*.py' ':!internal/tools' |
		sed -E 's#^[a-z]+://##' | sort -u | grep -v -E '(^|\.)example\.(com|org|net|test)$' | grep -v -E "$opened" || true)"
	missing=""
	for h in $hosts; do
		grep -q -F "$h" docs/Privacy.md docs/Security.md || missing="$missing $h"
	done
	if [ -n "$missing" ]; then
		fail "outside addresses the code names and docs/Security.md (What leaves this computer) doesn't:$missing"
	else
		ok "every outside address is written down ($(printf '%s\n' "$hosts" | grep -c .))"
	fi
	# The Wails command that builds the app, wherever it is named, is the version the app is written for.
	w="$(sed -n 's#^[[:space:]]*github.com/wailsapp/wails/v2 \(v[0-9.]*\).*#\1#p' app/go.mod | head -1)"
	other="$(git grep -n -I -o -E 'wails/v2/cmd/wails@v[0-9.]+' -- . ':!CHANGELOG.md' | grep -v -E "@${w//./\\.}\$" || true)"
	if [ -z "$w" ]; then
		fail "app/go.mod names no Wails version"
	elif [ -n "$other" ]; then
		fail "app/go.mod has Wails $w, and these name another:"
		printf '%s\n' "$other" | sed 's/^/    /'
	else
		ok "one Wails version ($w)"
	fi
	v="$(tr -d '[:space:]' < VERSION)"
	if [[ "$v" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
		ok "VERSION is $v"
	else
		fail "VERSION is not a version number: '$v'"
	fi
	w="$(sed -n 's/.*"productVersion"[^"]*"\([^"]*\)".*/\1/p' app/wails.json | head -1)"
	[ -n "$w" ] && [ "$w" != "$v" ] && echo "  (app/wails.json's productVersion is $w, a placeholder: the release build writes the version it builds)"
fi

if [ "$deps" = 1 ]; then
	for d in . app; do
		if (cd "$d" && go mod tidy -diff >/dev/null 2>&1); then
			ok "go mod tidy changes nothing in $d"
		else
			fail "go mod tidy would change $d (run scripts/repo-hygiene.sh --fix):"
			(cd "$d" && go mod tidy -diff 2>/dev/null | head -20 | sed 's/^/    /')
		fi
	done
fi

if [ "$generated" = 1 ]; then
	if out="$(go run ./cmd/homelab --root . docs --check 2>&1)"; then
		ok "generated docs are current"
	else
		fail "generated docs are out of date (run scripts/repo-hygiene.sh --fix):"
		printf '%s\n' "$out" | tail -15 | sed 's/^/    /'
	fi
fi

[ "$failed" = 0 ] && exit 0
echo "$failed check(s) failed"
exit 1
