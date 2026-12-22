#!/usr/bin/env python3
"""The consoles Library › Games draws (web/dist/platforms), one 96 px tile each.

Each is the console or its pad in its own colours, from RetroArch's
"RetroSystem" icons (github.com/libretro/retroarch-assets, xmb/retrosystem,
CC BY 4.0), on one light tile, so a black pad and a white one both show in
light and dark. The credit is in web/dist/platforms/LICENSE.txt.

    pip install pillow
    python3 web/platforms.py <folder with the set's png files>

Every file made here is named in PICTURES (web/src/tidy/Games.tsx).
"""
import pathlib
import sys

from PIL import Image, ImageDraw

OUT = pathlib.Path(__file__).resolve().parent / "dist" / "platforms"
SIZE, DRAWN, TILE = 96, 84, "#e3e6ec"

# Our name for each, and the set's.
NAMES = {
    "nes": "Nintendo - Nintendo Entertainment System",
    "snes": "Nintendo - Super Nintendo Entertainment System",
    "n64": "Nintendo - Nintendo 64",
    "gc": "Nintendo - GameCube",
    "wii": "Nintendo - Wii",
    "wiiu": "Nintendo - Wii U",
    "switch": "Nintendo - Switch",
    "gb": "Nintendo - Game Boy",
    "gbc": "Nintendo - Game Boy Color",
    "gba": "Nintendo - Game Boy Advance",
    "nds": "Nintendo - Nintendo DS",
    "3ds": "Nintendo - Nintendo 3DS",
    "vb": "Nintendo - Virtual Boy",
    "psx": "Sony - PlayStation",
    "ps2": "Sony - PlayStation 2",
    "ps3": "Sony - PlayStation 3",
    "psp": "Sony - PlayStation Portable",
    "psvita": "Sony - PlayStation Vita",
    "genesis": "Sega - Mega Drive - Genesis",
    "sms": "Sega - Master System - Mark III",
    "gg": "Sega - Game Gear",
    "saturn": "Sega - Saturn",
    "dc": "Sega - Dreamcast",
    "segacd": "Sega - Mega-CD - Sega CD",
    "32x": "Sega - 32X",
    "arcade": "MAME",
    "neogeo": "SNK - Neo Geo",
    "tg16": "NEC - PC Engine - TurboGrafx 16",
    "a2600": "Atari - 2600",
    "a7800": "Atari - 7800",
    "lynx": "Atari - Lynx",
    "jaguar": "Atari - Jaguar",
    "xbox": "Microsoft - Xbox",
    "dos": "DOS",
    "msx": "Microsoft - MSX",
    "c64": "Commodore - 64",
    "amiga": "Commodore - Amiga",
}


def main(folder: pathlib.Path) -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    for ours, theirs in NAMES.items():
        im = Image.open(folder / f"{theirs}.png").convert("RGBA")
        im = im.crop(im.getbbox())
        im.thumbnail((DRAWN, DRAWN), Image.LANCZOS)
        # The corners are drawn four times as large, then made small, so they're smooth.
        mask = Image.new("L", (SIZE * 4, SIZE * 4), 0)
        ImageDraw.Draw(mask).rounded_rectangle((0, 0, SIZE * 4 - 1, SIZE * 4 - 1), SIZE, fill=255)
        tile = Image.new("RGBA", (SIZE, SIZE), TILE)
        tile.alpha_composite(im, ((SIZE - im.width) // 2, (SIZE - im.height) // 2))
        tile.putalpha(mask.resize((SIZE, SIZE), Image.LANCZOS))
        tile.save(OUT / f"{ours}.png", optimize=True)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(pathlib.Path(sys.argv[1]))
