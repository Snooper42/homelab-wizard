#!/usr/bin/env python3
"""
Music, after and around music_organizer.py: what Tidy Up adds to the organizer without
changing it. Its genre map, tag helpers and APE handling are the organizer's own, imported.
Each job is in a music_tidy_*.py of its own (cleanup, explicit, lyrics, genres, file, album, space, navidrome, common);
this is the entry the app runs.

  python3 music_tidy.py free-space          verify, then put the originals' backup and the duplicates
                                            set aside in the Trash, and let the organizer close the cleanup
  python3 music_tidy.py navidrome-cleanup   full scan, wait for it, remove the missing entries
  python3 music_tidy.py playlists           a Navidrome smart playlist (.nsp) for each of your genres
  python3 music_tidy.py lyrics [--check]    time-synced lyrics from LRCLIB (--check only counts)
  python3 music_tidy.py lyrics --tidy       the songs' own lyrics set right, asking LRCLIB nothing
  python3 music_tidy.py genre-counts        how many songs are in each of your genres (changes nothing)
  python3 music_tidy.py explicit [--apply]  the albums that are the clean version; --apply swaps each for the
                                            explicit one from Soulseek
  python3 music_tidy.py cleanup             what's there twice, one artist under several names, album names to tidy, albums missing a
                                            song, and songs and files out of place (changes nothing)
  python3 music_tidy.py cleanup twice|artists|albums|loose --apply [id...]
                                            that part set right; an artist's id may say the name kept, id=Name
  python3 music_tidy.py file <paths>        file new music: shrink, compare, match with beets, genre, lyrics
  python3 music_tidy.py file <path> --album <MusicBrainz release id>
                                            songs with no names: the album's names written onto them, then filed

For apps: --events json prints one JSON object per line; exit codes 0 ok, 1 error, 2 verify found
missing songs, 130 stopped.
"""
import media_common as mc
from music_tidy_cleanup import cleanup, names_back
from music_tidy_common import mo
from music_tidy_explicit import explicit
from music_tidy_file import file_music
from music_tidy_genres import genre_counts, playlists
from music_tidy_lyrics import lyrics
from music_tidy_navidrome import navidrome_cleanup
from music_tidy_space import free_space


def main():
    ap = mc.base_parser("music_tidy.py", __doc__, ["free-space", "navidrome-cleanup", "playlists", "lyrics",
                                                   "genre-counts", "explicit", "cleanup", "names", "file"])
    ap.add_argument("--check", action="store_true", help="lyrics: count only, change nothing")
    ap.add_argument("--tidy", action="store_true", help="lyrics: set the songs' own lyrics right, asking LRCLIB nothing")
    ap.add_argument("--keep-both", action="store_true", help="file: file it even where every song is in the library already")
    ap.add_argument("--album", help="file: the MusicBrainz album these songs are (Name these songs), written onto them first")
    args = ap.parse_intermixed_args()  # cleanup artists --apply <id>: a part, a flag, then ids
    mc.begin(args, "music", "music %s" % args.action)
    if args.library:
        mo.config.CFG["music"]["library"] = args.library
    if args.action == "free-space":
        return free_space(args)
    if args.action == "navidrome-cleanup":
        return navidrome_cleanup(args)
    if args.action == "playlists":
        return playlists(args)
    if args.action == "lyrics":
        return lyrics(args)
    if args.action == "genre-counts":
        return genre_counts(args)
    if args.action == "explicit":
        return explicit(args)
    if args.action == "cleanup":
        return cleanup(args)
    if args.action == "names":  # Undo's own (trash_restore.py): the names put back from the list it wrote
        return names_back(args)
    if not args.paths:
        mc.die("Which files?", "music_tidy.py file <file or folder>...")
    return file_music(args)


if __name__ == "__main__":
    mc.run_main(main)
