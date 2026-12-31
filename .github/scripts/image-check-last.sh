#!/bin/sh
# Fetches the image check's last published list to $1, as anyone can, with
# no token. There is none before the first; any other answer is a failure,
# so a bad moment at GitHub never starts the list again from nothing.
set -eu
base="https://github.com/$GITHUB_REPOSITORY/releases/download/image-check"
# The second name is there only when a publish stopped partway.
for name in image-check.json image-check.next.json; do
  code="$(curl -sSL --retry 3 --max-time 120 -o "$1" -w '%{http_code}' "$base/$name")"
  case "$code" in
    200) exit 0 ;;
    404) rm -f "$1" ;;
    *) rm -f "$1"; echo "The last list: GitHub answered $code." >&2; exit 1 ;;
  esac
done
echo "No list has been published yet."
