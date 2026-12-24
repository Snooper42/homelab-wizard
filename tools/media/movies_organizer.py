#!/usr/bin/env python3
"""
Movies organizer: shrinks the film library through Tdarr and files new films.

  python3 movies_organizer.py status           where things stand (--json for an app)
  python3 movies_organizer.py scan             find the films that waste space; changes nothing
  python3 movies_organizer.py run              hand them to Tdarr's queue, collect what's done
  python3 movies_organizer.py collect          put Tdarr's finished copies in place (the homelab runs it)
  python3 movies_organizer.py file <paths>     file new downloads as Title (Year)/Title (Year).mkv
  python3 movies_organizer.py genre-counts     how many films are in each genre (Jellyfin's, or the .nfo files'); changes nothing
  python3 movies_organizer.py dedupe           put the extra copies of a film the scan found in the Trash (it asks)
  python3 movies_organizer.py leftovers        keep the originals: the copies a shrink cut short left beside them go to the Trash (it asks)
  python3 movies_organizer.py series           a collection in Jellyfin for each film series: a look; --apply makes them, series-undo <run> puts back
  python3 movies_organizer.py letgo <names>    the films nobody wants to keep go to the Trash, by folder name (it asks)

A film wastes space when its video is H.264 or older (HEVC or AV1 is about half the size), its
audio is uncompressed or lossless, or it carries audio and subtitle tracks in languages you don't
keep. Tdarr writes its smaller copy to a hidden folder; this checks it plays as long as the
original, swaps it in, aligns the subtitles (ffsubsync), tells Plex/Jellyfin about that folder
alone, and puts the original in the Trash.

For apps: --events json prints one JSON object per line; exit codes 0 ok, 1 error, 130 stopped.
"""
import re
from pathlib import Path

import media_common as mc
import video_engine as ve

YEAR_RE = re.compile(r"(?<![\d])((?:19|20)\d{2})(?![\d])")
# A film's folder as Library names it, with or without the id some apps add ({tmdb-949}).
FOLDER_RE = re.compile(r"^(.+ \((?:19|20)\d{2}\))(?:\s*[\[{][^\]}]*[\]}])*$")
GENERIC_STEMS = re.compile(r"(?i)^(movie|film|video|main|feature|[a-z]{2,6}-[\w.]+)$")


def parse_movie(name):
    """'The.Matrix.1999.1080p.BluRay.x264-GRP' → ('The Matrix', 1999); no year → (title, None)."""
    s = re.sub(r"^\[[^\]]*\]\s*", "", name)
    years = [m for m in YEAR_RE.finditer(s) if m.start() > 0]
    if years:
        m = years[-1] if len(years) > 1 and years[-1].start() > 3 else years[0]
        title = ve.tidy_title(s[:m.start()])
        if title:
            return title, int(m.group(1))
    title = ve.tidy_title(ve.JUNK_RE.sub("", s))
    return (title, None) if title else (None, None)


def movie_reading(path, lib=None):
    """What a film's name says it is: (title, year, the name it was read from), its own name or, when that says
    too little (no year, or 'movie.mkv'), its folder's. (None, None, name) when neither says."""
    path = Path(path)
    title, year = parse_movie(path.stem)
    said = path.name
    if (not year or not title or GENERIC_STEMS.match(path.stem)) and path.parent != lib:
        t2, y2 = parse_movie(path.parent.name)
        if y2 or not title:
            title, year, said = t2, y2, path.parent.name
    return title, year, said


class Movies(ve.VideoEngine):
    kind = "movies"
    section = "movies"

    def destination(self, path, lib):
        path = Path(path)
        title, year, _ = movie_reading(path, lib)
        if not title:
            return None
        name = mc.safe_name("%s (%d)" % (title, year) if year else title)
        existing = self.existing_folder(lib, name)
        return lib / existing / (name + path.suffix.lower())

    @staticmethod
    def existing_folder(lib, name):
        key = mc.name_key(name)
        try:
            for d in lib.iterdir():
                if d.is_dir() and mc.name_key(d.name) == key:
                    return d.name
        except OSError:
            pass
        return name

    noun = ("film", "films")

    def dup_key(self, path):
        # A version kept on purpose (Heat (1995) - Director's Cut, - 4K) is its own film.
        if re.search(r"\((?:19|20)\d{2}\)\s+-\s+\S", path.stem) or ve.SAMPLE_RE.search(path.stem):
            return None
        title, year = parse_movie(path.stem)
        if (not year or not title) and path.parent != self.lib:
            title, year = parse_movie(path.parent.name)
        return (mc.name_key(title), year) if title and year else None

    def items(self):
        out = []
        for p in sorted(self.lib.iterdir()):
            if mc.is_hidden(p):
                continue
            if p.is_dir() and mc.walk_files(p, mc.VIDEO_EXT):
                out.append(p)
            elif p.is_file() and p.suffix.lower() in mc.VIDEO_EXT and not ve.SAMPLE_RE.search(p.stem):
                out.append(p)
        return out

    def nfo_genre(self, item):
        if item.is_file():
            nfos = [item.with_suffix(".nfo")]
        else:
            nfos = [item / "movie.nfo"] + [v.with_suffix(".nfo") for v in mc.walk_files(item, mc.VIDEO_EXT)]
        for n in nfos:
            g = ve.nfo_genres(n)
            if g:
                return g[0]
        return None

    def proper_name(self, video, others):
        """Its folder's name, "Heat (1995)", where the file's own agrees (or says nothing) and it's the only film there."""
        folder = video.parent
        said = FOLDER_RE.match(mc.nfc(folder.name))
        if folder == self.lib or not said:
            return None
        want = mc.safe_name(said.group(1))
        stem = mc.nfc(video.stem)
        if stem == want or stem.startswith(want + " - "):  # right, or a version kept on purpose
            return ""
        if len(others) != 1:
            return None
        title, year = parse_movie(video.stem)
        mine, mine_year = parse_movie(want)
        if GENERIC_STEMS.match(video.stem) or title and mc.name_key(title) == mc.name_key(mine) and year in (None, mine_year):
            return want
        return None

    def same_item(self, dest):
        folder = dest.parent
        if not folder.is_dir():
            return []
        # Another version kept on purpose (Heat (1995) - Director's Cut.mkv, as Jellyfin and Plex name
        # them) is not this one.
        version = mc.nfc(dest.stem).casefold() + " - "
        return [p for p in folder.iterdir() if p.is_file() and p.suffix.lower() in mc.VIDEO_EXT
                and not ve.SAMPLE_RE.search(p.stem) and not mc.nfc(p.stem).casefold().startswith(version)]


def main():
    ap = mc.base_parser("movies_organizer.py", __doc__, ["status", "scan", "run", "collect", "file", "genre-counts", "dedupe", "leftovers", "letgo", "posters", "names", "series", "series-undo"])
    args = ap.parse_args()
    eng = Movies()
    if args.action == "status":
        mc.load_settings(args.config, events=args.events)
        if args.library:
            mc.mo.config.CFG.setdefault("movies", {})["library"] = args.library
        return eng.status(args.json)
    mc.begin(args, "movies", "movies %s" % args.action)
    if args.action == "scan":
        return eng.scan()
    if args.action == "run":
        return eng.run()
    if args.action == "collect":
        return eng.collect()
    if args.action == "genre-counts":
        return eng.genre_counts()
    if args.action == "dedupe":
        return eng.dedupe()
    if args.action == "leftovers":
        return eng.keep_originals()
    if args.action == "letgo":
        return eng.let_go(args.paths)
    if args.action == "posters":
        return eng.posters()
    if args.action == "names":
        return eng.names(args.paths, apply=args.apply)
    if args.action == "series":
        import film_series
        return film_series.series(eng, args.paths, args.apply)
    if args.action == "series-undo":
        import film_series
        return film_series.undo(eng, args.paths)
    if not args.paths:
        mc.die("Which files?", "movies_organizer.py file <file or folder>...")
    if not eng.file(args.paths, apply=args.apply or args.yes):
        raise SystemExit(1)


if __name__ == "__main__":
    mc.run_main(main)
