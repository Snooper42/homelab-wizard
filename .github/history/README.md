# The one-time history rewrite

`.github/workflows/history.yml` runs `rewrite.sh` once, by hand, and both go
once it has run.

- `callback.py` is the body of `git filter-repo --message-callback`: it takes
  the tool session links and co-author lines out of main's commit messages,
  and changes nothing else (files, authors and dates stay).
- `milestones.json` is the release kept for each milestone, with its title and
  notes. Its tag moves to the same commit in the new history, so its files
  stay.

`check` rewrites a copy, compares it with main and pushes it to
`history/rewritten` for CI. `apply` does the same, moves the milestone tags and
retitles their releases (first, so a refused tag stops it before main changes),
force-pushes main, deletes every other release and tag except the two
newest numbered ones and `nightly`, and deletes every branch but `main`,
`gh-pages`, `iphone-screenshots` and those of open pull requests.
