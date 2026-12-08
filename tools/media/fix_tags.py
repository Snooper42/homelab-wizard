"""Reading and writing music tags (mutagen). The planners in fix_plan.py only ever see this module's
functions through a `tags` argument, so tests hand them an in-memory stand-in instead."""
import re

TAG_FIELDS = ("artist", "albumartist", "album", "genre", "date")


# "releasedate" is the ID3 TDRL frame. Navidrome reads an .m4a's date as a release date but an .mp3's
# only as a recording date, so a folder that mixes the two shows as two albums until the mp3s carry it too.
def get_release(path):
    import mutagen
    f = mutagen.File(path)
    fr = f.tags.get("TDRL") if f is not None and f.tags is not None and hasattr(f.tags, "getall") else None
    return [str(t) for t in fr.text] if fr else []


def set_release(path, values):
    import mutagen
    from mutagen.id3 import TDRL
    f = mutagen.File(path)
    if f is None or f.tags is None:
        raise RuntimeError("cannot open " + path)
    f.tags.delall("TDRL")
    if values:
        f.tags.add(TDRL(encoding=3, text=list(values)))
    f.save()


def get_compilation(path):
    import mutagen
    f = mutagen.File(path)
    if f is None or f.tags is None:
        return []
    if hasattr(f.tags, "getall"):  # ID3
        return [str(t) for fr in f.tags.getall("TCMP") for t in fr.text]
    if "cpil" in f.tags:  # MP4
        v = f.tags["cpil"]  # mutagen gives a plain True/False here, older versions a list
        v = v[0] if isinstance(v, (list, tuple)) and v else v
        return ["1"] if v else []
    return [str(v) for v in f.tags.get("compilation", [])]


def set_compilation(path, values):
    import mutagen
    from mutagen.id3 import TCMP
    f = mutagen.File(path)
    if f is None or f.tags is None:
        raise RuntimeError("cannot open " + path)
    on = bool(values) and str(values[0]) not in ("", "0")
    if hasattr(f.tags, "getall"):
        f.tags.delall("TCMP")
        if on:
            f.tags.add(TCMP(encoding=3, text=["1"]))
    elif "cpil" in f.tags or f.__class__.__name__ == "MP4":
        f.tags["cpil"] = on
    else:
        if on:
            f.tags["compilation"] = ["1"]
        elif "compilation" in f.tags:
            del f.tags["compilation"]
    f.save()


RAW_FIELDS = ("releasedate", "compilation")


def write_tags(path, changes):
    import mutagen
    release = changes.get("releasedate")
    easy = {k: v for k, v in changes.items() if k not in RAW_FIELDS}
    if easy:
        f = mutagen.File(path, easy=True)
        if f is None:
            raise RuntimeError("cannot open " + path)
        for k, v in easy.items():
            f[k] = [v]
        f.save()
    if release:
        set_release(path, [release])
    if changes.get("compilation"):
        set_compilation(path, [changes["compilation"]])


def read_fields(path, fields):
    import mutagen
    f = mutagen.File(path, easy=True)
    out = {k: (list(f.tags.get(k, [])) if f and f.tags else []) for k in fields if k not in RAW_FIELDS}
    if "releasedate" in fields:
        out["releasedate"] = get_release(path)
    if "compilation" in fields:
        out["compilation"] = get_compilation(path)
    return out



def embedded_art(path):
    """The picture inside a song (bytes), or None."""
    import mutagen
    try:
        f = mutagen.File(path)
    except Exception:
        return None
    if f is None:
        return None
    tags = f.tags
    if tags is not None and hasattr(tags, "getall"):  # ID3
        pics = tags.getall("APIC")
        return pics[0].data if pics else None
    if tags is not None and "covr" in tags and tags["covr"]:  # MP4
        return bytes(tags["covr"][0])
    pics = getattr(f, "pictures", None)  # FLAC
    return pics[0].data if pics else None



SKIP_FRAMES = re.compile(r"(?i)^(APIC|covr|USLT|\xa9lyr|GEOB|PRIV|COMM|SYLT|PCNT|POPM|WXXX|TXXX:(?:ENCODER|ENCODING|SOFTWARE))")


def dump_tags(path):
    """Every tag that could make Navidrome see a different album, as {name: short text}."""
    import mutagen
    out = {}
    try:
        f = mutagen.File(path)
    except Exception as e:
        return {"(unreadable)": str(e)[:60]}
    if f is None or not f.tags:
        return out
    for k, v in f.tags.items():
        if SKIP_FRAMES.match(str(k)):
            continue
        v = getattr(v, "text", v)
        if not isinstance(v, (list, tuple)):
            v = [v]
        parts = []
        for x in v:
            x = x.decode("utf-8", "ignore") if isinstance(x, bytes) else str(x)
            parts.append(x[:80])
        out[str(k)] = " | ".join(parts)
    return out
