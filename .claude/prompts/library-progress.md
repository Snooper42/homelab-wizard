# Library: where the Nov 29 handoff stands

1. PR #998 (branch `claude/vibrant-wright-tw7gc4`): commits 1 (bugs), 2 (Back/Forward), 3 (Library UI, part) pushed.
2. Commit 3 not yet done: the activity bar (one line while running and when done, a per-file list, a Technical log toggle), a PageHeader on the five library tabs (path line, stat strip, Scan), Music's two lyrics rows as one card, *Recently done* never showing setup warnings with green ticks, the Your libraries counts.
3. Kept on purpose: Movies and TV's Space card (it holds the lean / could shrink / with Tdarr split and Tdarr's language, which the header doesn't), and the existing ‹ (up to the parent; Forward › added beside it).
4. Also open: `music_tidy.file_music` trashes and `beet rm`s an album before its import (the same ordering bug video_engine had).
5. Next step: CI on #998 green → merge; then the activity bar in `web/src/tidy/Tidy.tsx` (`JobPanel`), Overview only.
