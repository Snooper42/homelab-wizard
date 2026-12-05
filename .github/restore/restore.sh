#!/usr/bin/env bash
# One-time: brings back the releases taken off in the history rewrite, one per
# version, titled by its version, with its notes (releases.json, from the
# archive), each tag on its commit in the new history. Old releases come back
# as notes; their files went with them. Then titles every release by its
# version alone. MODE=check lists what apply would do; apply does it, and can
# be run again (what exists is left).
set -euo pipefail
repo="${GH_REPO:?}" mode="${MODE:-check}" here="$(dirname "$0")"
tmp="$(mktemp -d)"
say() { echo "$*" | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"; }
die() { say "✗ $*"; exit 1; }

have="$(gh api --paginate "repos/$repo/releases?per_page=100" --jq '.[].tag_name')"
python3 - "$here/releases.json" "$tmp" <<'PY'
import json, sys
for i, r in enumerate(json.load(open(sys.argv[1]))):
    open(f"{sys.argv[2]}/{i}.body", "w").write(r["body"] + "\n")
    print(i, r["tag"], r["commit"], str(r["prerelease"]).lower(), r["title"], sep="\t", file=open(f"{sys.argv[2]}/list", "a"))
PY

todo=0 tags=()
while IFS=$'\t' read -r i tag commit pre title; do
	grep -qxF "$tag" <<<"$have" && continue
	git merge-base --is-ancestor "$commit" origin/main || die "$tag: $commit is not on main"
	todo=$((todo + 1))
	git rev-parse -q --verify "refs/tags/$tag" >/dev/null || { git tag "$tag" "$commit"; tags+=("$tag"); }
done <"$tmp/list"
say "Releases now: $(grep -c . <<<"$have"). To bring back: $todo (tags to push: ${#tags[@]})."
[ "$mode" = apply ] || exit 0

# Tags first, a hundred to a push (pushed by this token, they start no build).
if [ ${#tags[@]} -gt 0 ]; then
	printf '%s\n' "${tags[@]}" | xargs -n 100 sh -c 'git push -q origin $(printf "refs/tags/%s " "$@")' sh
fi

# Then the releases, slowly enough for GitHub's limit on new content per hour.
failed=0
while IFS=$'\t' read -r i tag commit pre title; do
	grep -qxF "$tag" <<<"$have" && continue
	ok=0
	for wait in 0 60 120 240 480 600; do
		sleep "$wait"
		if gh api -X POST "repos/$repo/releases" -f tag_name="$tag" -f name="$title" -F body=@"$tmp/$i.body" \
			-F prerelease="$pre" -f make_latest=false </dev/null >/dev/null 2>"$tmp/err"; then ok=1; break; fi
		grep -q already_exists "$tmp/err" && { ok=1; break; }
	done
	[ "$ok" = 1 ] || { echo "$tag: $(cat "$tmp/err")"; failed=$((failed + 1)); }
	sleep 8
done <"$tmp/list"

# Every title is the version alone: a milestone's name ("0.48.1: The
# reliability work") goes to the top of its notes, and an old-style build
# title ("Homelab Wizard 0.54.6") loses its prefix.
gh api --paginate "repos/$repo/releases?per_page=100" --jq '.[] | select(.tag_name != "nightly") | [.id, .tag_name, .name] | @tsv' >"$tmp/all"
while IFS=$'\t' read -r id tag name; do
	version="${tag#v}" version="${version//-/ }"
	[ "$name" = "$version" ] && continue
	args=(-f name="$version")
	if [[ "$name" == *": "* ]]; then
		gh api "repos/$repo/releases/$id" --jq .body </dev/null >"$tmp/old"
		{ printf '**%s.**\n\n' "${name#*: }"; cat "$tmp/old"; } >"$tmp/new"
		args+=(-F body=@"$tmp/new")
	fi
	gh api -X PATCH "repos/$repo/releases/$id" "${args[@]}" </dev/null >/dev/null || { echo "$tag: could not retitle"; failed=$((failed + 1)); }
	sleep 2
done <"$tmp/all"

say "Releases now: $(gh api --paginate "repos/$repo/releases?per_page=100" --jq '.[].tag_name' | grep -c .); latest $(gh api "repos/$repo/releases/latest" --jq .tag_name)."
[ "$failed" = 0 ] || die "$failed could not be done; run apply again to finish"
