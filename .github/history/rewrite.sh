#!/usr/bin/env bash
# The one-time history rewrite (README.md here). Run by
# .github/workflows/history.yml with MODE check or apply, in a full checkout
# whose origin can be pushed to with the workflow's token.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
repo="${GH_REPO:?}"
mode="${MODE:?}"
summary="${GITHUB_STEP_SUMMARY:-/dev/null}"
tmp="${RUNNER_TEMP:-$(mktemp -d)}"

say() { printf '%s\n' "$*" | tee -a "$summary"; }
die() { say "✗ $*"; exit 1; }

# The lines the rewrite removes, counted in a range's messages.
count_lines() {
	git log --format=%B "$1" | grep -cE '^(Claude-Session: https://claude\.ai/code/|Co-[Aa]uthored-[Bb]y: Claude)' || true
}

# Each commit's tree, authors and dates, in one order, to compare two histories.
shape() { git log --topo-order --format='%T %an <%ae> %ad | %cn <%ce> %cd' --date=raw "$1"; }

git fetch -q --force --tags origin '+refs/heads/*:refs/remotes/origin/*'
head="$(git rev-parse refs/remotes/origin/main)"

# rewrite makes the new history in $tmp/rw from main at $head, checks it, and
# brings it here as refs/rewritten/main.
rewrite() {
	rm -rf "$tmp/rw"
	git clone -q --no-local --no-tags --single-branch --branch main "file://$PWD" "$tmp/rw"
	git -C "$tmp/rw" reset -q --hard "$head"
	(cd "$tmp/rw" && git filter-repo --force --quiet --refs main --message-callback "$(cat "$here/callback.py")")
	git fetch -q "$tmp/rw" '+refs/heads/main:refs/rewritten/main'
	new="$(git rev-parse refs/rewritten/main)"

	old_n="$(git rev-list --count "$head")"
	new_n="$(git rev-list --count "$new")"
	old_lines="$(count_lines "$head")"
	new_lines="$(count_lines "$new")"
	[ "$old_n" = "$new_n" ] || die "commit count differs: $old_n before, $new_n after"
	[ "$(git rev-parse "$head^{tree}")" = "$(git rev-parse "$new^{tree}")" ] || die "the last commit's files differ"
	cmp -s <(shape "$head") <(shape "$new") || die "a commit's files, author or dates differ"
	[ "$new_lines" = 0 ] || die "$new_lines session links or co-author lines are left"
	say "| | Before | After |"
	say "|---|---|---|"
	say "| Commits on main | $old_n | $new_n |"
	say "| Session links and co-author lines | $old_lines | $new_lines |"
	say "| Files of every commit, authors and dates | | identical |"
	say "| Head | \`$head\` | \`$new\` |"
	say ""
}

# The releases kept: one per milestone, the two newest numbered ones (the
# version a Mac runs and the one before it, for Update and Undo), and nightly.
milestone_tags="$(python3 -c 'import json,sys; print("\n".join(m["tag"] for m in json.load(open(sys.argv[1]))))' "$here/milestones.json")"
newest_two="$(git tag -l 'v*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -2)"
keep="$(printf '%s\n' $milestone_tags $newest_two nightly | sort -u)"
kept() { grep -qxF "$1" <<<"$keep"; }

releases() {
	local page=1 out
	while :; do
		out="$(gh api "repos/$repo/releases?per_page=100&page=$page" --jq '.[] | "\(.id) \(.tag_name)"')"
		[ -n "$out" ] || break
		printf '%s\n' "$out"
		page=$((page + 1))
	done
}

stale_branches() {
	local open
	open="$(gh api "repos/$repo/pulls?state=open&per_page=100" --jq '.[] | select(.head.repo.full_name == "'"$repo"'") | .head.ref')"
	git for-each-ref --format='%(refname:lstrip=3)' refs/remotes/origin/ | while read -r b; do
		case "$b" in main | gh-pages | iphone-screenshots | HEAD) continue ;; esac
		grep -qxF "$b" <<<"$open" || echo "$b"
	done
}

all_releases="$(releases)"
all_tags="$(git tag -l)"
n_rel="$(grep -c . <<<"$all_releases" || true)"
n_tag="$(grep -c . <<<"$all_tags" || true)"
del_rel="$(while read -r id tag; do kept "$tag" || echo "$id $tag"; done <<<"$all_releases")"
del_tag="$(while read -r t; do kept "$t" || echo "$t"; done <<<"$all_tags")"
stale="$(stale_branches)"

case "$mode" in
check)
	rewrite
	git push -q --force origin "refs/rewritten/main:refs/heads/history/rewritten"
	gh workflow run ci.yml --repo "$repo" --ref history/rewritten
	say "Pushed to \`history/rewritten\`; CI started on it."
	say ""
	say "Apply would keep $(grep -c . <<<"$keep") releases and tags: $(tr '\n' ' ' <<<"$keep")"
	say "and delete $(grep -c . <<<"$del_rel" || true) of $n_rel releases and $(grep -c . <<<"$del_tag" || true) of $n_tag tags,"
	say "and these branches: $(tr '\n' ' ' <<<"$stale")"
	say ""
	say "For apply: expect_head \`$head\`, expect_rewritten \`$new\`"
	exit 0
	;;
apply) ;;
*) die "MODE is check or apply, not $mode" ;;
esac

# 1. The new history, on history/rewritten until the tags have moved.
if [ "$head" = "${EXPECT_REWRITTEN:?}" ]; then
	say "main is already the new history (\`$head\`)."
	new="$head"
elif [ "$head" = "${EXPECT_HEAD:?}" ]; then
	rewrite
	[ "$new" = "$EXPECT_REWRITTEN" ] || die "the rewrite made $new, not $EXPECT_REWRITTEN as check did"
	git push -q --force origin "$new:refs/heads/history/rewritten"
else
	die "main is $head: neither expect_head nor expect_rewritten, so something merged since check; run check again"
fi
git log --format='%H %T %ct' "$new" >"$tmp/index"

# 2. The milestones: each tag to the same commit in the new history, and its
# release retitled. First, so a refusal (this token may not point a new tag at
# a commit whose workflows differ from main's, docs/Releasing.md) stops the
# run before main changes. A moved tag keeps its files, and one moved by this
# token starts no release build.
python3 - "$here/milestones.json" "$tmp" <<'EOF'
import json, sys
for i, m in enumerate(json.load(open(sys.argv[1]))):
    open(f"{sys.argv[2]}/m{i}.notes", "w").write(m["notes"] + "\n")
    open(f"{sys.argv[2]}/m{i}.head", "w").write(f'{m["tag"]}\t{m["title"]}\n')
EOF
i=0
while [ -f "$tmp/m$i.head" ]; do
	IFS=$'\t' read -r tag title <"$tmp/m$i.head"
	old="$(git rev-parse "refs/tags/$tag^{commit}")"
	if git merge-base --is-ancestor "$old" "$new"; then
		to="$old"
	else
		to="$(awk -v k="$(git log -1 --format='%T %ct' "$old")" '$2 " " $3 == k { print $1 }' "$tmp/index")"
		[ "$(grep -c . <<<"$to")" = 1 ] || die "$tag: no single commit in the new history matches $old"
		git push -q --force origin "$to:refs/tags/$tag" || die "$tag could not be moved; main is unchanged"
		git tag -f "$tag" "$to" >/dev/null
	fi
	id="$(gh api "repos/$repo/releases/tags/$tag" --jq .id)"
	# No target_commitish: the tag already names the commit, and pointing the
	# release at one whose workflows differ from main's is refused (403).
	gh api -X PATCH "repos/$repo/releases/$id" -f name="$title" -F body=@"$tmp/m$i.notes" -f make_latest=false >/dev/null 2>"$tmp/err" ||
		die "$tag's release could not be retitled ($(cat "$tmp/err")); main is unchanged"
	say "- $tag: $title (\`${old:0:8}\` → \`${to:0:8}\`)"
	i=$((i + 1))
done

# 3. main.
if [ "$head" != "$new" ]; then
	git push --force-with-lease="refs/heads/main:$head" origin "$new:refs/heads/main"
	say "main force-pushed: \`$head\` → \`$new\`."
fi

# 4. Every other release, slowly enough for GitHub's limit on changes per hour.
failed=0
while read -r id tag; do
	[ -n "$id" ] || continue
	ok=0
	for wait in 0 60 120 240 480; do
		sleep "$wait"
		if gh api -X DELETE "repos/$repo/releases/$id" >/dev/null 2>"$tmp/err"; then ok=1; break; fi
		grep -q 'Not Found' "$tmp/err" && { ok=1; break; }
	done
	[ "$ok" = 1 ] || { echo "release $tag ($id): $(cat "$tmp/err")"; failed=$((failed + 1)); }
	sleep 7
done <<<"$del_rel"

# 5. Their tags, a hundred to a push.
if [ -n "$del_tag" ]; then
	xargs -n 100 sh -c 'git push -q origin $(printf ":refs/tags/%s " "$@")' sh <<<"$del_tag"
fi

# 6. Stale branches.
if [ -n "$stale" ]; then
	# shellcheck disable=SC2086
	git push -q origin --delete $stale
fi

gh workflow run ci.yml --repo "$repo" --ref main

after_rel="$(releases | grep -c . || true)"
after_tag="$(git ls-remote --tags origin | grep -vc '\^{}' || true)"
latest="$(gh api "repos/$repo/releases/latest" --jq .tag_name)"
say ""
say "| | Before | After |"
say "|---|---|---|"
say "| Releases | $n_rel | $after_rel |"
say "| Tags | $n_tag | $after_tag |"
say "| Branches deleted | | $(tr '\n' ' ' <<<"$stale") |"
say "| Latest release | | $latest |"
say ""
say "CI started on the new main."
[ "$failed" = 0 ] || die "$failed releases could not be deleted; run apply again to finish"
