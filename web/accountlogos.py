#!/usr/bin/env python3
"""The logos drawn for the app: banks, cards, brokers, lenders, and subscriptions.

Writes web/src/finances/drawn.ts: each a flat 48 by 48 tile in the company's
colours, its emblem redrawn simply where it has one people know, else its name
set large, so it reads at 18 points and is sharp at any size. Nothing is asked
of a website, and no logo service is needed. The names are the outlines of
Montserrat and Zilla Slab (SIL Open Font License), so no font ships.
Some keep the brand's exact shape instead: logomarks.json, from open collections
(THIRD-PARTY-LOGOS.txt says which).
They are their owners' trademarks, shown only beside the account they name.

    pip install fonttools brotli
    python3 web/accountlogos.py <folder with the two fonts' latin woff2 files>
"""
import json
import math
import pathlib
import re
import sys

from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.basePen import BasePen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont

OUT = pathlib.Path(__file__).resolve().parent / "src" / "finances" / "drawn.ts"
if len(sys.argv) != 2:
    sys.exit(__doc__)
W = "#fff"

LETTERS: dict = {}
UNIT = 0.05  # of the fonts' units, times ten: a letter is some 35 whole steps tall


class Short(BasePen):
    """A glyph's outline as short as it goes: steps from point to point, in whole tenths."""

    def __init__(self, glyphs):
        super().__init__(glyphs)
        self.out, self.at = [], (0, 0)

    def _step(self, cmd, *pts):
        q = [(round(x * 10), round(y * 10)) for x, y in pts]
        n = " ".join(f"{x - self.at[0]} {y - self.at[1]}" for x, y in q).replace(" -", "-")
        self.out.append(cmd + n)
        self.at = q[-1]

    def _moveTo(self, p):
        q = (round(p[0] * 10), round(p[1] * 10))
        self.out.append(f"M{q[0]} {q[1]}".replace(" -", "-"))
        self.at = q

    def _lineTo(self, p):
        self._step("l", p)

    def _qCurveToOne(self, a, p):
        self._step("q", a, p)

    def _curveToOne(self, a, b, p):
        self._step("c", a, b, p)

    def _closePath(self):
        self.out.append("z")


SLAB = "zilla-slab-latin-700-normal"
ITAL = "montserrat-latin-800-italic"
SEMI = "montserrat-latin-700-normal"
fonts = {f: TTFont(pathlib.Path(sys.argv[1]) / f"{f}.woff2")
         for f in ("montserrat-latin-800-normal", SEMI, ITAL, "montserrat-latin-700-italic", SLAB)}


def text(s, cx, cy, width, height, fill=W, font="montserrat-latin-800-normal", track=-20):
    """One line of lettering, as large as fits width by height, centred on cx, cy."""
    f = fonts[font]
    glyphs, cmap = f.getGlyphSet(), f.getBestCmap()

    def draw(pen, sx=1.0, dx=0.0, dy=0.0):
        x = 0
        for c in s:
            g = glyphs[cmap[ord(c)]]
            g.draw(TransformPen(pen, (sx, 0, 0, -sx, dx + x * sx, dy)))
            x += g.width + track

    b = BoundsPen(glyphs)
    draw(b)
    x0, y0, x1, y1 = b.bounds
    k = min(width / (x1 - x0), height / (y1 - y0))
    # Each letter is kept once (LETTERS); a name is which letters, and how far along each stands.
    x, row = 0, ""
    for c in s:
        g = glyphs[cmap[ord(c)]]
        key = "abcde"[list(fonts).index(font)] + c
        if key not in LETTERS and c != " ":
            p = Short(glyphs)
            g.draw(TransformPen(p, (UNIT, 0, 0, -UNIT, 0, 0)))
            LETTERS[key] = "".join(p.out)
        if c != " ":
            row += f"{{{key}{round(x * UNIT * 10)}}}"
        x += g.width + track
    return (f'<g fill="{fill}" transform="translate({cx - k * (x0 + x1) / 2:.2f} {cy - k * (y0 + y1) / 2:.2f}) '
            f'scale({k / UNIT / 10:.5f})">{row}</g>')


def tallness(s, width, height, font, track=-20):
    """How tall a line of lettering is, drawn as text() draws it in width by height."""
    f = fonts[font]
    glyphs, cmap = f.getGlyphSet(), f.getBestCmap()
    b, x = BoundsPen(glyphs), 0
    for c in s:
        g = glyphs[cmap[ord(c)]]
        g.draw(TransformPen(b, (1, 0, 0, 1, x, 0)))
        x += g.width + track
    x0, y0, x1, y1 = b.bounds
    return (y1 - y0) * min(width / (x1 - x0), height / (y1 - y0))


def lines(*rows, fill=W, font="montserrat-latin-800-normal", width=36, gap=2.6, height=13):
    """A name on one to three lines, each filling the circle's width at its height."""
    n = len(rows)
    h = min(height, (31 - gap * (n - 1)) / n) if n > 1 else height
    room = []
    for i in range(n):
        # The circle is narrower away from its middle.
        far = abs((i - (n - 1) / 2) * (h + gap)) + h / 2
        room.append(min(width, 2 * math.sqrt(max(22**2 - far**2, 1)) - 2))
    # Each line is as tall as its letters come out in that width; the lines stand together, a gap apart, in the middle.
    tall = [tallness(r, w, h, font) for r, w in zip(rows, room)]
    y, out = 24 - (sum(tall) + gap * (n - 1)) / 2, ""
    for r, w, t in zip(rows, room, tall):
        out += text(r, 24, y + t / 2, w, h, fill, font)
        y += t + gap
    return out


def st(d, w=3, c=W, extra=""):
    return f'<path fill="none" stroke="{c}" stroke-width="{w}" {extra}d="{d}"/>'


def fl(d, c=W, extra=""):
    return f'<path fill="{c}" {extra}d="{d}"/>'


def dot(x, y, r, c=W):
    return f'<circle cx="{x}" cy="{y}" r="{r}" fill="{c}"/>'


def spin(d, n, start=0.0, c=W):
    return "".join(f'<path fill="{c}" transform="rotate({start + 360 * i / n:g} 24 24)" d="{d}"/>' for i in range(n))


def small(body, k=0.75, cx=24.0, cy=24.0):
    return f'<g transform="translate({24 - cx * k:g} {24 - cy * k:g}) scale({k})">{body}</g>'


def own(c=W, size=28, y=24.0, x=24.0, of=""):
    """The brand's own one-colour mark (logos.ts keeps it; another brand's by its key), in one colour."""
    return (f'<path fill="{c}" transform="translate({x - size / 2:g} {y - size / 2:g}) scale({size / 24:.3f})" '
            f'd="{{={of}}}"/>')


def fade(a, b, upright=True):
    """The whole tile from one colour to another, under what follows."""
    way = 'x2="0" y2="1"' if upright else 'y2="1"'
    return (f'<linearGradient id="g" {way}><stop stop-color="{a}"/><stop offset="1" stop-color="{b}"/></linearGradient>'
            '<path fill="url(#g)" d="M0 0h48v48H0z"/>')


def smile(c, y=31.0, w=22.0):
    """Amazon's arrow."""
    a, b = 24 - w / 2, 24 + w / 2 - 2
    return (st(f"M{a:g} {y:g}C{a + 6:g} {y + 5.5:g} {b - 6:g} {y + 5.5:g} {b:g} {y + .8:g}", 2.4, c, 'stroke-linecap="round" ')
            + st(f"M{b - 3.4:g} {y - .8:g} {b + 1.4:g} {y - 1:g} {b:g} {y + 4:g}", 2.1, c, 'stroke-linecap="round" stroke-linejoin="round" '))


HALF = 'opacity=".55" '

# key: (background, drawing)
MARKS = {
    # Banks
    "citi": ("#003b8e", text("citi", 24, 27.5, 28, 17, font=SEMI, track=10) + st("M15.500 16.800C20 9.500 31 9.500 35.500 16.800", 2.6, "#ff4438", 'stroke-linecap="round" ')),
    "marcus": ("#1f2a44", lines("Marcus", font=SEMI)),
    "bmo": ("#0079c1", dot(24, 24, 14.5, "#ed1c24") + fl("M14.500 26.500V15.500L19.300 20.500 24 15 28.700 20.500 33.500 15.500V26.500L28.700 22.300 24 27 19.300 22.300zM14.500 29.300H33.500V33H14.500z")),
    "keybank": ("#cc0000", dot(14, 20, 4.6) + dot(14, 28, 4.6) + dot(10, 24, 4.6) + dot(18, 24, 4.6) + dot(14, 24, 3) + fl("M14 20.800H41V27.500H38V32.500H34.500V27.500H31.500V31.500H28V27.500H14z") + dot(14, 24, 2.3, "#cc0000")),
    "fifththird": ("#00704a", text("5", 14, 21, 13, 17) + text("3", 34, 27, 13, 17) + st("M29.500 9 18.500 39", 3.2)),
    "rocketmortgage": ("#de3341", st("M17.500 37A15 15 0 1 1 30.500 37", 7)),
    "mrcooper": ("#f68d2e", dot(24, 13, 5.2) + fl("M10 20H38A3 3 0 0 1 38 26.500H31L38.500 38H30.500L24 31 17.500 38H9.500L17 26.500H10A3 3 0 0 1 10 20z")),
    "mohela": ("#0057a0", lines("MOHELA")),
    "pnc": ("#f58025", st("M15 10.500 38.500 22.500Q41 24 38.500 25.500L15 37.500Q12 39 12 35.500V12.500Q12 9 15 10.500z", 4.2, extra='stroke-linejoin="round" ') + fl("M19 19 29.500 24 19 29z")),
    "tdbank": ("#008a00", fl("M8.500 13.500H31C37.500 13.500 40.500 17.500 40.500 24.500S37 35.500 30.500 35.500H22.500V18.200H18.700V35.500H14V18.200H8.500zM27.200 18.200V30.900H30C34 30.900 35.600 28.800 35.600 24.500S34 18.200 30 18.200z")),
    "ally": ("#650360", fl("M24 8A16 16 0 0 0 20 39.500L25.500 31.900A8 8 0 1 1 32 24V40H40V24A16 16 0 0 0 24 8z") + fl("M27 32 21.500 39.800Q28 40.500 32 36z", W, HALF)),
    "chime": ("#1ec677", fl("M39 10V20C35.500 17.800 32 16.200 28.500 16.200A8 8 0 0 0 28.500 31.800C32 31.800 35.500 30.200 39 28V38C35.500 39.300 31.500 40.500 27.500 40.500A16.500 16.500 0 0 1 27.500 7.500C31.500 7.500 35.500 8.700 39 10z")),
    "alliant": ("#0033a0", '<g fill="none" stroke="#fff" stroke-width="2.800"><circle cx="24" cy="17.300" r="8"/><circle cx="16.500" cy="29.300" r="8"/><circle cx="31.500" cy="29.300" r="8"/></g>'),
    "penfed": ("#00447c", st("M24 9.500 39 20.500 33.300 38H14.700L9 20.500z", 3.2, extra='stroke-linejoin="round" ') + fl("M24 18 31 23.200 28.300 31.500H19.700L17 23.200z")),
    "axos": ("#1b2f5b", lines("axos")),
    "current": ("#111111", fl("M22 7H36L32 17H18z", "#5ce1c3") + st("M13.500 17V25.500A10.500 10.500 0 0 0 34.500 26", 7)),
    "dave": ("#00b84a", lines("Dave")),
    "greendot": ("#00953b", dot(24, 24, 11)),
    "greenlight": ("#1d9f5a", lines("green", "light")),
    "comerica": ("#003a70", lines("Comerica", font=SEMI)),
    "zions": ("#b5121b", lines("ZIONS", "BANK")),
    "flagstar": ("#a6192e", fl("M24 8 28.500 18.800 40 19.700 31.200 27.200 34 38.500 24 32.400 14 38.500 16.800 27.200 8 19.700 19.500 18.800z")),
    "firstcitizens": ("#00529b", lines("First", "Citizens")),
    "firsthorizon": ("#0b3d91", lines("First", "Horizon")),
    "webster": ("#0057b8", lines("Webster")),
    "synovus": ("#c8102e", lines("Synovus")),
    "popular": ("#0033a0", lines("Popular")),
    "valleybank": ("#00539b", lines("Valley", "Bank")),
    "mercury": ("#5266eb", '<g fill="none" stroke="#fff" stroke-width="2.600"><circle cx="24" cy="24" r="14.500"/><circle cx="24" cy="24" r="8.500"/></g>' + dot(24, 24, 3)),
    "novo": ("#1b1b3a", lines("novo")),
    "bluevine": ("#0a50ff", lines("blue", "vine")),
    "schoolsfirst": ("#00558c", lines("Schools", "First")),
    "golden1": ("#003da5", text("GOLDEN", 24, 15.5, 27, 7) + text("1", 24, 30, 14, 16, "#ffc72c")),
    "firsttech": ("#00629b", lines("First", "Tech")),
    "dcu": ("#00843d", lines("DCU")),
    "americafirst": ("#003b5c", lines("America", "First")),
    "mountainamerica": ("#005eb8", fl("M6 35 19 14 26 25.500 30 19.500 42 35z")),
    "suncoast": ("#0067b1", dot(24, 24, 7.5, "#ffc72c") + spin("M22.500 13.500 24 7 25.500 13.500z", 12, 0, "#ffc72c")),
    "vystar": ("#00263e", lines("VyStar")),
    "secu": ("#00583d", lines("SECU")),
    "healthequity": ("#5a2d81", lines("Health", "Equity")),
    "hsabank": ("#0077c8", lines("HSA", "BANK")),
    "optumbank": ("#ff612b", lines("Optum")),
    "lively": ("#1f3f8f", lines("lively")),
    "netspend": ("#e4002b", lines("net", "spend")),
    "oldnational": ("#003da5", lines("Old", "National")),
    "bokfinancial": ("#00558c", lines("BOK")),
    "eastwest": ("#c8102e", lines("East", "West")),
    # Cards, and paying over time
    "creditone": ("#00467f", lines("Credit", "One", font=ITAL)),
    "bilt": ("#111111", fl("M13.500 6.500H34.500L45 24 34.500 41.500H13.500L3 24z") + dot(24, 24, 8, "#111111")),
    "missionlane": ("#0f4c3a", lines("Mission", "Lane")),
    "breadfinancial": ("#151a2d", lines("bread")),
    "carecredit": ("#00857c", lines("Care", "Credit")),
    "synchrony": ("#34657f", lines("syn", "chrony")),
    "affirm": ("#4a4af4", st("M8.500 32A17 17 0 1 1 39.500 32", 3.2, extra='stroke-linecap="round" ') + text("a", 24, 27.5, 16, 16)),
    "upgrade": ("#0f7b4f", fl("M24 9 38 24H30V38H18V24H10z")),
    # Brokers and retirement
    "traderepublic": ("#000000", fl("M9 16 21 12.500 27 14.500 39 11V20L27 23.500 21 21.500 9 25zM9 29 21 25.500 27 27.500 39 24V33L27 36.500 21 34.500 9 38z")),
    "empower": ("#002b49", fl("M6 30C15 21 24 30 42 15 38 28 22 26 6 30z", "#3fb1e5") + fl("M10 34.500C20 28.500 28 34 41 26 35 37 22 32.500 10 34.500z", "#8bd3a0") + fl("M19 19.500C25 15 31 18 39.500 9.500 37 20 28 20 19 19.500z")),
    "acorns": ("#5fae2e", fl("M22.300 9.500 25 5.500 26 10C34 10.500 38.500 15 38.500 21.500 38.500 23 37.500 23.800 36 23.500 28 22.300 20 22.300 12 23.500 10.500 23.800 9.500 23 9.500 21.500 9.500 15 14 10.300 22.300 9.500z") + fl("M12.500 26C20 24.800 28 24.800 35.500 26 36 34 31 38.500 25.500 40L24 42.500 22.500 40C17 38.500 12 34 12.500 26z")),
    "webull": ("#0e4aff", fl("M8.500 13C13 21 18 23 24 23S35 21 39.500 13C42.500 26 36 35.500 24 35.500S5.500 26 8.500 13z")),
    "public": ("#111111", dot(26, 20, 11) + dot(17, 36, 5.2)),
    "kraken": ("#7133f5", '<path fill="#fff" transform="translate(4.800 4.800) scale(1.600)" d="M11.998 4.500C7.028 4.500 3 8.774 3 14.047v4.090c0 .753.575 1.363 1.285 1.363s1.288-.610 1.288-1.362v-4.091c0-.755.573-1.365 1.285-1.365.710 0 1.284.610 1.284 1.365v4.090c0 .753.575 1.363 1.285 1.363.712 0 1.286-.610 1.286-1.362v-4.091c0-.755.575-1.365 1.285-1.365s1.289.610 1.289 1.365v4.091c0 .752.575 1.362 1.285 1.362s1.285-.610 1.285-1.363v-4.090c0-.755.575-1.365 1.288-1.365.710 0 1.285.610 1.285 1.365v4.091c0 .752.574 1.362 1.286 1.362.710 0 1.284-.610 1.284-1.363v-4.090C21 8.774 16.968 4.500 11.998 4.500"/>'),
    "gemini": ("#00dcfa", '<g fill="none" stroke="#0b1b2b" stroke-width="2.800"><circle cx="30" cy="18" r="10"/><circle cx="18" cy="30" r="10"/><path d="M20 18H30V28M28 30H18V20"/></g>'),
    "cryptocom": ("#03316c", st("M24 7 38.700 15.500V32.500L24 41 9.300 32.500V15.500z", 2.4) + fl("M17 14H31L33 20.500H15zM14 23 19 26 21.500 30V32L18 35.500 12.800 32.300zM34 23 29 26 26.500 30V32L30 35.500 35.200 32.300zM20.500 23H27.500L26.500 28.500H21.500z")),
    "edwardjones": ("#f7b500", lines("Edward", "Jones", fill="#333f48", font=SLAB)),
    "ameriprise": ("#00558c", spin("M21.500 21.500 24 7 26.500 21.500z", 4) + spin("M22.300 21.500 24 13 25.700 21.500z", 4, 45) + dot(24, 24, 3.6)),
    "tiaa": ("#0059b3", lines("TIAA")),
    "merrill": ("#012169", lines("Merrill", font=SLAB)),
    "stash": ("#6437f0", fl("M24 9 41 17.500 36 22 24 16.500 12 22 7 17.500z") + fl("M11 24.500 22.500 19.500V38.500L11 33zM37 24.500 25.500 19.500V38.500L37 33z", W, HALF)),
    "m1finance": ("#111111", lines("M1")),
    "tastytrade": ("#c8102e", lines("tasty", "trade")),
    "voya": ("#d75426", lines("VOYA")),
    "johnhancock": ("#0000c1", lines("John", "Hancock", font="montserrat-latin-700-italic")),
    "lincolnfinancial": ("#822433", lines("Lincoln", font=SLAB)),
    "transamerica": ("#c8102e", fl("M24 6.500 35.500 40H30.300L24 20 17.700 40H12.500z") + fl("M21 33H27V36.500H21z")),
    "americanfunds": ("#005f9e", lines("American", "Funds")),
    "franklintempleton": ("#00847e", lines("Franklin", "Templeton", font=SLAB)),
    "lplfinancial": ("#002d72", lines("LPL")),
    "stifel": ("#1d3c6e", lines("STIFEL", font=SLAB)),
    "northwesternmutual": ("#0e497b", lines("North", "western", "Mutual")),
    "newyorklife": ("#0072ce", lines("NEW", "YORK", "LIFE")),
    "massmutual": ("#1f4e9c", lines("Mass", "Mutual")),
    "equitable": ("#003da5", lines("Equitable")),
    "corebridge": ("#0a3cff", lines("core", "bridge")),
    "moomoo": ("#ff6a1a", lines("moo", "moo")),
    "treasurydirect": ("#1b3a5d", lines("Treasury", "Direct", font=SLAB)),
    "thriftsavingsplan": ("#0b3c6f", lines("TSP")),
    "ledger": ("#000000", fl("M7.500 28.500H10.500V37H20V40H7.500zM40.500 28.500V40H28V37H37.500V28.500zM7.500 19.500V8H20V11H10.500V19.500zM28 8H40.500V19.500H37.500V11H28zM20 17H23V28.500H28V31H20z")),
    # Loans
    "salliemae": ("#0b2f6b", lines("sallie", "mae")),
    "navient": ("#003a70", lines("navient")),
    "aidvantage": ("#5b2a86", lines("aid", "vantage")),
    "studentaid": ("#1a4480", lines("Student", "Aid")),
    "earnest": ("#0a3b36", lines("Earnest", font=SLAB)),
    "upstart": ("#00857c", lines("upstart")),
    "lightstream": ("#1b365d", lines("Light", "Stream")),
    "lendingclub": ("#0b5fff", "".join(fl(f"M{9 + 8 * x} {9 + 8 * y}H{15 + 8 * x}V{15 + 8 * y}H{9 + 8 * x}z") for x in range(4) for y in range(4) if (x, y) != (1, 1))),
    "prosper": ("#5b2d8e", lines("Prosper")),
    "onemain": ("#0b2f6b", lines("One", "Main")),
    "freedommortgage": ("#0a2f5c", lines("Freedom", "Mortgage")),
    "pennymac": ("#0072bc", lines("Penny", "mac")),
    "loandepot": ("#5a2ca0", lines("loan", "Depot")),
    "newrez": ("#0a7a5c", lines("newrez")),
    "carmax": ("#0a4da2", text("CarMax", 24, 22.5, 36, 13, font=ITAL) + fl("M9 31H39V34H9z", "#ffd000")),
    "gmfinancial": ("#0170ce", lines("gm")),
    # Subscriptions: video
    "youtubetv": ("#ff0033", fl("M11 11H37A3 3 0 0 1 40 14V29A3 3 0 0 1 37 32H11A3 3 0 0 1 8 29V14A3 3 0 0 1 11 11z") + fl("M20.500 16 29.500 21.500 20.500 27z", "#ff0033") + text("TV", 24, 37.500, 14, 7)),
    "youtubemusic": ("#ff0033", dot(24, 24, 15) + dot(24, 24, 12.4, "#ff0033") + dot(24, 24, 10.4) + fl("M20.500 18 30 24 20.500 30z", "#ff0033")),
    "hbo": ("#000000", own(W, 33)),
    "hulu": ("#0b0c0f", own("#1ce783", 34)),
    "paramountplus": ("#0064ff", own(W, 33)),
    "appletv": ("#000000", own(W, 32)),
    "crunchyroll": ("#ff5e00", own(W, 33)),
    "showtime": ("#e10600", own(W, 34)),
    "starz": ("#082125", own("#6fe3e1", 34)),
    "tubi": ("#7408ff", own("#ffff13", 33)),
    "dcuniverse": ("#0062c4", own(W, 32)),
    "marvel": ("#e91c23", lines("MARVEL", height=15, width=38)),
    "espnplus": ("#e4002b", text("ESPN+", 24, 24, 37, 13, font=ITAL) + fl("M4 23.200H44V24.800H4z", "#e4002b")),
    "discoveryplus": ("#0a37ff", lines("discovery", "+", font=SEMI)),
    "mgmplus": ("#0b0b0b", lines("MGM+", fill="#e5c26b")),
    "amcplus": ("#0b0b0b", lines("amc+")),
    "britbox": ("#0b2545", lines("Brit", "Box")),
    "shudder": ("#000000", lines("SHUDDER", fill="#ff2a2a")),
    "criterion": ("#111111", st("M35.500 16A14 14 0 1 0 35.500 32", 5.500)),
    "mubi": ("#001489", own(W, 32)),
    "curiositystream": ("#14161c", lines("Curiosity", "Stream", fill="#ffb81c")),
    "nebula": ("#2dc5fa", own("#0b1b2b", 28)),
    "viki": ("#0c9bff", lines("Viki", font=SEMI)),
    "hidive": ("#00aeef", lines("HIDIVE", font=ITAL)),
    # Music and listening
    "spotify": ("#191414", own("#1ed760", 32)),
    "applemusic": ("#fa243c", fade("#fb5c74", "#fa233b") + fl("M19 14.200 34 11V30.500A4.700 4.300 0 1 1 31 26.500V17.800L22 19.700V33.500A4.700 4.300 0 1 1 19 29.500z")),
    "tidal": ("#000000", own(W, 32)),
    "pandora": ("#224099", fade("#3b8dff", "#1b43d0") + own(W, 26)),
    "deezer": ("#1a0b2e", own("#a238ff", 30)),
    "pocketcasts": ("#f43e37", own(W, 32)),
    "siriusxm": ("#0000eb", lines("Sirius", "XM")),
    "qobuz": ("#0b0b0b", dot(23, 23, 14.500) + dot(23, 23, 5, "#0b0b0b") + dot(23, 23, 1.500) + st("M32 32 38 38", 4)),
    "everand": ("#2b2142", lines("Everand", font=SLAB, fill="#ffd7a8")),
    "kindle": ("#0f6f8f", text("kindle", 24, 21.500, 32, 14, font=SEMI) + smile("#ff9900", 32)),
    # Apple, Google, Amazon
    "icloud": ("#3693f3", fade("#5fb8ff", "#1b7bf0") + own(W, 33)),
    "appstore": ("#0d96f6", fade("#1ac8fb", "#1d70f2") + st("M27.300 13.500 17 31.500M20.700 13.500 31 31.500M10.500 28.500H27M32 28.500H37.500M15.700 34 14.300 36.500M32.400 34 33.800 36.500", 3.500, W, 'stroke-linecap="round" ')),
    "appleone": ("#101014", own(W, 17, 14.500, of="apple") + text("One", 24, 33.500, 25, 10, font=SEMI)),
    "applefitness": ("#000000", '<g fill="none" stroke-width="4.200" stroke-linecap="round"><path stroke="#fa114f" d="M24 8.500A15.500 15.500 0 1 1 10 17.500"/><path stroke="#92e82a" d="M24 14A10 10 0 1 1 14.300 21.500"/><path stroke="#1eeaef" d="M24 19.500A4.500 4.500 0 1 1 19.500 24"/></g>'),
    "applenews": ("#fa2d48", fade("#ff5b6e", "#f8203c") + own(W, 28)),
    "applearcade": ("#fb4f34", fade("#ff7a45", "#f5323f") + own(W, 31)),
    # Games
    "nintendoswitch": ("#e60012", own(W, 29)),
    "steam": ("#1b2838", fade("#111d2e", "#1387b8") + own(W, 32)),
    "epicgames": ("#2a2a2a", own(W, 30)),
    "ea": ("#ff4747", own(W, 33)),
    "ubisoft": ("#0b0b0f", own(W, 30)),
    "discord": ("#5865f2", own(W, 30)),
    "geforcenow": ("#0b0b0b", own("#76b900", 34)),
    # AI and work
    "chatgpt": ("#10a37f", own(W, 31)),
    "claude": ("#d97757", own("#fff6ee", 31)),
    "perplexity": ("#1f6f7a", own(W, 31)),
    "cursor": ("#14120b", fl("M24 8.500 38 16.500V31.500L24 39.500 10 31.500V16.500z", "#8b8880") + fl("M10 16.500H38L24 39.500V24z", "#f3f1ea") + fl("M10 16.500 24 8.500 38 16.500z", "#c9c6bd")),
    "figma": ("#1e1e1e", fl("M24 9H19A5 5 0 0 0 19 19H24z", "#f24e1e") + fl("M24 9H29A5 5 0 0 1 29 19H24z", "#ff7262") + fl("M24 19H19A5 5 0 0 0 19 29H24z", "#a259ff") + dot(29, 24, 5, "#1abcfe") + fl("M24 29H19A5 5 0 1 0 24 34z", "#0acf83")),
    "notion": ("#000000", own(W, 29)),
    "evernote": ("#00a82d", own(W, 30)),
    "linkedin": ("#0a66c2", own(W, 25)),
    "dropbox": ("#0061ff", own(W, 30)),
    "box": ("#0061d5", own(W, 34)),
    "github": ("#24292f", own(W, 31)),
    "docker": ("#1d63ed", own(W, 33)),
    "wetransfer": ("#409fff", own(W, 33)),
    "feedly": ("#2bb24c", own(W, 30)),
    "pushbullet": ("#4ab367", own(W, 32)),
    "changedetection": ("#3056d3", own(W, 33)),
    "ghostfolio": ("#36cfcc", own("#0b2b2b", 30)),
    "ngrok": ("#1f1e37", own(W, 33)),
    "papertrail": ("#0b4f8a", lines("Paper", "trail")),
    "monarch": ("#ff692d", lines("Monarch", font=SEMI)),
    "plantoeat": ("#4b8b3b", lines("Plan", "to Eat")),
    # Passwords and VPNs
    "1password": ("#145fe4", own(W, 31)),
    "bitwarden": ("#175ddc", own(W, 28)),
    "dashlane": ("#0e353d", own("#e8fff7", 29)),
    "nordvpn": ("#4687ff", own(W, 32)),
    "proton": ("#6d4aff", fade("#8f6bff", "#5b34f0") + own(W, 27)),
    "expressvpn": ("#da3940", own(W, 31)),
    "surfshark": ("#1a9ba8", own(W, 29)),
    "mullvad": ("#294d73", own("#ffd524", 32)),
    "tailscale": ("#242424", own(W, 28)),
    # Hosting and downloads
    "cloudflare": ("#f38020", own(W, 34)),
    "backblaze": ("#e21e29", own(W, 30)),
    "digitalocean": ("#0080ff", own(W, 29)),
    "godaddy": ("#111111", own("#1bdbdb", 31)),
    "squarespace": ("#000000", own(W, 32)),
    "wix": ("#0c6efc", own(W, 34)),
    "wordpress": ("#21759b", own(W, 32)),
    "vercel": ("#000000", own(W, 25)),
    "netlify": ("#0e1e25", own("#32e6e2", 31)),
    "vultr": ("#007bfc", own(W, 31)),
    "ovh": ("#000e9c", own(W, 32)),
    "wasabi": ("#01b636", own(W, 30)),
    "torbox": ("#0c1512", st("M24 8.500 37.500 16.200V31.800L24 39.500 10.500 31.800V16.200zM10.500 16.200 24 24 37.500 16.200M24 24V39.500", 3, "#04bf8a", 'stroke-linejoin="round" ')),
    # News and reading
    "thenewyorktimes": ("#000000", own(W, 30)),
    "thewashingtonpost": ("#111111", own(W, 32)),
    "wallstreetjournal": ("#111111", lines("WSJ", font=SLAB, height=16)),
    "theathletic": ("#111111", text("A", 24, 24, 26, 23, font=SLAB)),
    "bloomberg": ("#2800d7", lines("Bloom", "berg")),
    "theatlantic": ("#e7131a", lines("The", "Atlantic", font=SLAB)),
    "medium": ("#000000", dot(16.500, 24, 8.500) + '<ellipse cx="30.500" cy="24" rx="4.200" ry="8" fill="#fff"/><ellipse cx="38" cy="24" rx="1.500" ry="7.200" fill="#fff"/>'),
    "substack": ("#ff6719", own(W, 26)),
    "patreon": ("#ff424d", own(W, 27)),
    # Learning
    "udemy": ("#a435f0", own(W, 28)),
    "skillshare": ("#002333", own("#00ff84", 34)),
    "khanacademy": ("#14bf96", own(W, 30)),
    "quizlet": ("#4255ff", own(W, 29)),
    "masterclass": ("#0b0b0b", lines("Master", "Class", font=SEMI)),
    "rosettastone": ("#ffcb05", lines("Rosetta", "Stone", fill="#1b365d")),
    "brilliant": ("#18a34a", fl("M24 8 37 16V32L24 40 11 32V16z") + fl("M24 8 37 16 24 24 11 16z", "#ffe45c") + fl("M24 24V40L37 32V16z", "#c9f2d6")),
    "blinkist": ("#042330", lines("Blinkist", fill="#2ce080")),
    "ancestry": ("#7a9a01", fl("M12 37C10 21 19 11 37 10.500 38.500 27 30 36 16.500 34L13.500 39 11.500 38.500z") + st("M15 33.500C20 27 25 22 31 17", 2, "#7a9a01")),
    # Health and gyms
    "peloton": ("#181a1d", own("#ff3347", 31)),
    "strava": ("#fc4c02", own(W, 30)),
    "headspace": ("#ffc629", dot(24, 24, 14, "#f47d31")),
    "calm": ("#3775c9", fade("#5aa5e8", "#2a4fc9") + text("Calm", 24, 24, 31, 15, font="montserrat-latin-700-italic")),
    "fitbit": ("#002a3a", own("#00d5dd", 31)),
    "planetfitness": ("#5c2e91", lines("planet", "fitness", fill="#ffe500")),
    "weightwatchers": ("#0222d0", dot(24, 24, 16.500) + dot(24, 24, 14, "#0222d0") + text("WW", 24, 24, 21, 11)),
    "myfitnesspal": ("#0066ee", lines("my", "fitness", "pal")),
    "alltrails": ("#142800", own("#64f67f", 33)),
    "oura": ("#1a1a1c", '<circle cx="24" cy="27" r="11.500" fill="none" stroke="#fff" stroke-width="3.400"/>' + st("M16.500 10.500H31.500", 3.400)),
    "lafitness": ("#00539f", text("LA", 24, 17.500, 22, 13, fill="#ff8a1f", font=ITAL) + text("FITNESS", 24, 31, 32, 9, font=ITAL)),
    "anytimefitness": ("#5a2d82", lines("ANYTIME", "FITNESS")),
    "equinox": ("#000000", lines("EQUINOX", font=SEMI)),
    "crunch": ("#e31b23", lines("CRUNCH", font=ITAL)),
    "orangetheory": ("#f47b20", lines("Orange", "theory")),
    # Home, phone and shopping
    "ring": ("#1c9ad6", own(W, 35)),
    "simplisafe": ("#0061c8", lines("Simpli", "Safe")),
    "adt": ("#0b3b8c", fl("M17 7H31L41 17V31L31 41H17L7 31V17z", "#1f7ae0") + text("ADT", 24, 24, 26, 13)),
    "arlo": ("#00a551", own(W, 34)),
    "life360": ("#8652ff", lines("Life", "360")),
    "tmobile": ("#e20074", own(W, 28)),
    "spectrum": ("#0b3a75", own("#38b6ff", 25)),
    "walmart": ("#0053e2", spin("M22.100 9.300C22.100 6.900 25.900 6.900 25.900 9.300L25.200 18.300C25 19.600 23 19.600 22.800 18.300z", 6, 0, "#ffc220")),
    "walmartplus": ("#0053e2", small(spin("M22.100 9.300C22.100 6.900 25.900 6.900 25.900 9.300L25.200 18.300C25 19.600 23 19.600 22.800 18.300z", 6, 0, "#ffc220"), 0.76, 31.500) + st("M32.500 24H41.500M37 19.500V28.500", 3.400)),
    "samsclub": ("#0060a9", own(W, 31)),
    "instacart": ("#003d29", own("#ff9233", 31)),
    "doordash": ("#ff3008", own(W, 34)),
    "uber": ("#000000", own(W, 34)),
    "lyft": ("#ff00bf", own(W, 33)),
    "factor": ("#101010", lines("FACTOR")),
    "blueapron": ("#0f346c", lines("Blue", "Apron")),
    "homechef": ("#00693c", lines("home", "chef")),
    "barkbox": ("#0099d8", lines("BARK", "BOX")),
    "dollarshaveclub": ("#dc5c1c", lines("DOLLAR", "SHAVE", "CLUB")),
    # Shops and payees
    "target": ("#cc0000", dot(24, 24, 15.500) + dot(24, 24, 10.500, "#cc0000") + dot(24, 24, 5.400)),
    "publix": ("#3b8f3e", dot(24, 24, 17) + text("p", 24.500, 25.500, 20, 23, "#3b8f3e")),
    "safeway": ("#e8112d", fl("M24 7.500C35 7.500 40 14 38 21L27.500 18.500C27.500 15.500 20 15.500 20 19 20 23 39.500 22.500 39.500 32 39.500 37 33.500 40.500 24 40.500 13 40.500 8 34 10 27L20.500 29.500C20.500 32.500 28 32.500 28 29 28 25 8.500 25.500 8.500 16 8.500 11 14.500 7.500 24 7.500z")),
    "foodlion": ("#003da5", lines("FOOD", "LION", fill="#ffc72c")),
    "winndixie": ("#d6001c", lines("Winn", "Dixie", font=ITAL)),
    "sprouts": ("#4a7729", lines("SPROUTS")),
    "bjs": ("#d71920", lines("BJ's", font=ITAL)),
    "albertsons": ("#0067b1", lines("Albertsons", font=SEMI)),
    "giant": ("#5c2d91", lines("GIANT")),
    "stopandshop": ("#5f259f", lines("Stop &", "Shop")),
    "thehomedepot": ("#f96302", '<g transform="rotate(-9 24 24)">' + text("THE", 14, 12.500, 9, 4.500) + text("HOME", 24, 20, 30, 9.500) + text("DEPOT", 24, 31.500, 32, 9.500) + "</g>"),
    "harborfreight": ("#d5281b", lines("HARBOR", "FREIGHT")),
    "menards": ("#00693e", lines("MENARDS", fill="#ffe500")),
    "ikea": ("#0058a3", '<ellipse cx="24" cy="24" rx="21" ry="13" fill="#ffdb00"/>' + text("IKEA", 24, 24, 31, 11.500, "#0058a3")),
    "familydollar": ("#e4002b", lines("FAMILY", "DOLLAR")),
    "fivebelow": ("#0055b8", text("five", 20, 17.500, 21, 11) + text("BEL", 15.500, 31.500, 15, 7.500) + text("W", 35.800, 31.500, 9, 7.500) + dot(27.300, 31.500, 3.900, "#ffcd00")),
    "cvs": ("#cc0000", fl("M13.500 17.500C15 13.300 21.500 13.300 24 19 26.500 13.300 33 13.300 34.500 17.500 36.500 23.500 30 28 24 34.500 18 28 11.500 23.500 13.500 17.500z")),
    "seveneleven": ("#00824a", fl("M8 8H40L35.500 40H12.500z") + fl("M13 11.500H35.500V17L27.500 23.500H20.500L27.500 17H13z", "#f4811f") + fl("M20.300 28H27.200L25.500 37.500H20.300z", "#ee2526") + fl("M9.200 23.300H38.800L38.100 28.500H9.900z", "#00824a") + text("ELEVEn", 24, 25.900, 23, 3.600)),
    "wawa": ("#c8102e", lines("Wawa", font=ITAL)),
    "sheetz": ("#a6192e", lines("SHEETZ", fill="#ffc72c", font=ITAL)),
    "circlek": ("#ee2e24", dot(24, 24, 15) + fl("M17 13.500H21.800V21.800L28 13.500H34L26.500 23.200 34.500 34.500H28.500L21.800 25V34.500H17z", "#ee2e24")),
    "racetrac": ("#d2232a", lines("Race", "Trac", font=ITAL)),
    "shell": ("#fbce07", own("#dd1d21", 34)),
    "mobil": ("#ffffff", text("M", 9.500, 24, 10, 10, "#0047ba") + text("o", 18, 25.300, 7, 7.500, "#e4002b") + text("bil", 29.500, 23.500, 14, 11.500, "#0047ba")),
    "texaco": ("#e91b23", dot(24, 24, 16) + fl("M24 9.500 27.500 19.300 37.900 19.600 29.700 25.900 32.600 35.900 24 30 15.400 35.900 18.300 25.900 10.100 19.600 20.500 19.300z", "#e91b23")),
    "bp": ("#ffffff", spin("M24 5 27.500 14 24 23 20.500 14z", 12, 0, "#009900") + spin("M24 10 26.500 16 24 23 21.500 16z", 12, 15, "#99cc00") + spin("M24 14 25.800 18.500 24 24 22.200 18.500z", 12, 0, "#ffe600") + dot(24, 24, 4)),
    "sunoco": ("#ffd100", text("SUNOCO", 24, 24, 35, 10, "#1e4ca1") + fl("M30 34 42 29.500 34 37.500z", "#e4002b")),
    "citgo": ("#ffffff", fl("M24 7 39 34H9z", "#d9232a") + fl("M24 17 33.500 34H14.500z", "#f58220") + text("CITGO", 24, 38.500, 21, 5.500, "#00539f")),
    "speedway": ("#d2232a", lines("Speedway", font=ITAL)),
    # Eating out
    "starbucks": ("#006241", own(W, 37)),
    "mcdonalds": ("#da291c", own("#ffc72c", 31)),
    "dunkin": ("#ffffff", text("DUNKIN", 22, 24, 34, 13, "#ff671f") + fl("M40.500 18.800H43.500L42.300 23.300H40.500z", "#da1884")),
    "tacobell": ("#702082", own(W, 34)),
    "papajohns": ("#00563f", lines("PAPA", "JOHNS")),
    "littlecaesars": ("#ff6000", lines("Little", "Caesars")),
    "raisingcanes": ("#c8102e", lines("Raising", "Cane's", fill="#ffe14d", font=ITAL)),
    "zaxbys": ("#1b365d", lines("Zaxby's", font=ITAL)),
    "bojangles": ("#ffc72c", lines("Bo", "jangles", fill="#c8102e", font=ITAL)),
    "shakeshack": ("#1a1a1a", fl("M12 20C12 14 17 11 24 11S36 14 36 20zM12 32H36V34C36 36 34.500 37 32.500 37H15.500C13.500 37 12 36 12 34z", "#6fbe44") + st("M11.500 26C14 23.500 17 28.500 20 26S26 23.500 28.500 26 34 28.500 36.500 26", 2.800, "#6fbe44", 'stroke-linecap="round" ')),
    "whataburger": ("#ff7900", st("M8 14 16.500 35 24 17 31.500 35 40 14", 6, W, 'stroke-linejoin="round" ')),
    "culvers": ("#00468b", lines("Culver's", font="montserrat-latin-700-italic")),
    "innout": ("#ffffff", text("IN-N-OUT", 24, 20, 36, 9, "#d3242c", ITAL) + fl("M9 27H35V23.800L42 29.500 35 35.200V32H14V37.500H9z", "#ffc72c")),
    "sonic": ("#0b58a8", fl("M6 24 14 13H34L42 24 34 35H14z", "#ffe14d") + fl("M8.500 24 15.200 15H32.800L39.500 24 32.800 33H15.200z", "#e4002b") + text("SONIC", 24, 24, 24, 8, font=ITAL)),
    "arbys": ("#d71921", fl("M8.500 33.500C6 33.500 6 30 8.500 30 11.500 30 12 27.500 12 23.500 12 14 17 9 24 9S36 14 36 23.500C36 27.500 36.500 30 39.500 30 42 30 42 33.500 39.500 33.500 35 33.500 32.500 30.500 32.500 24 32.500 16 29 12.500 24 12.500S15.500 16 15.500 24C15.500 30.500 13 33.500 8.500 33.500z") + text("Arby's", 24, 25.500, 15.500, 7, font=SLAB)),
    "jerseymikes": ("#0b3b8c", lines("Jersey", "Mike's", font=ITAL)),
    "jimmyjohns": ("#111111", lines("JIMMY", "JOHN'S", fill="#ffffff")),
    "texasroadhouse": ("#6d1f1f", lines("TEXAS", "ROAD", "HOUSE", font=SLAB, fill="#ffd36b")),
    "crackerbarrel": ("#5b2c0c", lines("Cracker", "Barrel", fill="#ffc72c", font=SLAB)),
    "ihop": ("#0072ce", text("ihop", 24, 22, 32, 14) + st("M15.500 34.500Q24 40 32.500 34.500", 2.800, "#ff4545", 'stroke-linecap="round" ')),
    "dennys": ("#ffd200", fl("M6 24 16 10H32L42 24 32 38H16z", "#ffd200") + text("Denny's", 24, 24, 35, 12, "#d4001a", ITAL)),
    "applebees": ("#c8102e", lines("Apple", "bee's", font=SLAB)),
    "chilis": ("#c8102e", lines("chili's", font=ITAL)),
    "buffalowildwings": ("#ffc600", lines("BUFFALO", "WILD", "WINGS", fill="#111111")),
    "outback": ("#9b1b1f", lines("OUTBACK")),
    "cheesecakefactory": ("#5a3317", lines("Cheese", "cake", "Factory", fill="#f3d9a4", font=SLAB)),
    "crumbl": ("#ffb9cd", lines("crumbl", fill="#111111")),
    "postmates": ("#ffdf18", own("#111111", 32)),
    "grubhub": ("#f63440", own(W, 34)),
    "cocacola": ("#e61d2b", own(W, 38)),
    # Clothes, beauty, home
    "gap": ("#0b1f4f", text("GAP", 24, 24, 31, 16, font=SLAB)),
    "macys": ("#e21a2c", own(W, 31)),
    "marshalls": ("#004b8d", lines("Marshalls", font="montserrat-latin-700-italic")),
    "nike": ("#111111", own(W, 34)),
    "adidas": ("#000000", own(W, 31)),
    "underarmour": ("#1d1d1d", own(W, 34)),
    "puma": ("#111111", own(W, 34)),
    "newbalance": ("#cf0a2c", own(W, 34)),
    "hm": ("#ffffff", own("#e50010", 32)),
    "zara": ("#000000", own(W, 36)),
    "shein": ("#000000", lines("SHEIN")),
    "victoriassecret": ("#e6a3b6", lines("VICTORIA'S", "SECRET", fill="#111111", font=SLAB)),
    "bathandbodyworks": ("#1d4f91", lines("Bath &", "Body", "Works", font=SLAB)),
    "sephora": ("#000000", fl("M29.500 8.500C20 11.500 15.500 15.500 16.500 20 17.500 24.500 27.500 25.500 27.500 30.500 27.500 34.500 23 37.500 18 40 29 38.500 34 33.500 33 28 32 22.500 22 21.500 21.800 16.800 21.700 13.500 25 11 29.500 8.500z")),
    "dickssportinggoods": ("#006554", lines("DICK'S")),
    "academysports": ("#0055a5", lines("Academy", font=ITAL)),
    "rei": ("#1d3b2a", lines("REI")),
    "hobbylobby": ("#f26a21", lines("HOBBY", "LOBBY")),
    "michaels": ("#cf1f2e", lines("Michaels", font=SLAB)),
    "joann": ("#00843d", lines("JOANN")),
    "petco": ("#0c2c67", lines("petco", font=SEMI)),
    "petsmart": ("#ffffff", text("Pet", 24, 17.500, 20, 11, "#e4002b") + text("Smart", 24, 30.500, 30, 10.500, "#0b5cab")),
    "chewy": ("#1c49c2", lines("chewy")),
    "barnesandnoble": ("#1f3d2e", lines("BARNES", "& NOBLE", font=SLAB)),
    "gamestop": ("#111111", lines("Game", "Stop", font=ITAL)),
    "etsy": ("#f1641e", own(W, 27)),
    "samsung": ("#1428a0", own(W, 38)),
    "sony": ("#000000", own(W, 38)),
    "dell": ("#007db8", own(W, 35)),
    "hp": ("#0096d6", own(W, 34)),
    "google": ("#ffffff", '<g fill="none" stroke-width="6"><path stroke="#ea4335" d="M33.500 14.300A13.500 13.500 0 0 0 12.600 16.700"/><path stroke="#fbbc05" d="M12.600 16.700A13.500 13.500 0 0 0 12.600 31.300"/><path stroke="#34a853" d="M12.600 31.300A13.500 13.500 0 0 0 32.700 34.300"/><path stroke="#4285f4" d="M32.700 34.300A13.500 13.500 0 0 0 37.500 25H24"/></g>'),
    "googleworkspace": ("#1a73e8", lines("Google", "Work", "space", font=SEMI)),
    # Cars and getting about
    "autozone": ("#d52b1e", own(W, 38)),
    "advanceauto": ("#d6001c", lines("Advance", "Auto")),
    "napa": ("#0033a0", fl("M24 7 41.500 24 24 41 6.500 24z", "#ffc72c") + text("NAPA", 24, 24, 24, 8, "#0033a0")),
    "jiffylube": ("#c8102e", lines("Jiffy", "Lube", font=ITAL)),
    "sunpass": ("#f58220", lines("Sun", "Pass", font=ITAL)),
    "ezpass": ("#512d8b", lines("E-Z", "Pass", font=ITAL)),
    "turo": ("#121214", lines("TURO")),
    "enterprise": ("#00a664", fl("M9 10H39V38H9z", W, "") + fl("M11 12H37V36H11z", "#00a664") + text("e", 24, 24, 17, 17)),
    "budgetrentacar": ("#00539b", lines("Budget", fill="#ffffff")),
    "uhaul": ("#1b7a4b", lines("U-HAUL", fill="#ffffff", font=ITAL)),
    # Travel
    "delta": ("#0b1f3a", fl("M24 8 39 33 24 27z", "#c8102e") + fl("M24 8 9 33 24 27z", "#e51937") + fl("M7 37.500 24 30 41 37.500z", "#9b1631")),
    "norwegiancruise": ("#0b3a75", lines("NCL")),
    "celebritycruises": ("#0b1f3a", st("M10 11 38 37M38 11 10 37", 6.500) + st("M22 22 10 11", 6.500, "#7aa7d9")),
    "msccruises": ("#0b1f4a", lines("MSC")),
    "universalorlando": ("#10316b", lines("UNI", "VERSAL")),
    "marriott": ("#a70023", own(W, 34)),
    "hilton": ("#104c97", '<rect x="8" y="14" width="32" height="20" fill="none" stroke="#fff" stroke-width="1.800"/>' + text("Hilton", 24, 24, 26, 9.500, font=SEMI)),
    "ihg": ("#e55b13", lines("IHG", font=SLAB)),
    "holidayinn": ("#00704a", text("H", 24, 24, 19, 23, font="montserrat-latin-700-italic")),
    "airbnb": ("#ff385c", own(W, 32)),
    "vrbo": ("#1668e3", lines("Vrbo")),
    "expedia": ("#fddb32", own("#1f2c5c", 31)),
    "bookingcom": ("#003b95", text("B", 21, 24, 17, 21) + dot(34.500, 31.800, 3, "#00aaff")),
    "bookingdotcom": ("#003b95", text("B", 21, 24, 17, 21) + dot(34.500, 31.800, 3, "#00aaff")),
    "hotelscom": ("#ef3346", own(W, 32)),
    "hotelsdotcom": ("#ef3346", own(W, 32)),
    "tripadvisor": ("#34e0a1", own("#0b1b14", 34)),
    # Paying and sending
    "square": ("#111111", own(W, 28)),
    "zelle": ("#6d1ed4", own(W, 31)),
    "afterpay": ("#b2fce4", own("#111111", 30)),
    "klarna": ("#ffa8cd", own("#0b051d", 28)),
    "applepay": ("#000000", own(W, 37)),
    "creditkarma": ("#008600", lines("credit", "karma")),
    "westernunion": ("#ffdd00", own("#111111", 34)),
    # Post, tickets and the rest
    "dhl": ("#ffcc00", text("DHL", 24, 24, 34, 12, "#d40511", ITAL) + fl("M4 25.300H12V26.600H4zM36 25.300H44V26.600H36z", "#d40511")),
    "seatgeek": ("#ff5b49", own(W, 31)),
    "eventbrite": ("#f05537", own(W, 29)),
    "fandango": ("#ff7300", own(W, 33)),
    "amc": ("#d6001c", text("amc", 24, 22.500, 33, 13) + text("THEATRES", 24, 34, 26, 4.500)),
    "regal": ("#0b1f3a", lines("REGAL", fill="#f7a600")),
    "zillow": ("#006aff", own(W, 31)),
    "yelp": ("#d32323", own(W, 31)),
    "kickstarter": ("#05ce78", own(W, 29)),
    "hey": ("#5522fa", own(W, 32)),
    "tesco": ("#00539f", own(W, 38)),
    "lidl": ("#0050aa", dot(24, 24, 17.500, "#fff000") + st("M24 7.700A16.300 16.300 0 1 0 24 40.300 16.300 16.300 0 1 0 24 7.700z", 2.400, "#e60a14") + text("LiDL", 24, 24, 24, 11, "#0050aa")),
    # Phone, internet and television
    "cox": ("#003e7e", lines("COX", font=ITAL)),
    "starlink": ("#0b0b0b", '<ellipse cx="24" cy="24" rx="15.500" ry="15.500" fill="none" stroke="#fff" stroke-width="2"/>' + st("M13 34C21 31 32 22 37.500 12", 2.600) + st("M13.500 17 33.500 37", 2.600)),
    "googlefiber": ("#ffffff", text("G", 24, 24, 23, 24, "#4285f4", SEMI) + dot(37, 11, 2.600, "#ea4335")),
    "geico": ("#0a4c8b", lines("GEICO")),
    "statefarm": ("#e22925", "".join('<ellipse cx="24" cy="%s" rx="8.500" ry="5.600" fill="none" stroke="#fff" stroke-width="2.600" transform="rotate(%s 24 24)"/>' % (15, a) for a in (0, 120, 240))),
    "travelers": ("#e01719", st("M8 25A16 16 0 0 1 40 25z", 3, W, 'stroke-linejoin="round" ') + fl("M8 25A16 16 0 0 1 40 25z") + st("M24 9V37Q24 40.500 20.500 40.500T17 37", 3, W, 'stroke-linecap="round" ')),
    "bluecross": ("#0072ce", fl("M19 7.500H29V19H40.500V29H29V40.500H19V29H7.500V19H19z") + fl("M21.500 21.500H26.500V26.500H21.500z", "#0072ce")),
    "fpl": ("#0072b9", spin("M22 10.500 24 4.500 26 10.500z", 12, 0, "#ffc72c") + dot(24, 24, 13) + text("FPL", 24, 24, 20, 9, "#0072b9")),
    # In more than one colour, or larger, than their one-colour mark
    "mastercard": ("#ffffff", dot(17.500, 24, 11.500, "#eb001b") + dot(30.500, 24, 11.500, "#f79e1b") + fl("M24 14.500A11.500 11.500 0 0 1 24 33.500 11.500 11.500 0 0 1 24 14.500z", "#ff5f00")),
    "coinbase": ("#0052ff", dot(24, 24, 15) + dot(24, 24, 8.500, "#0052ff") + fl("M29 20.500H41V27.500H29z", "#0052ff")),
    "venmo": ("#008cff", fl("M33 11C34.200 13 34.700 15 34.700 17.500 34.700 25 28.300 33.500 23.200 38H13.700L10 13.800 18.500 13 20.700 29.500C22.800 26 25.300 20.500 25.300 16.800 25.300 14.800 25 13.400 24.400 12.300z")),
    "ford": ("#ffffff", own("#00095b", 38)),
    "chevrolet": ("#111111", fl("M18 17.500H31L30 21H42L38.500 27.500H29.500L28.500 31H16L17 27.500H6L9.500 21H17z", "#d9a83c", 'stroke="#f5e3b0" stroke-width="1.200" ')),
    "audi": ("#111111", own(W, 36)),
    "visa": ("#1a1f71", own(W, 35)),
    "goldmansachs": ("#7399c6", own("#0b1b2b", 34)),
    "bmw": ("#ffffff", dot(24, 24, 19, "#111111") + dot(24, 24, 12.500) + fl("M24 24V12.500A11.500 11.500 0 0 0 12.500 24zM24 24V35.500A11.500 11.500 0 0 0 35.500 24z", "#1c69d4") + text("BMW", 24, 8.500, 14, 3.800)),
    "subaru": ("#013c74", own(W, 36)),
    "blackrock": ("#000000", lines("Black", "Rock")),
    "becu": ("#c8102e", lines("BECU")),
    "nelnet": ("#00467f", lines("nelnet")),
    "ubs": ("#e60000", lines("UBS", font=SLAB)),
    "firstnational": ("#006747", lines("FNBO")),
    "frostbank": ("#003a70", lines("Frost", font=SLAB)),
    "principal": ("#0076cf", lines("Principal", font=SEMI)),
    "varo": ("#6b2fd9", lines("Varo", font=SEMI)),
    "burlington": ("#c8102e", lines("Burl", "ington", font=SEMI)),
    "ross": ("#0072ce", text("ROSS", 24, 21.500, 32, 13) + text("DRESS FOR LESS", 24, 33, 29, 4)),
    "nordstrom": ("#111111", lines("NORD", "STROM", font=SEMI)),
    "jcpenney": ("#c8102e", lines("JCP")),
    "homegoods": ("#c8102e", lines("Home", "Goods")),
    "tjmaxx": ("#c8102e", lines("T.J.", "maxx", font=ITAL)),
    "meijer": ("#d5001c", lines("meijer", font=SEMI)),
    "heb": ("#e1251b", text("H-E-B", 24, 24, 35, 14)),
    "wegmans": ("#1a1a1a", lines("Wegmans", font=SLAB)),
    "wayfair": ("#7b189f", lines("wayfair", font=SEMI)),
    # Paid software and the free programs that stand in for it (docs/Free Software.md).
    "solidworks": ("#da291c", lines("SW", font=ITAL)),
    "adobelightroom": ("#001e36", lines("Lr", fill="#31a8ff", font=SEMI)),
    "adobeaudition": ("#00005b", lines("Au", fill="#9999ff", font=SEMI)),
    "parallelsdesktop": ("#e4002b", lines("II")),
    "camtasia": ("#00a76f", lines("C")),
    "cleanmymac": ("#d63f9a", lines("Clean", "MyMac", font=SEMI)),
    "lucidchart": ("#f96b13", lines("Lucid", font=SEMI)),
    "sibelius": ("#111111", lines("Sibelius", font=SLAB)),
    "librecad": ("#1b6ca8", lines("Libre", "CAD", font=SEMI)),
    "sweethome3d": ("#4181c3", lines("Sweet", "Home 3D", font=SEMI)),
    "scribus": ("#1b4f8f", lines("Scribus", font=SEMI)),
    "darktable": ("#2a2a2a", lines("dark", "table", font=SEMI)),
    "utmapp": ("#4e72fe", lines("UTM")),
    "pearcleaner": ("#6aa84f", lines("Pear", "cleaner", font=SEMI)),
    "buzztranscribe": ("#ffc83d", lines("Buzz", fill="#111111", font=SEMI)),
    "harperwriting": ("#f2b84b", lines("Harper", fill="#111111", font=SEMI)),
    # Pests, pets, eating out, travel and the rest of the usual payees: their name on their colour, where no open
    # collection has the shape (logomarks.json).
    "terminix": ("#00704a", lines("TERMINIX")),
    "orkin": ("#c8102e", lines("ORKIN", font=SLAB)),
    "rentokil": ("#e2001a", lines("Rentokil", font=SEMI)),
    "trugreen": ("#00843d", lines("Tru", "Green", font=SEMI)),
    "rotorooter": ("#e31b23", lines("ROTO", "ROOTER", fill="#ffd100")),
    "servpro": ("#f26a21", lines("SERVPRO", fill="#0b5a2a")),
    "petland": ("#1f7a3d", lines("Petland", font=SEMI)),
    "petmeds": ("#0072bc", lines("Pet", "Meds", font=SEMI)),
    "banfield": ("#005eb8", lines("Banfield", font=SEMI)),
    "vcahospitals": ("#003a70", lines("VCA")),
    "trupanion": ("#5bb531", lines("trupanion", font=SEMI)),
    "healthypaws": ("#0099a8", lines("healthy", "paws", font=SEMI)),
    "mercuryinsurance": ("#a6192e", lines("MERCURY")),
    "erieinsurance": ("#00437b", lines("ERIE")),
    "aflac": ("#00a1e0", lines("Aflac", font=SEMI)),
    "deltadental": ("#41a928", lines("Delta", "Dental", font=SEMI)),
    "floridablue": ("#0072ce", lines("Florida", "Blue", font=SEMI)),
    "ambetter": ("#c4168f", lines("ambetter", font=SEMI)),
    "questdiagnostics": ("#3a7d34", lines("Quest", font=SEMI)),
    "labcorp": ("#0f2a47", lines("labcorp", font=SEMI)),
    "riteaid": ("#0a3a7e", lines("RITE", "AID")),
    "goodrx": ("#ffcc00", lines("Good", "Rx", fill="#111111", font=SEMI)),
    "zocdoc": ("#ffee4d", lines("Zocdoc", fill="#111111", font=SEMI)),
    "betterhelp": ("#325343", lines("better", "help", font=SEMI)),
    "warbyparker": ("#00a2e1", lines("WARBY", "PARKER")),
    "lenscrafters": ("#1b365d", lines("Lens", "Crafters", font=SEMI)),
    "wingstop": ("#006938", lines("WING", "STOP", font=ITAL)),
    "firehousesubs": ("#c8102e", lines("FIRE", "HOUSE", "SUBS", fill="#ffc72c")),
    "pollotropical": ("#f58220", lines("Pollo", "Tropical", font=SEMI)),
    "tropicalsmoothie": ("#7ab800", lines("Tropical", "Smoothie", font=SEMI)),
    "smoothieking": ("#c8102e", lines("Smoothie", "King", font=SEMI)),
    "krispykreme": ("#00693c", lines("Krispy", "Kreme", font=ITAL)),
    "timhortons": ("#c8102e", lines("Tim", "Hortons", font=ITAL)),
    "dairyqueen": ("#ee3124", lines("DQ", font=ITAL)),
    "baskinrobbins": ("#ff7bac", lines("BR", fill="#5c2e1f")),
    "coldstone": ("#a6192e", lines("COLD", "STONE")),
    "benandjerrys": ("#0079c1", lines("BEN &", "JERRY'S", font=SLAB)),
    "dutchbros": ("#003da5", lines("DUTCH", "BROS")),
    "peetscoffee": ("#3b2314", lines("Peet's", font=SLAB)),
    "pfchangs": ("#111111", lines("P.F.", "CHANG'S", font=SLAB)),
    "redlobster": ("#c8102e", lines("Red", "Lobster", font=SLAB)),
    "longhorn": ("#7b2d26", lines("LONG", "HORN", font=SLAB)),
    "tgifridays": ("#c8102e", lines("TGI", "FRIDAYS")),
    "redrobin": ("#c8102e", lines("Red", "Robin", fill="#ffd100", font=SEMI)),
    "bonefishgrill": ("#1d3c4d", lines("BONEFISH", "GRILL")),
    "carrabbas": ("#8c1d40", lines("Carrabba's", font=SLAB)),
    "davebusters": ("#f58220", lines("D&B")),
    "topgolf": ("#0032a0", lines("TOP", "GOLF")),
    "chuckecheese": ("#5c2d91", lines("CHUCK E.", "CHEESE", fill="#ffd100")),
    "sweetgreen": ("#00473c", lines("sweet", "green", fill="#e6ff55", font=SEMI)),
    "cavagrill": ("#f7941d", lines("CAVA")),
    "qdoba": ("#7b2927", lines("QDOBA")),
    "moessouthwest": ("#ffc72c", lines("MOE'S", fill="#111111")),
    "deltaco": ("#00843d", lines("DEL", "TACO")),
    "carlsjr": ("#ffc72c", lines("Carl's", "Jr.", fill="#c8102e", font=SEMI)),
    "hardees": ("#c8102e", lines("Hardee's", fill="#ffc72c", font=ITAL)),
    "jackinthebox": ("#e4002b", lines("jack", font=ITAL)),
    "steaknshake": ("#111111", lines("STEAK", "N SHAKE")),
    "pandaexpress": ("#d02b27", lines("PANDA", "EXPRESS")),
    "elpolloloco": ("#c8102e", lines("el Pollo", "Loco", fill="#ffc72c", font=SEMI)),
    "potbelly": ("#8c1d40", lines("Potbelly", font=SLAB)),
    "papamurphys": ("#c8102e", lines("Papa", "Murphy's", font=SEMI)),
    "marcospizza": ("#00843d", lines("Marco's", font=ITAL)),
    "modpizza": ("#111111", lines("MOD")),
    "insomniacookies": ("#6d2c91", lines("insomnia", "cookies", font=SEMI)),
    "nothingbundtcakes": ("#6b2c3e", lines("Nothing", "Bundt", "Cakes", font=SLAB)),
    "auntieannes": ("#00529b", lines("Auntie", "Anne's", fill="#ffc72c", font=SEMI)),
    "cinnabon": ("#00609c", lines("CINNABON")),
    "totalwine": ("#6d1a36", lines("TOTAL", "WINE")),
    "abcfinewine": ("#c8102e", lines("ABC")),
    "sedanos": ("#00843d", lines("Sedano's", font=SEMI)),
    "frescoymas": ("#e4002b", lines("Fresco", "y Mas", font=SEMI)),
    "thefreshmarket": ("#2d5b3f", lines("Fresh", "Market", font=SLAB)),
    "harristeeter": ("#00573f", lines("Harris", "Teeter", font=SLAB)),
    "gianteagle": ("#c8102e", lines("Giant", "Eagle", font=SEMI)),
    "shoprite": ("#ffd100", lines("Shop", "Rite", fill="#c8102e", font=SEMI)),
    "hyvee": ("#c8102e", lines("Hy-Vee", font=SEMI)),
    "winco": ("#00693c", lines("WinCo", font=SEMI)),
    "ralphs": ("#c8102e", lines("Ralphs", font=SEMI)),
    "vons": ("#c8102e", lines("VONS")),
    "kingsoopers": ("#c8102e", lines("King", "Soopers", font=SEMI)),
    "hmart": ("#c8102e", lines("H MART")),
    "thrivemarket": ("#11453b", lines("Thrive", "Market", font=SEMI)),
    "butcherbox": ("#111111", lines("Butcher", "Box", font=SEMI)),
    "gopuff": ("#00a4ff", lines("gopuff", font=SEMI)),
    "shipt": ("#00a87e", lines("Shipt", font=SEMI)),
    "bedbathbeyond": ("#1c4595", lines("BED BATH", "& BEYOND")),
    "crateandbarrel": ("#111111", lines("Crate&", "Barrel", font=SEMI)),
    "westelm": ("#111111", lines("west", "elm", font=SEMI)),
    "potterybarn": ("#4a5a4a", lines("POTTERY", "BARN", font=SLAB)),
    "williamssonoma": ("#2c4a3e", lines("WILLIAMS", "SONOMA", font=SLAB)),
    "ashleyfurniture": ("#f37021", lines("ASHLEY")),
    "roomstogo": ("#c8102e", lines("ROOMS", "TO GO")),
    "cityfurniture": ("#111111", lines("CITY")),
    "lazboy": ("#003a70", lines("LA-Z-BOY")),
    "mattressfirm": ("#c8102e", lines("Mattress", "Firm", font=SEMI)),
    "containerstore": ("#00407a", lines("Container", "Store", font=SEMI)),
    "flooranddecor": ("#c8102e", lines("FLOOR &", "DECOR")),
    "sherwinwilliams": ("#0069af", lines("Sherwin", "Williams", font=SEMI)),
    "northerntool": ("#c8102e", lines("NORTHERN", "TOOL")),
    "truevalue": ("#c8102e", lines("True", "Value", font=SEMI)),
    "bhphoto": ("#7a0019", lines("B&H")),
    "abercrombie": ("#0f1f3d", lines("A&F", font=SLAB)),
    "bananarepublic": ("#111111", lines("BANANA", "REPUBLIC")),
    "jcrew": ("#111111", lines("J.CREW", font=SLAB)),
    "levis": ("#c41230", lines("Levi's", font=SEMI)),
    "hollister": ("#1c2b49", lines("HOLLISTER")),
    "forever21": ("#ffe600", lines("FOREVER", "21", fill="#111111")),
    "urbanoutfitters": ("#111111", lines("URBAN", "OUTFITTERS")),
    "menswearhouse": ("#111111", lines("Men's", "Wearhouse", font=SLAB)),
    "dsw": ("#111111", lines("DSW")),
    "footlocker": ("#c8102e", lines("Foot", "Locker", font=SEMI)),
    "famousfootwear": ("#c8102e", lines("FAMOUS", "footwear", font=SEMI)),
    "crocs": ("#6cb33f", lines("crocs", font=SEMI)),
    "birkenstock": ("#003f87", lines("BIRKEN", "STOCK")),
    "patagoniaclothing": ("#1f2a44", lines("patagonia", font=SEMI)),
    "michaelkors": ("#111111", lines("MK")),
    "katespade": ("#00a878", lines("kate", "spade", font=SEMI)),
    "tiffany": ("#81d8d0", lines("TIFFANY", "& CO.", fill="#111111", font=SLAB)),
    "zales": ("#1c355e", lines("ZALES")),
    "kayjewelers": ("#7a0e2a", lines("KAY", font=SLAB)),
    "bassproshops": ("#00543c", lines("BASS PRO", "SHOPS", fill="#ffc72c")),
    "cabelas": ("#00573f", lines("Cabela's", fill="#ffc72c", font=SLAB)),
    "westmarine": ("#003a70", lines("West", "Marine", font=SEMI)),
    "guitarcenter": ("#c8102e", lines("Guitar", "Center", font=SEMI)),
    "hottopic": ("#111111", lines("HOT", "TOPIC", fill="#e4002b")),
    "buildabear": ("#0072ce", lines("Build-", "A-Bear", fill="#ffd100", font=SEMI)),
    "biglots": ("#f26522", lines("BIG", "LOTS")),
    "ollies": ("#c8102e", lines("Ollie's", fill="#ffd100", font=SEMI)),
    "qvc": ("#111111", lines("QVC")),
    "poshmark": ("#7f0353", lines("Posh", "mark", font=SEMI)),
    "mercari": ("#6474ff", lines("mercari", font=SEMI)),
    "depop": ("#ff2300", lines("depop", font=SEMI)),
    "offerup": ("#00ab80", lines("Offer", "Up", font=SEMI)),
    "xcorp": ("#000000", lines("X")),
    "bumble": ("#ffc629", lines("bumble", fill="#111111", font=SEMI)),
    "citynational": ("#0a4d8c", lines("City", "National", font=SEMI)),
    "bankunited": ("#00577d", lines("Bank", "United", font=SEMI)),
    "amerant": ("#1c3f94", lines("amerant", font=SEMI)),
    "spacecoast": ("#003a70", lines("SPACE", "COAST")),
    "seacoastbank": ("#00539b", lines("Seacoast", font=SEMI)),
    "princesscruises": ("#00205b", lines("PRINCESS")),
    "hollandamerica": ("#0b1f41", lines("Holland", "America", font=SEMI)),
    "costacruises": ("#ffd100", lines("Costa", fill="#003a8c", font=ITAL)),
    "virginvoyages": ("#c8102e", lines("Virgin", "Voyages", font=SEMI)),
    "cunard": ("#8c1d2f", lines("CUNARD", font=SLAB)),
    "brightline": ("#ffd100", lines("bright", "line", fill="#111111", font=SEMI)),
    "amtrak": ("#00537e", lines("AMTRAK")),
    "greyhound": ("#0b3e74", lines("GREY", "HOUND", font=ITAL)),
    "flixbus": ("#73d700", lines("FLiX", "BUS", font=SEMI)),
    "sixt": ("#ff5f00", lines("SIXT")),
    "alamorent": ("#00549f", lines("Alamo", fill="#ffd100", font=SEMI)),
    "nationalcar": ("#006a4d", lines("National", font=SEMI)),
    "dollarcar": ("#c8102e", lines("DOLLAR", fill="#ffd100")),
    "thriftycar": ("#0072ce", lines("Thrifty", font=SEMI)),
    "zipcar": ("#00a443", lines("zipcar", font=SEMI)),
    "wyndham": ("#0072ce", lines("WYNDHAM")),
    "choicehotels": ("#003a70", lines("CHOICE")),
    "motel6": ("#003da5", lines("6", fill="#ff3b30")),
    "laquinta": ("#00685e", lines("La", "Quinta", font=SEMI)),
    "hamptoninn": ("#00529b", lines("Hampton", font=SEMI)),
    "fourseasons": ("#111111", lines("FOUR", "SEASONS", font=SLAB)),
    "hardrock": ("#5b2d1f", lines("Hard", "Rock", fill="#ffc72c", font=SLAB)),
    "priceline": ("#0068ef", lines("price", "line", font=SEMI)),
    "kayak": ("#ff690f", lines("KAYAK")),
    "travelocity": ("#0b5fae", lines("travel", "ocity", font=SEMI)),
    "agoda": ("#5392f9", lines("agoda", font=SEMI)),
    "latamairlines": ("#1b0088", lines("LATAM")),
    "breezeairways": ("#1a2b6d", lines("breeze", font=SEMI)),
    "aveloair": ("#5b2d90", lines("avelo", fill="#ffd400", font=SEMI)),
    "hawaiianairlines": ("#413691", lines("HAWAIIAN")),
    "seaworld": ("#0072ce", lines("Sea", "World", font=SEMI)),
    "buschgardens": ("#00693c", lines("Busch", "Gardens", font=SEMI)),
    "sixflags": ("#c8102e", lines("Six", "Flags", font=SEMI)),
    "cinemark": ("#a6192e", lines("CINE", "MARK")),
    "cinepolis": ("#003a8c", lines("Cine", "polis", fill="#ffd100", font=SEMI)),
    "livenation": ("#e21836", lines("LIVE", "NATION")),
    "vividseats": ("#e0005e", lines("vivid", "seats", font=SEMI)),
    "draftkings": ("#111111", lines("DRAFT", "KINGS", fill="#61b510")),
    "fanduel": ("#0070eb", lines("FAN", "DUEL")),
    "bucees": ("#ffd100", lines("Buc-ee's", fill="#c8102e", font=SEMI)),
    "quiktrip": ("#c8102e", lines("QT")),
    "pilotflyingj": ("#c8102e", lines("PILOT", fill="#ffd100")),
    "lovestravel": ("#ffd100", lines("Love's", fill="#c8102e", font=SEMI)),
    "valero": ("#00677f", lines("VALERO", fill="#ffd100")),
    "conoco": ("#c8102e", lines("CONOCO")),
    "murphyusa": ("#0033a0", lines("MURPHY", "USA")),
    "chargepoint": ("#ff7f32", lines("charge", "point", font=SEMI)),
    "electrifyamerica": ("#0a1f44", lines("electrify", "america", fill="#2be5b0", font=SEMI)),
    "evgo": ("#0a4bff", lines("EVgo", font=SEMI)),
    "firestone": ("#c8102e", lines("Firestone", font=SEMI)),
    "goodyear": ("#004b8d", lines("GOOD", "YEAR", fill="#ffd100", font=ITAL)),
    "discounttire": ("#c8102e", lines("DISCOUNT", "TIRE")),
    "pepboys": ("#003a8c", lines("PEP", "BOYS")),
    "tireskingdom": ("#003a8c", lines("TIRE", "KINGDOM")),
    "meineke": ("#111111", lines("meineke", fill="#ffd100", font=SEMI)),
    "valvoline": ("#003a8c", lines("Valvoline", font=SEMI)),
    "mistercarwash": ("#0072ce", lines("MISTER", "CAR WASH")),
    "aaaclub": ("#00529b", lines("AAA")),
    "dominionenergy": ("#0f4d92", lines("Dominion", "Energy", font=SEMI)),
    "georgiapower": ("#c8102e", lines("Georgia", "Power", font=SEMI)),
    "comed": ("#6b2c91", lines("ComEd", font=SEMI)),
    "southerncaledison": ("#00664f", lines("SCE")),
    "entergy": ("#c8102e", lines("Entergy", font=SEMI)),
    "tecoenergy": ("#0072ce", lines("TECO")),
    "breezeline": ("#00263e", lines("breeze", "line", font=SEMI)),
    "cricketwireless": ("#60a630", lines("cricket", font=SEMI)),
    "straighttalk": ("#b5e61d", lines("Straight", "Talk", fill="#111111", font=SEMI)),
    "tracfone": ("#0067b1", lines("Tracfone", font=SEMI)),
    "consumercellular": ("#00539b", lines("Consumer", "Cellular", font=SEMI)),
    "taskrabbit": ("#0d7a5f", lines("Task", "rabbit", font=SEMI)),
    "carecom": ("#17335a", lines("care", ".com", font=SEMI)),
    "kindercare": ("#c8102e", lines("Kinder", "Care", font=SEMI)),
    "brighthorizons": ("#00693c", lines("Bright", "Horizons", font=SEMI)),
    "kumon": ("#5bc2e7", lines("KUMON")),
    "chegg": ("#eb7100", lines("Chegg", font=SEMI)),
    "greatclips": ("#c8102e", lines("Great", "Clips", font=SEMI)),
    "supercuts": ("#c8102e", lines("SUPER", "CUTS")),
    "sportclips": ("#c8102e", lines("SPORT", "CLIPS")),
    "haircuttery": ("#111111", lines("Hair", "Cuttery", font=SEMI)),
    "massageenvy": ("#5b2c7e", lines("massage", "envy", font=SEMI)),
    "europeanwax": ("#7b1f3a", lines("european", "wax", font=SEMI)),
    "ymca": ("#0060af", lines("YMCA")),
    "goldsgym": ("#ffd100", lines("GOLD'S", "GYM", fill="#111111")),
    "24hourfitness": ("#c8102e", lines("24")),
    "lifetimefitness": ("#111111", lines("LIFE", "TIME")),
    "f45": ("#003a70", lines("F45")),
    "purebarre": ("#c8102e", lines("pure", "barre", font=SEMI)),
    "clubpilates": ("#0099d8", lines("CLUB", "PILATES")),
    "youfit": ("#7ac143", lines("YouFit", font=SEMI)),
    "extraspace": ("#78be20", lines("Extra", "Space", font=SEMI)),
    "cubesmart": ("#c8102e", lines("Cube", "Smart", font=SEMI)),
    "turbotax": ("#d52b1e", lines("turbo", "tax", font=SEMI)),
    "hrblock": ("#14aa40", lines("H&R")),
    "freetaxusa": ("#0b3c7a", lines("FreeTax", "USA", font=SEMI)),
    "taxact": ("#0072ce", lines("TaxAct", font=SEMI)),
    "freshbooks": ("#0075dd", lines("Fresh", "Books", font=SEMI)),
    "rocketmoney": ("#e0202b", lines("Rocket", "Money", font=SEMI)),
    "legalzoom": ("#2b6cb0", lines("Legal", "Zoom", font=SEMI)),
    "experian": ("#26478d", lines("experian", font=SEMI)),
    "transunion": ("#00a6ca", lines("Trans", "Union", font=SEMI)),
    "lifelock": ("#ffd100", lines("Life", "Lock", fill="#111111", font=SEMI)),
    "mondaycom": ("#6161ff", lines("monday", font=SEMI)),
    "goodwill": ("#00539f", lines("good", "will", font=SEMI)),
    "salvationarmy": ("#c8102e", lines("SALVATION", "ARMY")),
    "stjude": ("#c8102e", lines("St.", "Jude", font=SEMI)),
    "unicef": ("#1cabe2", lines("unicef", font=SEMI)),
    "gog": ("#86328a", lines("GOG")),
    "blizzard": ("#0a6cce", lines("BLIZZARD", font=ITAL)),
    "fanatics": ("#c8102e", lines("Fanatics", font=SEMI)),
    "hasbro": ("#0072ce", lines("Hasbro", font=SEMI)),
    "funko": ("#111111", lines("FUNKO")),
    "pbs": ("#2638c4", lines("PBS")),
    "kobo": ("#bf0000", lines("kobo", font=SEMI)),
    "booksamillion": ("#c8102e", lines("BAM!")),
    "thriftbooks": ("#1b6b62", lines("Thrift", "Books", font=SEMI)),
    "remitly": ("#1b3a6b", lines("remitly", font=SEMI)),
    "xoom": ("#4a2d8f", lines("xoom", font=SEMI)),
    "brinks": ("#003a70", lines("BRINKS")),
    "sallybeauty": ("#c8102e", lines("Sally", "Beauty", font=SEMI)),
    "yankeecandle": ("#7b1f3a", lines("YANKEE", "CANDLE", font=SLAB)),
    "partycity": ("#00a3e0", lines("Party", "City", font=SEMI)),
    "spirithalloween": ("#f58220", lines("SPIRIT", fill="#111111")),
    "shutterfly": ("#f1602c", lines("Shutter", "fly", font=SEMI)),
    "vistaprint": ("#0a1f33", lines("VISTA", "PRINT")),
    "ecobee": ("#2b7a4b", lines("ecobee", font=SEMI)),
    "brinkshome": ("#0a2c5c", lines("Brinks", "Home", font=SEMI)),
    "greenchef": ("#1f6b3a", lines("Green", "Chef", font=SEMI)),
    "cookunity": ("#ffc83d", lines("Cook", "Unity", fill="#111111", font=SEMI)),
    "nespresso": ("#111111", lines("NESPRESSO")),
    "keurig": ("#6c1d45", lines("KEURIG")),
    "stitchfix": ("#0e6e6e", lines("STITCH", "FIX")),
    "renttherunway": ("#111111", lines("RTR")),
    "ipsy": ("#ff3e8a", lines("ipsy", font=SEMI)),
    "drsquatch": ("#5a3a22", lines("Dr.", "Squatch", font=SEMI)),
    "manscaped": ("#111111", lines("MAN", "SCAPED")),
    "allbirds": ("#212a2f", lines("allbirds", font=SEMI)),
    "bombas": ("#0a2540", lines("BOMBAS")),
    "skims": ("#c6a893", lines("SKIMS", fill="#111111")),
    "fabletics": ("#111111", lines("Fabletics", font=SEMI)),
    "gymshark": ("#111111", lines("GYM", "SHARK")),
    "aloyoga": ("#111111", lines("alo", font=SEMI)),
    "vuori": ("#1f2937", lines("vuori", font=SEMI)),
    "athleta": ("#5b2c5e", lines("ATHLETA")),
    "homeserve": ("#c8102e", lines("Home", "Serve", font=SEMI)),
    "americanhomeshield": ("#003a70", lines("AHS")),
    "sunrun": ("#004dff", lines("sunrun", font=SEMI)),
    "culligan": ("#0054a6", lines("Culligan", font=SEMI)),
    "readyrefresh": ("#00a3e0", lines("Ready", "Refresh", font=SEMI)),
    "zephyrhills": ("#0067b1", lines("Zephyr", "hills", font=SEMI)),
    "anylist": ("#2f80ed", lines("Any", "List", font=SEMI)),
    "homey": ("#111111", lines("homey", font=SEMI)),
    "craigslist": ("#5a0eb4", lines("craigs", "list", font=SEMI)),
    "runwayml": ("#111111", lines("runway", font=SEMI)),
    "limescooter": ("#00dd00", lines("Lime", fill="#111111", font=SEMI)),
    # Truly Nolen's round badge: its yellow car's mouse ears over the name, a tail beside it.
    "trulynolen": ("#1b1b1b", dot(24, 24, 20.600, "#fbdd1c") + dot(18.200, 14.200, 5.800, "#111111") + dot(29.800, 14.200, 5.800, "#111111") + text("TRULY", 24, 24.200, 25, 7, "#d8261c") + text("NOLEN", 24, 32.200, 25, 7, "#d8261c") + st("M35.500 25c4 5 1.500 14.500-8.500 13", 1.600, "#111111")),
    "petsupermarket": ("#ffffff", text("Pet", 15, 24, 17, 15, "#e0a126", SEMI) + text("Super", 34.200, 20, 16, 6, "#8a4b12", SEMI) + text("market", 34.200, 27.500, 17.500, 6, "#8a4b12", SEMI)),
}

# Shops and bills logos.ts has as letters: their names, on the colour and in the ink they have there. A real logo
# fetched for one takes this one's place.
SHOPS = {
   
    "lemonade": ["Lemon", "ade"], "libertymutual": ["Liberty", "Mutual"], "nationwide": ["Nation", "wide"],
    "farmers": ["FARMERS"], "aetna": ["aetna"],
    "unitedhealthcare": ["United", "Health", "care"], "kaiser": ["KAISER", "PERMANENTE"], "humana": ["Humana"], "anthem": ["Anthem"],
    "optimum": ["optimum"], "centurylink": ["Century", "Link"], "pge": ["PG&E"],
    "coned": ["con", "Edison"], "slingtv": ["sling"], "directv": ["DIRECTV"], "philo": ["philo"],
}
SHOPS_SLAB: set[str] = set()

# Brands logos.ts has already are drawn over; these are new: their names, and what kind of account they are.
# A name that is also a word (or a person's) carries its kind, so "Dave" is a friend and "Dave Bank" the bank.
NEW = {
    "bank": "becu:BECU alliant:Alliant penfed:PenFed axos:Axos varo:Varo current:Current_Bank dave:Dave_Bank greendot:Green_Dot greenlight:Greenlight comerica:Comerica zions:Zions_Bank flagstar:Flagstar firstcitizens:First_Citizens firsthorizon:First_Horizon webster:Webster_Bank synovus:Synovus popular:Popular_Bank valleybank:Valley_Bank mercury:Mercury_Bank novo:Novo_Bank bluevine:Bluevine schoolsfirst:SchoolsFirst golden1:Golden_1 firsttech:First_Tech dcu:DCU americafirst:America_First mountainamerica:Mountain_America suncoast:Suncoast vystar:VyStar secu:SECU jpmorgan:J.P._Morgan healthequity:HealthEquity hsabank:HSA_Bank optumbank:Optum_Bank lively:Lively_HSA netspend:Netspend firstnational:FNBO oldnational:Old_National bokfinancial:BOK_Financial frostbank:Frost_Bank eastwest:East_West_Bank salliemae:Sallie_Mae navient:Navient aidvantage:Aidvantage studentaid:Student_Aid earnest:Earnest_Loans upstart:Upstart lightstream:LightStream lendingclub:LendingClub prosper:Prosper_Loans onemain:OneMain freedommortgage:Freedom_Mortgage pennymac:Pennymac loandepot:loanDepot newrez:Newrez carvana:Carvana carmax:CarMax gmfinancial:GM_Financial",
    "card": "creditone:Credit_One bilt:Bilt missionlane:Mission_Lane breadfinancial:Bread_Financial carecredit:CareCredit sezzle:Sezzle upgrade:Upgrade_Card",
    "investment": "stash:Stash_Invest m1finance:M1_Finance tastytrade:tastytrade voya:Voya principal:Principal_Financial johnhancock:John_Hancock lincolnfinancial:Lincoln_Financial transamerica:Transamerica fundrise:Fundrise blackrock:BlackRock invesco:Invesco americanfunds:American_Funds franklintempleton:Franklin_Templeton lplfinancial:LPL_Financial raymondjames:Raymond_James ubs:UBS stifel:Stifel northwesternmutual:Northwestern_Mutual newyorklife:New_York_Life massmutual:MassMutual equitable:Equitable_Financial corebridge:Corebridge guideline:Guideline_401(k) moomoo:moomoo treasurydirect:TreasuryDirect thriftsavingsplan:Thrift_Savings_Plan ledger:Ledger_Wallet",
    "": "autocad:AutoCAD autodesk:Autodesk autodeskmaya:Autodesk_Maya sketchup:SketchUp teamviewer:TeamViewer sibeliusprotools:Pro_Tools loom:Loom freecad:FreeCAD blender:Blender gimp:GIMP krita:Krita inkscape:Inkscape kdenlive:Kdenlive audacity:Audacity languagetool:LanguageTool joplin:Joplin rustdesk:RustDesk obsstudio:OBS_Studio drawio:draw.io penpot:Penpot musescore:MuseScore ardour:Ardour bruno:Bruno postman:Postman ottertranscripts:Otter.ai adobephotoshop:Adobe_Photoshop adobeillustrator:Adobe_Illustrator adobeindesign:Adobe_InDesign adobepremiere:Adobe_Premiere_Pro adobeaftereffects:Adobe_After_Effects vlcplayer:VLC solidworks:SOLIDWORKS adobelightroom:Adobe_Lightroom adobeaudition:Adobe_Audition parallelsdesktop:Parallels_Desktop camtasia:Camtasia cleanmymac:CleanMyMac lucidchart:Lucidchart sibelius:Sibelius librecad:LibreCAD sweethome3d:Sweet_Home_3D scribus:Scribus darktable:darktable utmapp:UTM pearcleaner:Pearcleaner buzztranscribe:Buzz harperwriting:Harper bose:Bose sonos:Sonos logitech:Logitech razer:Razer corsair:Corsair ubiquiti:Ubiquiti dji:DJI stockx:StockX facebook:Facebook instagram:Instagram meta:Meta snapchat:Snapchat reddit:Reddit pinterest:Pinterest whatsapp:WhatsApp telegram:Telegram tinder:Tinder britishairways:British_Airways lufthansa:Lufthansa aircanada:Air_Canada emirates:Emirates avianca:Avianca copaairlines:Copa_Airlines nationalgrid:National_Grid vonage:Vonage thumbtack:Thumbtack homeadvisor:HomeAdvisor edx:edX pluralsight:Pluralsight quickbooks:QuickBooks intuit:Intuit xero:Xero norton:Norton mcafee:McAfee malwarebytes:Malwarebytes kaspersky:Kaspersky calendly:Calendly trello:Trello atlassian:Atlassian miro:Miro replit:Replit suno:Suno elevenlabs:ElevenLabs setapp:Setapp unraid:Unraid buymeacoffee:Buy_Me_a_Coffee humblebundle:Humble_Bundle riotgames:Riot_Games activision:Activision rockstargames:Rockstar_Games pokemon:Pokemon nba:NBA mlb:MLB nhl:NHL ufc:UFC dazn:DAZN tunein:TuneIn moneygram:MoneyGram bitdefender:Bitdefender wyze:Wyze vivint:Vivint fiverr:Fiverr upwork:Upwork trezor:Trezor docusign:DocuSign datadog:Datadog kofi:Ko-fi mattel:Mattel threads:Threads northface:The_North_Face tiktok:TikTok asana:Asana airtable:Airtable gitlab:GitLab jetbrains:JetBrains grok:Grok newshosting:Newshosting onlyoffice:OnlyOffice microsoftword:Microsoft_Word microsoftexcel:Microsoft_Excel microsoftpowerpoint:Microsoft_PowerPoint microsoftoutlook:Microsoft_Outlook onedrive:OneDrive libreoffice:LibreOffice alibaba:Alibaba americaneagle:American_Eagle microcenter:Micro_Center thriftycar:Thrifty_Car_Rental npr:NPR thehartford:The_Hartford krispykreme:Krispy_Kreme timhortons:Tim_Hortons dairyqueen:Dairy_Queen baskinrobbins:Baskin_Robbins benandjerrys:Ben_&_Jerry's peetscoffee:Peet's_Coffee sweetgreen:Sweetgreen pandaexpress:Panda_Express williamssonoma:Williams_Sonoma anker:Anker gopro:GoPro skechers:Skechers vans:Vans mercari:Mercari costacruises:Costa_Cruises flixbus:FlixBus sixt:SIXT bestwestern:Best_Western kayak:KAYAK agoda:Agoda breezeairways:Breeze_Airways hawaiianairlines:Hawaiian_Airlines cinepolis:Cinepolis caseys:Casey's phillips66:Phillips_66 xcelenergy:Xcel_Energy wastemanagement:Waste_Management republicservices:Republic_Services publicstorage:Public_Storage equifax:Equifax gog:GOG hasbro:Hasbro nfl:NFL nespresso:Nespresso terminix:Terminix orkin:Orkin rentokil:Rentokil trugreen:TruGreen rotorooter:Roto-Rooter servpro:SERVPRO petland:Petland petmeds:PetMeds banfield:Banfield vcahospitals:VCA_Animal_Hospitals trupanion:Trupanion healthypaws:Healthy_Paws mercuryinsurance:Mercury_Insurance erieinsurance:Erie_Insurance aflac:Aflac deltadental:Delta_Dental floridablue:Florida_Blue ambetter:Ambetter questdiagnostics:Quest_Diagnostics labcorp:Labcorp riteaid:Rite_Aid goodrx:GoodRx zocdoc:Zocdoc betterhelp:BetterHelp warbyparker:Warby_Parker lenscrafters:LensCrafters wingstop:Wingstop firehousesubs:Firehouse_Subs pollotropical:Pollo_Tropical tropicalsmoothie:Tropical_Smoothie_Cafe smoothieking:Smoothie_King coldstone:Cold_Stone_Creamery dutchbros:Dutch_Bros pfchangs:P.F._Chang's redlobster:Red_Lobster longhorn:LongHorn_Steakhouse tgifridays:TGI_Fridays redrobin:Red_Robin bonefishgrill:Bonefish_Grill carrabbas:Carrabba's davebusters:Dave_&_Buster's topgolf:Topgolf chuckecheese:Chuck_E._Cheese cavagrill:CAVA_Grill qdoba:Qdoba moessouthwest:Moe's_Southwest_Grill deltaco:Del_Taco carlsjr:Carl's_Jr. hardees:Hardee's jackinthebox:Jack_in_the_Box steaknshake:Steak_'n_Shake elpolloloco:El_Pollo_Loco potbelly:Potbelly papamurphys:Papa_Murphy's marcospizza:Marco's_Pizza modpizza:MOD_Pizza insomniacookies:Insomnia_Cookies nothingbundtcakes:Nothing_Bundt_Cakes auntieannes:Auntie_Anne's cinnabon:Cinnabon totalwine:Total_Wine abcfinewine:ABC_Fine_Wine sedanos:Sedano's frescoymas:Fresco_y_Mas thefreshmarket:The_Fresh_Market harristeeter:Harris_Teeter gianteagle:Giant_Eagle shoprite:ShopRite hyvee:Hy-Vee winco:WinCo_Foods ralphs:Ralphs vons:Vons kingsoopers:King_Soopers hmart:H_Mart thrivemarket:Thrive_Market butcherbox:ButcherBox gopuff:Gopuff shipt:Shipt bedbathbeyond:Bed_Bath_&_Beyond crateandbarrel:Crate_&_Barrel westelm:West_Elm potterybarn:Pottery_Barn ashleyfurniture:Ashley_Furniture roomstogo:Rooms_To_Go cityfurniture:City_Furniture lazboy:La-Z-Boy mattressfirm:Mattress_Firm containerstore:The_Container_Store flooranddecor:Floor_&_Decor sherwinwilliams:Sherwin-Williams northerntool:Northern_Tool truevalue:True_Value bhphoto:B&H_Photo abercrombie:Abercrombie_&_Fitch bananarepublic:Banana_Republic jcrew:J.Crew levis:Levi's hollister:Hollister forever21:Forever_21 urbanoutfitters:Urban_Outfitters menswearhouse:Men's_Wearhouse dsw:DSW footlocker:Foot_Locker famousfootwear:Famous_Footwear crocs:Crocs birkenstock:Birkenstock patagoniaclothing:Patagonia michaelkors:Michael_Kors katespade:Kate_Spade tiffany:Tiffany_&_Co zales:Zales kayjewelers:Kay_Jewelers bassproshops:Bass_Pro_Shops cabelas:Cabela's westmarine:West_Marine guitarcenter:Guitar_Center hottopic:Hot_Topic buildabear:Build-A-Bear biglots:Big_Lots ollies:Ollie's_Bargain_Outlet qvc:QVC poshmark:Poshmark depop:Depop offerup:OfferUp xcorp:X_Corp bumble:Bumble citynational:City_National_Bank bankunited:BankUnited amerant:Amerant spacecoast:Space_Coast_Credit_Union seacoastbank:Seacoast_Bank princesscruises:Princess_Cruises hollandamerica:Holland_America virginvoyages:Virgin_Voyages cunard:Cunard brightline:Brightline amtrak:Amtrak greyhound:Greyhound alamorent:Alamo_Rent_A_Car nationalcar:National_Car_Rental dollarcar:Dollar_Rent_A_Car zipcar:Zipcar wyndham:Wyndham choicehotels:Choice_Hotels motel6:Motel_6 laquinta:La_Quinta hamptoninn:Hampton_Inn fourseasons:Four_Seasons hardrock:Hard_Rock priceline:Priceline travelocity:Travelocity latamairlines:LATAM_Airlines aveloair:Avelo_Airlines seaworld:SeaWorld buschgardens:Busch_Gardens sixflags:Six_Flags cinemark:Cinemark livenation:Live_Nation vividseats:Vivid_Seats draftkings:DraftKings fanduel:FanDuel bucees:Buc-ee's quiktrip:QuikTrip pilotflyingj:Pilot_Flying_J lovestravel:Love's_Travel_Stop valero:Valero conoco:Conoco murphyusa:Murphy_USA chargepoint:ChargePoint electrifyamerica:Electrify_America evgo:EVgo firestone:Firestone goodyear:Goodyear discounttire:Discount_Tire pepboys:Pep_Boys tireskingdom:Tire_Kingdom meineke:Meineke valvoline:Valvoline mistercarwash:Mister_Car_Wash aaaclub:AAA_Club dominionenergy:Dominion_Energy georgiapower:Georgia_Power comed:ComEd southerncaledison:Southern_California_Edison entergy:Entergy tecoenergy:TECO_Energy breezeline:Breezeline cricketwireless:Cricket_Wireless straighttalk:Straight_Talk tracfone:Tracfone consumercellular:Consumer_Cellular taskrabbit:TaskRabbit carecom:Care.com kindercare:KinderCare brighthorizons:Bright_Horizons kumon:Kumon chegg:Chegg greatclips:Great_Clips supercuts:Supercuts sportclips:Sport_Clips haircuttery:Hair_Cuttery massageenvy:Massage_Envy europeanwax:European_Wax_Center ymca:YMCA goldsgym:Gold's_Gym 24hourfitness:24_Hour_Fitness lifetimefitness:Life_Time_Fitness f45:F45_Training purebarre:Pure_Barre clubpilates:Club_Pilates youfit:YouFit extraspace:Extra_Space_Storage cubesmart:CubeSmart turbotax:TurboTax hrblock:H&R_Block freetaxusa:FreeTaxUSA taxact:TaxAct freshbooks:FreshBooks rocketmoney:Rocket_Money legalzoom:LegalZoom experian:Experian transunion:TransUnion lifelock:LifeLock mondaycom:monday.com goodwill:Goodwill salvationarmy:Salvation_Army stjude:St._Jude unicef:UNICEF blizzard:Blizzard fanatics:Fanatics funko:Funko pbs:PBS kobo:Kobo booksamillion:Books-A-Million thriftbooks:ThriftBooks remitly:Remitly xoom:Xoom brinks:Brinks sallybeauty:Sally_Beauty yankeecandle:Yankee_Candle partycity:Party_City spirithalloween:Spirit_Halloween shutterfly:Shutterfly vistaprint:Vistaprint ecobee:ecobee brinkshome:Brinks_Home greenchef:Green_Chef cookunity:CookUnity keurig:Keurig stitchfix:Stitch_Fix renttherunway:Rent_the_Runway ipsy:ipsy drsquatch:Dr._Squatch manscaped:Manscaped allbirds:Allbirds bombas:Bombas skims:SKIMS fabletics:Fabletics gymshark:Gymshark aloyoga:Alo_Yoga vuori:Vuori athleta:Athleta homeserve:HomeServe americanhomeshield:American_Home_Shield sunrun:Sunrun culligan:Culligan readyrefresh:ReadyRefresh zephyrhills:Zephyrhills anylist:AnyList homey:Homey craigslist:Craigslist runwayml:Runway_ML limescooter:Lime_Scooter trulynolen:Truly_Nolen petsupermarket:Pet_Supermarket youtubetv:YouTube_TV espnplus:ESPN+ discoveryplus:Discovery+ mgmplus:MGM+ amcplus:AMC+ britbox:BritBox shudder:Shudder criterion:Criterion_Channel curiositystream:CuriosityStream dropout:Dropout viki:Viki hidive:HIDIVE qobuz:Qobuz iheart:iHeart everand:Everand appleone:Apple_One applefitness:Apple_Fitness+ googlehome:Google_Home cursor:Cursor midjourney:Midjourney papertrail:Papertrail monarch:Monarch_Money plantoeat:Plan_to_Eat torbox:TorBox realdebrid:Real-Debrid wallstreetjournal:Wall_Street_Journal theathletic:The_Athletic economist:The_Economist bloomberg:Bloomberg theatlantic:The_Atlantic masterclass:MasterClass babbel:Babbel rosettastone:Rosetta_Stone brilliant:Brilliant blinkist:Blinkist ancestry:Ancestry weightwatchers:WeightWatchers noom:Noom myfitnesspal:MyFitnessPal oura:Oura whoop:WHOOP lafitness:LA_Fitness anytimefitness:Anytime_Fitness equinox:Equinox crunch:Crunch_Fitness orangetheory:Orangetheory simplisafe:SimpliSafe adt:ADT life360:Life360 walmartplus:Walmart+ factor:Factor blueapron:Blue_Apron homechef:Home_Chef barkbox:BarkBox dollarshaveclub:Dollar_Shave_Club figma:Figma heb:H-E-B wegmans:Wegmans foodlion:Food_Lion winndixie:Winn-Dixie sprouts:Sprouts meijer:Meijer bjs:BJ's_Wholesale albertsons:Albertsons giant:Giant_Food stopandshop:Stop_&_Shop acehardware:Ace_Hardware harborfreight:Harbor_Freight menards:Menards tractorsupply:Tractor_Supply familydollar:Family_Dollar fivebelow:Five_Below wawa:Wawa sheetz:Sheetz circlek:Circle_K racetrac:RaceTrac mobil:Mobil texaco:Texaco sunoco:Sunoco citgo:Citgo speedway:Speedway marathon:Marathon_Petroleum papajohns:Papa_Johns littlecaesars:Little_Caesars popeyes:Popeyes raisingcanes:Raising_Cane's zaxbys:Zaxby's bojangles:Bojangles fiveguys:Five_Guys shakeshack:Shake_Shack whataburger:Whataburger culvers:Culver's innout:In-N-Out sonic:Sonic_Drive-In arbys:Arby's jerseymikes:Jersey_Mike's jimmyjohns:Jimmy_John's olivegarden:Olive_Garden texasroadhouse:Texas_Roadhouse crackerbarrel:Cracker_Barrel ihop:IHOP dennys:Denny's applebees:Applebee's chilis:Chili's buffalowildwings:Buffalo_Wild_Wings outback:Outback_Steakhouse cheesecakefactory:Cheesecake_Factory crumbl:Crumbl ubereats:Uber_Eats jcpenney:JCPenney tjmaxx:T.J._Maxx marshalls:Marshalls homegoods:HomeGoods ross:Ross burlington:Burlington lululemon:lululemon shein:SHEIN temu:Temu victoriassecret:Victoria's_Secret bathandbodyworks:Bath_&_Body_Works ulta:Ulta_Beauty dickssportinggoods:Dick's_Sporting_Goods academysports:Academy_Sports rei:REI hobbylobby:Hobby_Lobby michaels:Michaels joann:JOANN staples:Staples officedepot:Office_Depot oreilly:O'Reilly_Auto_Parts advanceauto:Advance_Auto_Parts napa:NAPA_Auto_Parts jiffylube:Jiffy_Lube sunpass:SunPass ezpass:E-ZPass turo:Turo hertz:Hertz enterprise:Enterprise_Rent-A-Car avis:Avis budgetrentacar:Budget_Rent_a_Car uhaul:U-Haul spiritairlines:Spirit_Airlines alaskaairlines:Alaska_Airlines allegiant:Allegiant_Air carnival:Carnival_Cruise_Line norwegiancruise:Norwegian_Cruise_Line celebritycruises:Celebrity_Cruises msccruises:MSC_Cruises disney:Disney universalorlando:Universal_Orlando hyatt:Hyatt ihg:IHG holidayinn:Holiday_Inn vrbo:Vrbo dhl:DHL stubhub:StubHub nintendo:Nintendo gofundme:GoFundMe lego:LEGO",
}


# How far a drawing moves to stand in the middle of its circle: its ink's own middle, as drawn, isn't there.
NUDGE = {
    "venmo": (1.63, -0.5),
    "duolingo": (0, -1.63),
    "schwab": (0, 0.88),
    "interactivebrokers": (-0.75, 1.63),
    "citi": (0, 1.63),
    "delta": (0, 1.13),
    "bookingdotcom": (-1, -0.88),
    "coursera": (1, 0),
    "statefarm": (0, 1.13),
    "travelers": (0, -0.75),
    "keybank": (0.88, 0),
    "rocketmortgage": (0, 1.38),
    "mrcooper": (0, 1.13),
    "affirm": (0, 3),
    "betterment": (0, 0.75),
    "empower": (0, 2),
    "public": (-0.38, -1.13),
    "kindle": (0, -3.38),
    "pnc": (-1.88, 0),
    "chime": (-1, 0),
    "amc": (0, -3),
    "uniqlo": (0, -1),
    "bookingcom": (-1, -0.88),
    "sephora": (-0.75, -0.25),
    "alliant": (0, 0.75),
    "flagstar": (0, 0.75),
    "golden1": (0, -1.63),
    "carvana": (0, 2.38),
    "carmax": (0, -2.63),
    "guideline": (0, -0.75),
    "adobeillustrator": (0.38, 0.88),
    "adobeindesign": (-0.13, 0.75),
    "youtubetv": (0, -2),
    "criterion": (1.5, 0),
    "appleone": (0, 2),
    "economist": (0.13, 0.75),
    "ancestry": (-0.38, -0.75),
    "lafitness": (0, 1.38),
    "sunoco": (-0.13, -5.25),
    "whataburger": (0, -1.38),
    "arbys": (0, 2.75),
    "ihop": (0, -2.88),
    "ross": (0, -1.75),
}


def tidy(body):
    return re.sub(r"(\d+\.\d*?)0+(?=[^\d]|$)", lambda m: m[1].rstrip("."), body)


def main():
    MARKS.update({k: tuple(v) for k, v in json.loads(pathlib.Path(__file__).with_name("logomarks.json").read_text()).items()})
    out = ["// Written by web/accountlogos.py; change the drawings there. The accounts' logos drawn for the app, each a 48 by 48 tile",
           "// in the company's colours. The lettering is outlines of Montserrat and Zilla Slab (SIL Open Font License 1.1).",
           "", "/** A brand's background and its drawing (SVG, over that background). */",
           "export const drawn: Record<string, [bg: string, body: string]> = {"]
    for k, v in MARKS.items():
        if v and v[1]:
            if k in NUDGE:
                x, y = NUDGE[k]
                v = (v[0], f'<g transform="translate({x:g} {y:g})">{v[1]}</g>')
            out.append(f"  {json.dumps(k)}: [{json.dumps(v[0])}, {json.dumps(tidy(v[1]), ensure_ascii=False)}],")
    out += ["};", "", "/** Shops and bills: their name's lettering, on logos.ts's colour, in its ink (currentColor's place). */", "export const shops: Record<string, string> = {"]
    for k, v in SHOPS.items():
        out.append(f"  {k}: {json.dumps(tidy(lines(*v, fill='INK', font=SLAB if k in SHOPS_SLAB else 'montserrat-latin-800-normal')))},")
    out += ["};", "", "/** Accounts logos.ts has no entry for: their names, by kind. */", "export const more: Record<string, Record<string, string>> = {"]
    for kind, names in NEW.items():
        d = {a.split(":")[0]: a.split(":")[1].replace("_", " ") for a in names.split()}
        assert all(MARKS.get(k) for k in d), [k for k in d if not MARKS.get(k)]
        out.append(f"  {json.dumps(kind)}: {json.dumps(d)},")
    out += ["};", "", "/** The letters the names are set in, each once: by font (a to e) and letter. */",
            f"export const letters: Record<string, string> = {json.dumps(LETTERS, ensure_ascii=False, separators=(',', ':'))};", ""]
    OUT.write_text("\n".join(out))


if __name__ == "__main__":
    main()
