"""The Audiobooks drop audit (Lane A's 0b, Dec 4, 2026; Lane B's task 3 starts from it).

A messy collection, as real downloads come: release groups and codec tags in names, Part N, CD1, (2 of 3),
bad tags, and parts in different folders. Each case is dropped on Library's Audiobooks as the owner would
(homelab media inbox organize audiobooks <paths> --apply), through the real inbox and audiobook_organizer.py,
with only ffmpeg and ffprobe stood in for (each file's tags and length are the fixture's). A whole-library
run (audiobook_organizer.py scan and run) is measured the same way on a messy library.

Each case says what is right (want) and what Library does today (today). Where they differ, the case is a
known gap: its test asserts today's result, so the gap stays measured, and the day Lane B's pilot fixes it,
the test fails until its `today` is set to its `want`. Nothing is skipped.

AUDIT=1 python3 -m unittest discover -s tools/media/tests -p 'test_audiobook_drops.py' prints the table
that .claude/prompts/sections/library.md quotes."""
import json
import os
import re
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

import media_common as mc  # noqa: E402
import audiobook_organizer  # noqa: E402
import inbox  # noqa: E402
from test_media import Base  # noqa: E402

HOUR = 3600
BOOK = {"genre": "Audiobook"}


def parts(*names, tags=None, each=HOUR):
    return [(n, dict(tags or {}), each) for n in names]


# Each drop: the files on the Desktop (path, tags, seconds), what is dropped, what is right, and what
# Library makes of it today. A book reads "Author/Title/Title.m4b <- its parts, in order".
DROPS = [
    {
        "name": "Tagged parts in an Author - Title folder",
        "files": parts("Frank Herbert - Dune/01.mp3", "Frank Herbert - Dune/02.mp3", "Frank Herbert - Dune/03.mp3",
                       tags={**BOOK, "artist": "Frank Herbert", "album": "Dune (Unabridged)"}),
        "drop": ["Frank Herbert - Dune"],
        "want": ["Frank Herbert/Dune/Dune.m4b <- 01, 02, 03"],
        "today": ["Frank Herbert/Dune/Dune.m4b <- 01, 02, 03"],
    },
    {
        "name": "Release group and codec tags in the folder name, no tags",
        "files": parts(*["Andy.Weir.-.Project.Hail.Mary.2021.Unabridged.MP3.64kbps-GRP/Project.Hail.Mary.Part.0%d.mp3" % i
                         for i in (1, 2, 3)]),
        "drop": ["Andy.Weir.-.Project.Hail.Mary.2021.Unabridged.MP3.64kbps-GRP"],
        "want": ["Andy Weir/Project Hail Mary/Project Hail Mary.m4b <- "
                 "Project.Hail.Mary.Part.01, Project.Hail.Mary.Part.02, Project.Hail.Mary.Part.03"],
        "today": ["Desktop/Andy.Weir.-.Project.Hail.Mary.2021...-GRP/Andy.Weir.-.Project.Hail.Mary.2021...-GRP.m4b <- "
                  "Project.Hail.Mary.Part.01, Project.Hail.Mary.Part.02, Project.Hail.Mary.Part.03"],
    },
    {
        "name": "CD1 and CD2 folders",
        "files": parts("Ursula K. Le Guin - A Wizard of Earthsea/CD1/01.mp3", "Ursula K. Le Guin - A Wizard of Earthsea/CD1/02.mp3",
                       "Ursula K. Le Guin - A Wizard of Earthsea/CD2/01.mp3", "Ursula K. Le Guin - A Wizard of Earthsea/CD2/02.mp3",
                       tags={**BOOK, "artist": "Ursula K. Le Guin", "album": "A Wizard of Earthsea"}),
        "drop": ["Ursula K. Le Guin - A Wizard of Earthsea"],
        "want": ["Ursula K. Le Guin/A Wizard of Earthsea/A Wizard of Earthsea.m4b <- CD1/01, CD1/02, CD2/01, CD2/02"],
        "today": ["Ursula K. Le Guin/A Wizard of Earthsea/A Wizard of Earthsea.m4b <- CD1/01, CD1/02, CD2/01, CD2/02"],
    },
    {
        "name": "(1 of 3) parts, codec tags in the album tag, no genre",
        "files": parts("The Hobbit/The Hobbit (1 of 3).mp3", "The Hobbit/The Hobbit (2 of 3).mp3",
                       "The Hobbit/The Hobbit (3 of 3).mp3",
                       tags={"artist": "J.R.R. Tolkien", "album": "The Hobbit [MP3 64kbps]"}, each=3 * HOUR),
        "drop": ["The Hobbit"],
        "want": ["J.R.R. Tolkien/The Hobbit/The Hobbit.m4b <- The Hobbit (1 of 3), The Hobbit (2 of 3), The Hobbit (3 of 3)"],
        "today": ["J.R.R. Tolkien/The Hobbit/The Hobbit.m4b <- The Hobbit (1 of 3), The Hobbit (2 of 3), The Hobbit (3 of 3)"],
    },
    {
        "name": "Part N folders, no tags",
        "files": parts("Neil Gaiman - American Gods/Part 1/a.mp3", "Neil Gaiman - American Gods/Part 2/b.mp3",
                       "Neil Gaiman - American Gods/Part 3/c.mp3", each=2 * HOUR),
        "drop": ["Neil Gaiman - American Gods"],
        "want": ["Neil Gaiman/American Gods/American Gods.m4b <- Part 1/a, Part 2/b, Part 3/c"],
        "today": ["Neil Gaiman/American Gods/American Gods.m4b <- Part 1/a, Part 2/b, Part 3/c"],
    },
    {
        "name": "Part 10 after Part 9",
        "files": parts(*["Robert Galbraith - Troubled Blood/Troubled Blood - Part %d.mp3" % i for i in range(1, 11)],
                       tags={**BOOK, "artist": "Robert Galbraith", "album": "Troubled Blood"}),
        "drop": ["Robert Galbraith - Troubled Blood"],
        "want": ["Robert Galbraith/Troubled Blood/Troubled Blood.m4b <- " +
                 ", ".join("Troubled Blood - Part %d" % i for i in range(1, 11))],
        "today": ["Robert Galbraith/Troubled Blood/Troubled Blood.m4b <- " +
                  ", ".join("Troubled Blood - Part %d" % i for i in range(1, 11))],
    },
    {
        "name": "Chapters numbered in words",
        "files": parts("Jane Austen - Pride and Prejudice/Chapter One.mp3", "Jane Austen - Pride and Prejudice/Chapter Two.mp3",
                       "Jane Austen - Pride and Prejudice/Chapter Three.mp3",
                       tags={**BOOK, "artist": "Jane Austen", "album": "Pride and Prejudice"}),
        "drop": ["Jane Austen - Pride and Prejudice"],
        "want": ["Jane Austen/Pride and Prejudice/Pride and Prejudice.m4b <- Chapter One, Chapter Two, Chapter Three"],
        "today": ["Jane Austen/Pride and Prejudice/Pride and Prejudice.m4b <- Chapter One, Chapter Three, Chapter Two"],
    },
    {
        "name": "The narrator beside the author in the artist tag",
        "files": parts("Dune Messiah/01.mp3", "Dune Messiah/02.mp3",
                       tags={**BOOK, "artist": "Frank Herbert, Scott Brick", "album": "Dune Messiah"}),
        "drop": ["Dune Messiah"],
        "want": ["Frank Herbert/Dune Messiah/Dune Messiah.m4b <- 01, 02"],
        "today": ["Frank Herbert, Scott Brick/Dune Messiah/Dune Messiah.m4b <- 01, 02"],
    },
    {
        "name": "Bad tags: Unknown Artist, album Audiobook",
        "files": parts("Agatha Christie - Murder on the Orient Express/01.mp3",
                       "Agatha Christie - Murder on the Orient Express/02.mp3",
                       tags={**BOOK, "artist": "Unknown Artist", "album": "Audiobook"}),
        "drop": ["Agatha Christie - Murder on the Orient Express"],
        "want": ["Agatha Christie/Murder on the Orient Express/Murder on the Orient Express.m4b <- 01, 02"],
        "today": ["Unknown Artist/Agatha Christie - Murder on the Orient Express/"
                  "Agatha Christie - Murder on the Orient Express.m4b <- 01, 02"],
    },
    {
        "name": "Year and narrator in the album tag",
        "files": parts("Ken Follett - The Pillars of the Earth/01.mp3", "Ken Follett - The Pillars of the Earth/02.mp3",
                       tags={**BOOK, "artist": "Ken Follett", "album": "The Pillars of the Earth (1989) [Narrated by John Lee]"}),
        "drop": ["Ken Follett - The Pillars of the Earth"],
        "want": ["Ken Follett/The Pillars of the Earth/The Pillars of the Earth.m4b <- 01, 02"],
        "today": ["Ken Follett/The Pillars of the Earth (1989) [Narrated by John Lee]/"
                  "The Pillars of the Earth (1989) [Narrated by John Lee].m4b <- 01, 02"],
    },
    {
        "name": "One .m4b named by a release group, no tags",
        "files": [("Stephen.King.-.The.Shining.2013.M4B.128k-GRP.m4b", {}, 16 * HOUR)],
        "drop": ["Stephen.King.-.The.Shining.2013.M4B.128k-GRP.m4b"],
        "want": ["Stephen King/The Shining/The Shining.m4b <- itself"],
        "today": ["home/Stephen.King.-.The.Shining.2013.M4B.128k-GRP/Stephen.King.-.The.Shining.2013.M4B.128k-GRP.m4b <- itself"],
    },
    {
        "name": "Loose parts from one folder, each file dropped",
        "files": parts("Audio/Circe - Part 1.mp3", "Audio/Circe - Part 2.mp3", "Audio/Circe - Part 3.mp3",
                       tags={**BOOK, "artist": "Madeline Miller", "album": "Circe"}),
        "drop": ["Audio/Circe - Part 1.mp3", "Audio/Circe - Part 2.mp3", "Audio/Circe - Part 3.mp3"],
        "want": ["Madeline Miller/Circe/Circe.m4b <- Circe - Part 1, Circe - Part 2, Circe - Part 3"],
        "today": ["Madeline Miller/Circe/Circe (2).m4b <- Circe - Part 2",
                  "Madeline Miller/Circe/Circe (3).m4b <- Circe - Part 3",
                  "Madeline Miller/Circe/Circe.m4b <- Circe - Part 1"],
    },
    {
        "name": "Loose parts from different folders",
        "files": [("From phone/Circe - Part 1.mp3", {**BOOK, "artist": "Madeline Miller", "album": "Circe"}, HOUR),
                  ("Old laptop/Circe - Part 2.mp3", {**BOOK, "artist": "Madeline Miller", "album": "Circe"}, HOUR),
                  ("USB stick/Circe - Part 3.mp3", {**BOOK, "artist": "Madeline Miller", "album": "Circe"}, HOUR)],
        "drop": ["From phone/Circe - Part 1.mp3", "Old laptop/Circe - Part 2.mp3", "USB stick/Circe - Part 3.mp3"],
        "want": ["Madeline Miller/Circe/Circe.m4b <- Circe - Part 1, Circe - Part 2, Circe - Part 3"],
        "today": ["Madeline Miller/Circe/Circe (2).m4b <- Circe - Part 2",
                  "Madeline Miller/Circe/Circe (3).m4b <- Circe - Part 3",
                  "Madeline Miller/Circe/Circe.m4b <- Circe - Part 1"],
    },
    {
        "name": "Two parts dropped from a folder that also holds a song",
        "files": parts("Mixed/Educated - Part 1.mp3", "Mixed/Educated - Part 2.mp3",
                       tags={**BOOK, "artist": "Tara Westover", "album": "Educated"}) +
                 [("Mixed/Song.mp3", {"genre": "Rock", "artist": "A Band", "album": "An Album"}, 200)],
        "drop": ["Mixed/Educated - Part 1.mp3", "Mixed/Educated - Part 2.mp3"],
        "want": ["Tara Westover/Educated/Educated.m4b <- Educated - Part 1, Educated - Part 2"],
        "today": ["Tara Westover/Educated/Educated (2).m4b <- Educated - Part 2",
                  "Tara Westover/Educated/Educated.m4b <- Educated - Part 1"],
    },
    {
        "name": "One part dropped straight from the Desktop",
        "files": [("Sapiens (Unabridged) - Part 1.mp3", {"artist": "Yuval Noah Harari", "album": "Sapiens"}, HOUR),
                  ("Holiday/Beach.mp3", {"genre": "Pop", "artist": "A Band", "album": "Summer"}, 200),
                  ("photo.jpg", {}, 0), ("notes.txt", {}, 0)],
        "drop": ["Sapiens (Unabridged) - Part 1.mp3"],
        "want": ["Yuval Noah Harari/Sapiens/Sapiens.m4b <- Sapiens (Unabridged) - Part 1"],
        "today": ["Yuval Noah Harari/Sapiens/Sapiens.m4b <- Sapiens (Unabridged) - Part 1"],
    },
    {
        "name": "Short untagged parts with no hint they are a book",
        "files": parts("Dark Matter/01.mp3", "Dark Matter/02.mp3", "Dark Matter/03.mp3", each=600),
        "drop": ["Dark Matter"],
        # Unsure goes to Needs a look, never guessed (Decided, Dec 3).
        "want": ["needs a look: Dark Matter"],
        "today": ["left, no audiobook found: Dark Matter"],
    },
]

# A library already on the drive, as audiobook_organizer.py scan and run see it: each book it finds,
# and the files it would merge into one.
LIBRARY = {
    "files": parts("Ursula K. Le Guin/The Farthest Shore/CD1/01.mp3", "Ursula K. Le Guin/The Farthest Shore/CD2/01.mp3",
                   "Ursula K. Le Guin/The Tombs of Atuan/CD 01/01.mp3", "Ursula K. Le Guin/The Tombs of Atuan/CD 02/01.mp3",
                   "Neil Gaiman/Stardust/Part 1/01.mp3", "Neil Gaiman/Stardust/Part 2/01.mp3",
                   "Robin Hobb/Assassin's Apprentice/Disc 1 of 2/01.mp3", "Robin Hobb/Assassin's Apprentice/Disc 2 of 2/01.mp3",
                   "Frank Herbert/Dune - CD1/01.mp3", "Frank Herbert/Dune - CD2/01.mp3",
                   "Frank Herbert/Children of Dune/01.mp3", "Frank Herbert/Children of Dune/02.mp3",
                   "Frank Herbert/Children of Dune/Bonus/Interview.mp3",
                   "Frank Herbert/Heretics of Dune/Heretics of Dune.m4b"),
    "want": ["Frank Herbert/Children of Dune: 2 parts, to merge",
             "Frank Herbert/Children of Dune/Bonus: 1 part, whole",
             "Frank Herbert/Dune: 2 parts, to merge",
             "Frank Herbert/Heretics of Dune: 1 part, whole",
             "Neil Gaiman/Stardust: 2 parts, to merge",
             "Robin Hobb/Assassin's Apprentice: 2 parts, to merge",
             "Ursula K. Le Guin/The Farthest Shore: 2 parts, to merge",
             "Ursula K. Le Guin/The Tombs of Atuan: 2 parts, to merge"],
    "today": ["Frank Herbert/Children of Dune: 2 parts, to merge",
              "Frank Herbert/Children of Dune/Bonus: 1 part, whole",
              "Frank Herbert/Dune - CD1: 1 part, whole",
              "Frank Herbert/Dune - CD2: 1 part, whole",
              "Frank Herbert/Heretics of Dune: 1 part, whole",
              "Neil Gaiman/Stardust: 2 parts, to merge",
              "Robin Hobb/Assassin's Apprentice/Disc 1 of 2: 1 part, whole",
              "Robin Hobb/Assassin's Apprentice/Disc 2 of 2: 1 part, whole",
              "Ursula K. Le Guin/The Farthest Shore: 2 parts, to merge",
              "Ursula K. Le Guin/The Tombs of Atuan: 2 parts, to merge"],
}

# The inbox's sweep of Downloads, holding one loose part, an album and a readme.
SWEEP = {
    "want": ["Michelle Obama/Becoming/Becoming.m4b <- Becoming (Unabridged) - Part 1",
             "trashed: Downloads/Becoming (Unabridged) - Part 1.mp3"],
    "today": ["Michelle Obama/Becoming/Becoming.m4b <- Becoming (Unabridged) - Part 1",
              "trashed: Downloads/Becoming (Unabridged) - Part 1.mp3"],
}

# What a merge of Children of Dune takes in: its Bonus folder's interview becomes its last chapter.
CHILDREN_MERGE = {"want": ["01", "02"], "today": ["01", "02", "Bonus/Interview"]}


class AudiobookDrops(Base):
    """The drops above, each in its own temporary home, through the real inbox and engine."""

    def setUp(self):
        super().setUp()
        self.facts = {}  # path -> (tags, seconds)
        self.handed = []
        self.desk = self.home / "Desktop"  # a Mac's ~/Desktop: its parent is named for the account

        def probe(p):
            p = Path(p)
            if p.name == "book.m4b":  # what the merge made: as long as its parts
                made = json.loads(p.read_text())
                return {"streams": [{"codec_type": "audio", "codec_name": "aac"}], "chapters": [{}] * len(made["parts"]),
                        "format": {"duration": str(made["seconds"]), "size": "1000", "tags": {}}}
            tags, seconds = self.facts[str(p)]
            return {"streams": [{"codec_type": "audio", "codec_name": "mp3", "bit_rate": "64000"}], "chapters": [],
                    "format": {"duration": str(seconds), "size": "1000", "tags": tags}}

        def run(cmd, **kw):
            if "-frames:v" in cmd:  # no cover in these parts
                return mock.Mock(returncode=1, stdout="", stderr="")
            listing = Path(cmd[cmd.index("-i") + 1])
            files = [re.sub(r"'\\''", "'", m) for m in re.findall(r"(?m)^file '(.*)'$", listing.read_text(encoding="utf-8"))]
            Path(cmd[-1]).write_text(json.dumps({"parts": files, "seconds": sum(self.facts[f][1] for f in files)}))
            return mock.Mock(returncode=0, stdout="", stderr="")

        mock.patch.object(mc, "ffprobe", side_effect=probe).start()
        mock.patch.object(mc, "run", side_effect=run).start()
        mock.patch.object(mc, "which", side_effect=lambda n, s=None: "/usr/bin/ffmpeg" if n == "ffmpeg" else None).start()

        def engine(kind, paths, apply, extra=()):
            # The inbox runs the engine in its own process; here in this one, so the stand-ins above hold.
            if kind != "audiobooks":  # another engine: what it was given, and nothing done
                self.handed.append("%s engine given: %s" % (kind, ", ".join(Path(p).name for p in paths)))
                return True, {"filed": []}
            audiobook_organizer.Audiobooks().file(paths, apply=apply)
            res = self.results()[-1]
            return res.get("ok", True), res
        mock.patch.object(inbox, "engine", side_effect=engine).start()

    def lay_out(self, root, files):
        for rel, tags, seconds in files:
            p = root / rel
            self.touch(p)
            self.facts[str(p)] = (tags, seconds)

    def books(self, lib):
        out = []
        for f in sorted(lib.rglob("*.m4b"), key=lambda p: p.relative_to(lib).as_posix()):
            text = f.read_text()
            if text.startswith("{"):
                made = [Path(p) for p in json.loads(text)["parts"]]
                base = os.path.commonpath([str(p.parent) for p in made]) if len(made) > 1 else str(made[0].parent)
                names = ", ".join(Path(os.path.relpath(str(p), base)).with_suffix("").as_posix() for p in made)
            else:
                names = "itself"
            out.append("%s <- %s" % (f.relative_to(lib).as_posix(), names))
        return out

    def drop(self, case):
        self.lay_out(self.desk, case["files"])
        dropped = [self.desk / d for d in case["drop"]]
        before = {str(p) for d in dropped for p in ([d] + (list(d.rglob("*")) if d.is_dir() else []))}
        try:
            inbox.organize("audiobooks", [str(d) for d in dropped], apply=True)
        except SystemExit:
            pass
        res = self.results()[-1]
        self.assertEqual(res["action"], "organize")
        got = self.books(self.lib["audiobooks"])
        got += ["left, no audiobook found: %s" % Path(x).name for x in res["nothing"]]
        got += ["failed: %s" % Path(x).name for x in res["failed"]]
        # What went to the Trash that the person never dropped: a folder they dropped a file from, or a file beside it.
        got += sorted("trashed though not dropped: %s" % Path(t).name for t in self.trashed if t not in before)
        return got

    def test_each_drop(self):
        rows = []
        for case in DROPS:
            with self.subTest(case["name"]):
                self.tearDown()
                self.setUp()
                got = self.drop(case)
                rows.append((case, got))
                self.assertEqual(got, case["today"], "%s: Library's result changed. If it is now right, set today to want"
                                 % case["name"])
        if os.environ.get("AUDIT"):
            report(rows)

    def test_a_library_run(self):
        lib = self.lib["audiobooks"]
        self.lay_out(lib, LIBRARY["files"])
        got = []
        for folder, files in sorted(audiobook_organizer.book_parts(lib).items(), key=lambda kv: kv[0].relative_to(lib).as_posix()):
            n = len(files)
            got.append("%s: %d part%s, %s" % (folder.relative_to(lib).as_posix(), n, "" if n == 1 else "s",
                                              "to merge" if audiobook_organizer.is_split(files) else "whole"))
        self.assertEqual(got, LIBRARY["today"])
        merged = [p.relative_to(lib / "Frank Herbert" / "Children of Dune").with_suffix("").as_posix()
                  for p in audiobook_organizer.parts_of(lib / "Frank Herbert" / "Children of Dune")]
        self.assertEqual(merged, CHILDREN_MERGE["today"])
        if os.environ.get("AUDIT"):
            wrong = [w for w in LIBRARY["want"] if w not in got]
            sys.stderr.write("\nLibrary run: %d books found, %d right of %d wanted; %s\n" % (
                len(got), len(LIBRARY["want"]) - len(wrong), len(LIBRARY["want"]),
                "; ".join("missing %s" % w for w in wrong)))

    def test_a_loose_part_swept_from_downloads(self):
        # No one drops anything: the inbox's own sweep (every few minutes) finds one loose part in Downloads, beside
        # an album still downloading and a readme.
        downloads = self.tmp / "Downloads"
        self.lay_out(downloads, [("Becoming (Unabridged) - Part 1.mp3", {"artist": "Michelle Obama", "album": "Becoming"}, HOUR),
                                 ("An Album/01 Song.mp3", {"genre": "Rock", "artist": "A Band", "album": "An Album"}, 200),
                                 ("readme.txt", {}, 0)])
        for name in ("Becoming (Unabridged) - Part 1.mp3", "readme.txt"):
            os.utime(str(downloads / name), (1, 1))  # long settled; An Album is still arriving
        got = []
        try:
            inbox.sweep(apply=True)
        except OSError as e:
            got.append("the sweep stopped: %s" % type(e).__name__)
        got = self.books(self.lib["audiobooks"]) + self.handed + got
        got += sorted("trashed: %s" % Path(t).relative_to(self.tmp).as_posix() for t in self.trashed)
        self.assertEqual(got, SWEEP["today"])
        if os.environ.get("AUDIT"):
            sys.stderr.write("\nSweep of one loose part: %s\n" % "; ".join(got))

    def test_the_known_gaps_are_the_cases_that_differ(self):
        # The list library.md quotes: kept in step with the cases above.
        gaps = [c["name"] for c in DROPS if c["want"] != c["today"]]
        self.assertEqual(len(gaps), 10, gaps)
        self.assertNotEqual(LIBRARY["want"], LIBRARY["today"])
        self.assertNotEqual(CHILDREN_MERGE["want"], CHILDREN_MERGE["today"])
        self.assertEqual(SWEEP["want"], SWEEP["today"])

    def test_nothing_beside_a_drop_is_touched(self):
        # Before Dec 4's fix, one loose part merged every audio file in its folder (a song, a download still
        # arriving) into the book, sent them to the Trash, then the folder itself: the Desktop, Downloads. Each drop
        # now touches only what was dropped; a case that sends anything else to the Trash fails here.
        for case in DROPS:
            with self.subTest(case["name"]):
                self.assertFalse([x for x in case["today"] if x.startswith("trashed though not dropped")], case["name"])
                self.tearDown()
                self.setUp()
                got = self.drop(case)
                self.assertFalse([x for x in got if x.startswith("trashed though not dropped")], got)


def report(rows):
    right = sum(1 for c, _ in rows if c["want"] == c["today"])
    w = sys.stderr.write
    w("\n| Drop | Right | Library today |\n|---|---|---|\n")
    for c, got in rows:
        w("| %s | %s | %s |\n" % (c["name"], "yes" if c["want"] == c["today"] else "no", "<br>".join(got)))
    w("\n%d of %d drops right, %d wrong\n" % (right, len(rows), len(rows) - right))


if __name__ == "__main__":
    unittest.main()
