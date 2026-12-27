#!/usr/bin/env bash
# Whether Library's built-in Python (scripts/pack-python.sh) is the newest of its line, and its checksums are the ones
# its builder publishes. The nightly run asks; Dependabot can't see this pin.
#
#   scripts/python-pin.sh
#
# Ends with 0 when it is the newest, 10 when a newer one is out, and 1 when it couldn't find out: never "up to date"
# without having looked. PYTHON_BUILDS and PYTHON_LATEST are other addresses to ask, for its test.
set -euo pipefail

pack="$(cd "$(dirname "$0")" && pwd)/pack-python.sh"
latest="${PYTHON_LATEST:-https://raw.githubusercontent.com/astral-sh/python-build-standalone/latest-release/latest-release.json}"
builds="${PYTHON_BUILDS:-https://github.com/astral-sh/python-build-standalone/releases/download}"
unknown() { echo "Couldn't check Library's Python: $*"; exit 1; }
get() { curl -fsSL --retry 4 --max-time 60 "$1"; }

have="$(sed -n 's/^version=\([0-9.]*\); build=[0-9]*$/\1/p' "$pack")"
build="$(sed -n 's/^version=[0-9.]*; build=\([0-9]*\)$/\1/p' "$pack")"
[ -n "$have" ] && [ -n "$build" ] || unknown "no version and build in scripts/pack-python.sh"
line="${have%.*}"

tag="$(get "$latest" | sed -n 's/.*"tag": *"\([0-9]*\)".*/\1/p')" || unknown "the newest build's number didn't come"
[ -n "$tag" ] || unknown "the newest build has no number"
sums="$(get "$builds/$tag/SHA256SUMS")" || unknown "build $tag's list didn't come"
newest="$(printf '%s\n' "$sums" | sed -n "s/.* cpython-\(${line/./\\.}\.[0-9]*\)+$tag-aarch64-apple-darwin-install_only_stripped\.tar\.gz\$/\1/p" | sort -t. -k3,3n | tail -1)"
[ -n "$newest" ] || unknown "build $tag has no Python $line"

# The pinned checksums, against the builder's own list for that build.
own="$sums"
[ "$tag" = "$build" ] || own="$(get "$builds/$build/SHA256SUMS")" || unknown "build $build's list didn't come"
pins=0
while read -r triple sha; do
	pins=$((pins + 1))
	case "$own" in
	*"$sha  cpython-$have+$build-$triple-install_only_stripped.tar.gz"*) ;;
	*) unknown "the checksum for $triple isn't the one build $build lists" ;;
	esac
done < <(sed -n 's/.*triple=\([a-z0-9_-]*\);.* sha=\([0-9a-f]\{64\}\) ;;$/\1 \2/p' "$pack")
[ "$pins" -gt 0 ] || unknown "no checksums in scripts/pack-python.sh"

if [ "${newest##*.}" -gt "${have##*.}" ]; then
	echo "Library's built-in Python is $have, and $newest is out (build $tag)."
	exit 10
fi
echo "Library's built-in Python $have is the newest $line, and its $pins checksums are its builder's."
