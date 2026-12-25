#!/usr/bin/env python3
"""The app logos the computer's pages and the web page draw (web/dist/applogos).

Each is remade from its source, homarr-labs/dashboard-icons (Apache 2.0),
the SVG where the set has one, else its PNG, as a 512 px square: the logo's
drawing fills 80% of it, edge to edge, centred, on its own background colour
(white for a logo on nothing). So every app's mark looks the same size and is
sharp at the largest it's drawn on a Retina screen. Their ids go in
web/src/status/appLogos.ts, so a page asks only for the ones that are there.

    pip install cairosvg pillow
    python3 web/logos.py            # every app in appLogos.ts, and docker-socket-proxy
    python3 web/logos.py vaultwarden
    python3 web/logos.py --sizes    # only the smaller copies, from the 512 px ones already made

The iPhone app's set (apple-client/, on hold) is made by its own scripts and
stays as it is. web/logos_test.go measures each logo made here.
"""
import io
import pathlib
import re
import sys
import urllib.request

from PIL import Image

ROOT = pathlib.Path(__file__).resolve().parents[1]
OUT = ROOT / "web" / "dist" / "applogos"
IDS = ROOT / "web" / "src" / "status" / "appLogos.ts"
ICON = ROOT / "apple-client" / "scripts" / "make-app-icon.py"  # the app's own mark, read, never changed
SOURCE = "https://raw.githubusercontent.com/homarr-labs/dashboard-icons/main/{kind}/{name}.{kind}"

SIZE = 512
# Smaller copies beside each, in applogos/<size>/, for the page to pick by how big it draws the mark (AppMark's
# srcset): a 512 px logo is a megabyte of memory once the page decodes it, and All apps shows every one at 64 pt.
SMALLER = (96, 192)
FILL = 0.80  # of the square, the drawing's longer side
# A pixel is the drawing when it differs from the background by more than this (out of 255), as the test measures.
EDGE = 24

# App ids the logo set names differently, best first (as apple-client/scripts/fetch-app-logos.py's).
ALIASES = {
    "immich-server": ["immich"],
    "jellyfin-container": ["jellyfin"],
    "moneymatter-frontend": ["moneymatter"],
    "firefly-iii": ["firefly-iii", "firefly"],
    "firefly-iii-importer": ["firefly-iii", "firefly"],
    "beszel-agent": ["beszel"],
    "cloudflared": ["cloudflared", "cloudflare-zero-trust", "cloudflare"],
    "paperless": ["paperless-ngx", "paperless"],
    "paperless-ai": ["paperless-ai", "paperless-ngx"],
    "changedetection": ["changedetection", "changedetection-io"],
    "tandoor": ["tandoor-recipes", "tandoor"],
    "seerr": ["seerr", "jellyseerr", "overseerr"],
    "actual-budget": ["actual-budget", "actual"],
    "calibre-web": ["calibre-web", "calibre"],
    "tailnet-dns": ["adguard-home"],
    # The set has no Decypharr mark; it streams from TorBox, the name the household knows.
    "decypharr": ["decypharr", "torbox"],
    # Nor a DroppedNeedle mark: the set's own for music, which is what it brings.
    "droppedneedle": ["droppedneedle", "music"],
    "readmeabook": ["read-me-a-book"],
    # Forks the set has no mark for: each project's own.
    "seerrng": ["https://raw.githubusercontent.com/snapetech-org/seerrng/main/public/android-chrome-512x512.png"],
    "chaptarrng": ["https://raw.githubusercontent.com/snapetech-org/chaptarrng/main/Logo/1024.png"],
    "romarrng": ["https://raw.githubusercontent.com/snapetech-org/romarrng/main/docs/img/brand/romarr-icon-512.png"],
    # The proxy that keeps Docker's socket from the apps: Docker's own.
    "docker-socket-proxy": ["docker-engine", "docker"],
}


def fetch(url):
    try:
        with urllib.request.urlopen(url, timeout=30) as r:
            return r.read(8 << 20)
    except Exception:
        return None


def render(name):
    """The set's logo called name, RGBA, or None: its SVG drawn at 1024 px where it is the same picture as its PNG
    (some SVGs are another version of the logo, or coloured by a page's CSS), else its PNG (512 px). A whole address
    is a project's own PNG."""
    if name.startswith("https://"):
        png = fetch(name)
        return Image.open(io.BytesIO(png)).convert("RGBA") if png else None
    png = fetch(SOURCE.format(kind="png", name=name))
    png = Image.open(io.BytesIO(png)).convert("RGBA") if png else None
    svg = fetch(SOURCE.format(kind="svg", name=name))
    if svg and b"var(" not in svg:
        import cairosvg

        try:
            drawn = Image.open(io.BytesIO(cairosvg.svg2png(bytestring=svg, output_width=1024))).convert("RGBA")
        except Exception:
            drawn = None
        if drawn is not None and (png is None or alike(drawn, png)):
            return drawn
    return png


def thumb(image):
    """The logo's drawing on white at 24 px, to compare two versions of it."""
    bg = background(image)
    flat, box = drawing(image, bg)
    if box is None:
        return None
    return flat.crop(box).resize((24, 24), Image.BILINEAR)


def alike(a, b):
    ta, tb = thumb(a), thumb(b)
    if ta is None or tb is None:
        return False
    pa, pb = ta.tobytes(), tb.tobytes()
    return sum(abs(x - y) for x, y in zip(pa, pb)) / len(pa) < 24


def too_light(image):
    """White on nothing: made for dark backgrounds, it would vanish on white."""
    small = image.resize((64, 64))
    seen = [small.getpixel((x, y)) for x in range(64) for y in range(64) if small.getpixel((x, y))[3] > 128]
    return bool(seen) and sum(1 for r, g, b, _ in seen if min(r, g, b) > 225) / len(seen) > 0.97


def source(app):
    for name in ALIASES.get(app, [app]):
        image = render(name)
        if image is None:
            continue
        if too_light(image):
            darker = render(name + "-dark")
            if darker is not None:
                return name + "-dark", darker
        return name, image
    return None, None


def background(image):
    """A logo that is a square tile of its own (opaque corners) keeps its colour; any other is on white."""
    w, h = image.size
    corners = [image.getpixel((x, y)) for x in (1, w - 2) for y in (1, h - 2)]
    if abs(w - h) <= max(w, h) * 0.04 and min(c[3] for c in corners) > 250:
        return tuple(sorted(corners)[1][:3])
    return (255, 255, 255)


def drawing(image, bg):
    """The box of the pixels that differ from bg once the logo is on it."""
    flat = Image.new("RGBA", image.size, bg + (255,))
    flat.alpha_composite(image)
    flat = flat.convert("RGB")
    # A faint haze around the drawing (an off-white square behind uptime-kuma's) is the background.
    near = Image.merge("RGB", [ch.point(lambda v, b=b: 255 if abs(v - b) <= 10 else 0) for ch, b in zip(flat.split(), bg)]).convert("L").point(lambda v: 255 if v == 255 else 0)
    flat.paste(Image.new("RGB", flat.size, bg), mask=near)
    mask = Image.eval(Image.merge("RGB", [ch.point(lambda v, b=b: 255 if abs(v - b) > EDGE else 0) for ch, b in zip(flat.split(), bg)]).convert("L"), lambda v: 255 if v else 0)
    return flat, mask.getbbox()


def remaster(image):
    bg = background(image)
    flat, box = drawing(image, bg)
    if box is None:
        raise ValueError("nothing drawn")
    art = flat.crop(box)
    side = round(SIZE * FILL)
    scale = side / max(art.width, art.height)
    art = art.resize((max(1, round(art.width * scale)), max(1, round(art.height * scale))), Image.LANCZOS)
    out = Image.new("RGB", (SIZE, SIZE), bg)
    out.paste(art, ((SIZE - art.width) // 2, (SIZE - art.height) // 2))
    return out


def own_mark():
    """The phone companion's: the homelab's own server rack, violet, on nothing (make-app-icon.py's light icon)."""
    import importlib.util

    spec = importlib.util.spec_from_file_location("make_app_icon", ICON)
    icon = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(icon)
    big = 2048
    units, light, holes = icon.rack_masks(big)
    out = Image.new("RGBA", (big, big), (0, 0, 0, 0))
    out.paste(icon.gradient(big, icon.RACK_TOP, icon.RACK_BOTTOM).convert("RGBA"), (0, 0), units)
    out.paste((255, 255, 255, 255), (0, 0), holes)
    out.paste(icon.MINT + (255,), (0, 0), light)
    return out


def ids_now():
    return re.findall(r"'([a-z0-9-]+)'", IDS.read_text())


def smaller(app):
    big = Image.open(OUT / f"{app}.png").convert("RGBA")
    for s in SMALLER:
        (OUT / str(s)).mkdir(exist_ok=True)
        big.resize((s, s), Image.LANCZOS).save(OUT / str(s) / f"{app}.png", optimize=True)


def main():
    asked = [a for a in sys.argv[1:] if not a.startswith("-")]
    if "--sizes" in sys.argv:
        for app in asked or sorted(p.stem for p in OUT.glob("*.png")):
            smaller(app)
        return
    every = sorted(set(ids_now()) | {"docker-socket-proxy"})
    OUT.mkdir(parents=True, exist_ok=True)
    missing = []
    for app in asked or every:
        if app == "homelab-companion":
            image, name = own_mark(), "the app's own mark"
        else:
            name, image = source(app)
        if image is None:
            missing.append(app)
            continue
        remaster(image).save(OUT / f"{app}.png", optimize=True)
        smaller(app)
        print(f"{app}: {name}")
    made = sorted(p.stem for p in OUT.glob("*.png"))
    IDS.write_text(
        "// The apps with a logo in web/dist/applogos (made by web/logos.py from homarr-labs/dashboard-icons,\n"
        "// Apache 2.0). Don't edit by hand: run the script.\n"
        "export const appLogos = new Set([\n" + "".join(f"  '{i}',\n" for i in made) + "]);\n"
    )
    if missing:
        sys.exit("No logo found for: " + ", ".join(missing) + " (add a name to ALIASES)")


if __name__ == "__main__":
    main()
