"""The owner's own decisions, kept out of the code. `load()` reads a rules file (JSON); with none,
the rules are empty and only the generic steps run."""
import dataclasses
import json
import os


@dataclasses.dataclass
class Rules:
    # artist key -> playlist: songs of this artist all belong there, whatever their tags say
    genre_artist: dict = dataclasses.field(default_factory=dict)
    # artist names whose official spelling a majority vote gets wrong
    official_artist: frozenset = frozenset()
    # playlists a song stays in: chosen by what the song is, not who sang it
    sticky: frozenset = frozenset({"Holiday", "Comedy", "Soundtrack"})


def load(path=None):
    """Rules from `path`, else ~/MusicFix/rules.json, else the rules.json beside this file, else none."""
    for p in (path, os.path.join(os.path.expanduser("~"), "MusicFix", "rules.json"),
              os.path.join(os.path.dirname(os.path.abspath(__file__)), "rules.json")):
        if p and os.path.isfile(p):
            with open(p, encoding="utf-8") as f:
                d = json.load(f)
            r = Rules()
            r.genre_artist = dict(d.get("genre_artist", {}))
            r.official_artist = frozenset(d.get("official_artist", ()))
            if "sticky" in d:
                r.sticky = frozenset(d["sticky"])
            return r
    return Rules()
