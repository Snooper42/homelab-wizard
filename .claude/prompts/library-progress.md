# Library and Home: where the Nov 29 handoff stands

1. PR #998 (branch `claude/vibrant-wright-tw7gc4`) holds: Library bugs (replace-after-place, Undo restores, waiting shown, Music swap stage), Back/Forward, Library UI part 1, the Add your own app freeze, whole albums never trashed for one song, song-level duplicates (Keep both / Trash it), a replacement beets doesn't take puts the songs back, a zip's album has Undo, and Home items 1 to 4 (Fix N apps agrees with the rows, This Mac's bars and Pause in More…, category lines and logo tiles, pre-setup nights).
2. Still to do from the owner's list: the one-line Library activity bar (a per-file list and a Technical log), the shared header on the five library tabs (path line, stat strip, Scan), Music's two lyrics rows as one card, setup warnings out of *Recently done*, and the *Your libraries* counts.
3. The owner's album: `Mustard - Perfect Ten (2019).zip` is in the Mac's Trash. After the update ships, drag it to Downloads and click Tidy up now.
4. Kept on purpose: Movies and TV's Space card, and the ‹ that goes up to the parent.
5. Next step: merge #998 once CI is green on its head; then the activity bar in `web/src/tidy/Tidy.tsx` (`JobPanel`).
