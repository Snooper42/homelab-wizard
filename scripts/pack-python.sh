#!/usr/bin/env bash
# Library's own Python, to ship inside the app: python-build-standalone's build (pinned, checked against its SHA-256),
# with every package Library's music needs (tools/media/requirements, pinned with hashes) already in it, and without
# what Library never uses. The program is named after the app, so a list of what runs says whose it is.
#
#   scripts/pack-python.sh <arm64|amd64|linux-amd64> <folder>
#
# Nothing in it changes once packed: its modules are compiled here, so a run writes nothing into the signed app.
set -euo pipefail

arch="$1"; dest="$2"
case "$dest" in /*) ;; *) dest="$PWD/$dest" ;; esac # it is run from other folders too
version=3.13.18; build=20261215
case "$arch" in
	arm64) triple=aarch64-apple-darwin; platform=macosx_14_0_arm64; sha=d48c41b0e03bb060c3a87e18b00e4b1947671fb0286fa6c9066e1637f40c82c8 ;;
	amd64) triple=x86_64-apple-darwin; platform=macosx_14_0_x86_64; sha=f42a1c210e73a27dcbecb5bafc0ef6733b5d9f2606c73fc714ecef3e3428cfc0 ;;
	linux-amd64) triple=x86_64-unknown-linux-gnu; platform="manylinux_2_28_x86_64 manylinux_2_17_x86_64 manylinux2014_x86_64"; sha=ff74eb4cbfedf13968cb04545b4626bbcd1c05bf976f7dbaa625cb5143ef44b7 ;;
	*) echo "no Python to pack for $arch" >&2; exit 2 ;;
esac
short="${version%.*}"
here="$(cd "$(dirname "$0")/.." && pwd)"
name="Homelab Wizard Library"
[ ! -e "$dest" ] || { echo "$dest is there already" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
# A dropped connection is tried again too; the checksum below decides whatever comes.
curl -fsSL --retry 4 --retry-all-errors -o "$work/python.tar.gz" \
	"https://github.com/astral-sh/python-build-standalone/releases/download/$build/cpython-$version%2B$build-$triple-install_only_stripped.tar.gz"
if command -v shasum >/dev/null; then got="$(shasum -a 256 "$work/python.tar.gz")"; else got="$(sha256sum "$work/python.tar.gz")"; fi
[ "${got%% *}" = "$sha" ] || { echo "Python's download does not match its checksum (expected $sha, got ${got%% *})" >&2; exit 1; }
tar -xzf "$work/python.tar.gz" -C "$work"
py="$work/python"

# The packed Python installs its own packages where it runs here; for another system, one of the same version does.
runs=yes; with="$py/bin/python$short"
"$with" -c '' 2>/dev/null || { runs=""; with="$(command -v "python$short")"; }
tags=(); for p in $platform; do tags+=(--platform "$p"); done
PYTHONNOUSERSITE=1 "$with" -m pip install --quiet --root-user-action ignore --disable-pip-version-check --no-warn-script-location --require-hashes --only-binary :all: --no-compile \
	"${tags[@]}" --python-version "$short" --implementation cp --target "$work/packages" -r "$here/tools/media/requirements/music-$short.txt"

lib="$py/lib/python$short"
rm -rf "$lib/site-packages"
mv "$work/packages" "$lib/site-packages"
rm -rf "$lib/site-packages/bin" "$lib"/{test,idlelib,tkinter,turtledemo,ensurepip,lib2to3} "$lib"/config-* "$py"/{include,share} \
	"$py"/lib/{tcl,tk,itcl,thread,libtcl,libtk,pkgconfig}*
find "$lib/lib-dynload" -name '_tkinter*' -delete
find "$lib/site-packages" -type d -name tests -prune -exec rm -rf {} +
find "$py" -type d -name __pycache__ -prune -exec rm -rf {} +
# Only its own packages: never those this person installed for a Python of theirs. (site itself is built into the
# program, so changing site.py does nothing.)
cat >"$lib/site-packages/sitecustomize.py" <<'PY'
import site
import sys

site.ENABLE_USER_SITE = False
sys.path[:] = [p for p in sys.path if p != site.getusersitepackages()]
PY
mv "$py/bin/python$short" "$work/$name"
rm -rf "$py/bin"; mkdir "$py/bin"
mv "$work/$name" "$py/bin/$name"
[ -n "$runs" ] && with="$py/bin/$name"

mkdir -p "$(dirname "$dest")"
mv "$py" "$dest"
[ -n "$runs" ] && with="$dest/bin/$name"
# Compiled for good (unchecked): dates that change as the app is copied don't make Python write them again.
PYTHONDONTWRITEBYTECODE=1 "$with" -m compileall -q -f -j 0 --invalidation-mode unchecked-hash -s "$dest" "$dest/lib/python$short" >"$work/compiled" 2>&1 ||
	{ cat "$work/compiled" >&2; exit 1; }

if [ -n "$runs" ]; then
	# Loaded as Library loads them, from a folder of its own, with nothing written into the pack, new dates or not.
	files() { (cd "$dest" && find . -type f -exec cksum {} + | sort); }
	before="$(files)"
	find "$dest" -name '*.py' -exec touch {} +
	(cd "$work" && "$dest/bin/$name" -c 'import ssl, sqlite3, beets.ui, mediafile, mutagen, numpy, PIL.Image, pylast, requests, acoustid, site, sys
assert not site.ENABLE_USER_SITE and all(p.startswith(sys.prefix) for p in sys.path if p), sys.path')
	[ "$before" = "$(files)" ] || { echo "a run wrote into the packed Python" >&2; exit 1; }
fi
echo "Python $version for $arch: $(du -sm "$dest" | cut -f1) MB"
