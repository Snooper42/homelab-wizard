#!/usr/bin/env python3
"""Comics and manga: matched against Comic Vine, and where each would be filed.

  python3 comics_organizer.py status    where things stand (--json for an app)
  python3 comics_organizer.py scan      match each .cbz and .cbr against Comic Vine; changes nothing on disk

Comics are filed as Series (Year)/Series #001.cbz; manga (a folder named Manga, or ComicInfo.xml's
Manga) as Series/Series v01.cbz. What can't be matched for sure waits under Needs a look, with why
(comics_match.py). The Comic Vine key is COMICVINE_API_KEY, from the environment."""
import json
import os

import media_common as mc

ui = mc.ui


def status(as_json):
    import comics_match
    st = mc.load_state(comics_match.STATE, {"plan": {}, "needs": {}})
    lib = mc.cfg("comics", "library")
    plan = st.get("plan") or {}
    info = {"library": lib, "matched": len(plan), "waiting": len(st.get("needs") or {}),
            "to_move": sum(1 for rel, p in plan.items() if os.path.splitext(rel)[0] + ".cbz" != p["to"]),
            "key": bool(mc.secret("COMICVINE_API_KEY")), "scanned": st.get("scanned")}
    if as_json or ui.events:
        print(json.dumps(info))
        return
    ui.title("Comics", "status")
    ui.kv("Library", lib or "not set")
    ui.kv("Matched", mc.fmt_n(info["matched"]))
    ui.kv("To file", mc.fmt_n(info["to_move"]))
    ui.kv("Needs a look", mc.fmt_n(info["waiting"]))
    ui.kv("Comic Vine key", "set" if info["key"] else "not set")


def main():
    ap = mc.base_parser("comics_organizer.py", __doc__, ["status", "scan"])
    args = ap.parse_args()
    if args.action == "status":
        mc.load_settings(args.config, events=args.events)
        if args.library:
            mc.mo.config.CFG.setdefault("comics", {})["library"] = args.library
        return status(args.json)
    mc.begin(args, "comics", "comics %s" % args.action)
    import comics_match
    return comics_match.scan()


if __name__ == "__main__":
    os.environ.setdefault("PYTHONIOENCODING", "utf-8")
    mc.run_main(main)
