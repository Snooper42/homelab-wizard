#!/usr/bin/env python3
"""The accounts' logos drawn for the app: banks, cards, brokers, lenders.

Writes web/src/finances/drawn.ts: each a flat 48 by 48 tile in the company's
colours, its emblem redrawn simply where it has one people know, else its name
set large, so it reads at 18 points and is sharp at any size. Nothing is asked
of a website, and no logo service is needed. The names are the outlines of
Montserrat and Zilla Slab (SIL Open Font License), so no font ships.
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


def lines(*rows, fill=W, font="montserrat-latin-800-normal", width=36, gap=2.6, height=13):
    """A name on one to three lines, each filling the circle's width at its height."""
    n = len(rows)
    h = min(height, (31 - gap * (n - 1)) / n) if n > 1 else height
    out = ""
    for i, r in enumerate(rows):
        y = 24 + (i - (n - 1) / 2) * (h + gap)
        # The circle is narrower away from its middle.
        far = abs(y - 24) + h / 2
        room = min(width, 2 * math.sqrt(max(22**2 - far**2, 1)) - 2)
        out += text(r, 24, y, room, h, fill, font)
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


HALF = 'opacity=".55" '

# key: (background, drawing)
MARKS = {
    # Banks
    "capitalone": ("#004977", fl("M7 15.500C17 12 39 9.500 41.500 16.500 43.500 22.500 33 33 18.500 40.500 27 32.500 32.500 26 31 21.500 29.300 16.800 17 15.300 7 15.500z", "#e0302a") + text("One", 17.5, 27, 17, 8.5)),
    "citi": ("#003b8e", text("citi", 24, 27.5, 28, 17, font=SEMI, track=10) + st("M15.500 16.800C20 9.500 31 9.500 35.500 16.800", 2.6, "#ff4438", 'stroke-linecap="round" ')),
    "usbank": ("#0c2074", fl("M9 10.500H39V30L24 39 9 30z", "#d71e28") + text("us", 24, 21.8, 20, 12)),
    "sofi": ("#00a2c7", "".join(dot(13 + 11 * x, 13 + 11 * y, 4.3) + (dot(13 + 11 * x, 13 + 11 * y, 1.7, "#00a2c7") if x + y == 2 else "") for x in range(3) for y in range(3))),
    "navyfederal": ("#003b71", st("M24 7A17 17 0 1 1 24 41 17 17 0 1 1 24 7zM24 7C13.500 14 13.500 34 24 41M24 7C34.500 14 34.500 34 24 41M24 7V41M7 24H41M10 15.500H38M10 32.500H38", 2)),
    "usaa": ("#12395b", text("USAA", 24, 34.5, 26, 7.5) + st("M8.500 12.500 22 20M10 17.500 22 24.300M13 23 22 28.200M39.500 12.500 26 20M38 17.500 26 24.300M35 23 26 28.200", 2.6) + fl("M22 9.500 26 7.500 28.500 11 26 12V29H22z")),
    "mtbank": ("#00704a", text("M&T", 24, 22, 31, 14, font=SLAB) + fl("M9 33H39V35.800H9z", "#ffb300")),
    "marcus": ("#1f2a44", lines("Marcus", font=SEMI)),
    "santander": ("#ec0000", small('<ellipse cx="24" cy="32" rx="19.500" ry="10.500" fill="#fff"/>' + fl("M24.500 4C18 12 30 19 30 25.500 30 29 28.500 31 27 32.500 27.500 24 15.500 21 18.500 12.500 12 20 25 27 21.500 35.500 26 38 34 35 35 28 36 20 23 15 24.500 4z", "#fff", 'stroke="#ec0000" stroke-width="1.800" '), 0.86, 24, 23)),
    "bmo": ("#0079c1", dot(24, 24, 14.5, "#ed1c24") + fl("M14.500 26.500V15.500L19.300 20.500 24 15 28.700 20.500 33.500 15.500V26.500L28.700 22.300 24 27 19.300 22.300zM14.500 29.300H33.500V33H14.500z")),
    "regions": ("#528400", "".join(fl(d) for d in ("M24 8 28.200 16H19.800z", "M18.600 18H29.400L33 25H15z", "M13.900 27H34.100L38.300 35H9.700z")) + fl("M24 8V35L20 35 22.300 16z", "#528400", HALF)),
    "keybank": ("#cc0000", dot(14, 20, 4.6) + dot(14, 28, 4.6) + dot(10, 24, 4.6) + dot(18, 24, 4.6) + dot(14, 24, 3) + fl("M14 20.800H41V27.500H38V32.500H34.500V27.500H31.500V31.500H28V27.500H14z") + dot(14, 24, 2.3, "#cc0000")),
    "huntington": ("#4f9a27", st("M11 14V35M37 13V34M17 11V30M31 18V37M24 8V19L17.500 23M24 40V29L30.500 25", 3.2)),
    "fifththird": ("#00704a", text("5", 14, 21, 13, 17) + text("3", 34, 27, 13, 17) + st("M29.500 9 18.500 39", 3.2)),
    "rocketmortgage": ("#de3341", st("M17.500 37A15 15 0 1 1 30.500 37", 7)),
    "mrcooper": ("#f68d2e", dot(24, 13, 5.2) + fl("M10 20H38A3 3 0 0 1 38 26.500H31L38.500 38H30.500L24 31 17.500 38H9.500L17 26.500H10A3 3 0 0 1 10 20z")),
    "nelnet": ("#00467f", lines("nelnet")),
    "mohela": ("#0057a0", lines("MOHELA")),
    "pnc": ("#f58025", st("M15 10.500 38.500 22.500Q41 24 38.500 25.500L15 37.500Q12 39 12 35.500V12.500Q12 9 15 10.500z", 4.2, extra='stroke-linejoin="round" ') + fl("M19 19 29.500 24 19 29z")),
    "truist": ("#2e1a47", st("M9 12.500H21.300V38M39 12.500H26.700V38", 4.6) + fl("M9 18.500H17V22H9zM31 18.500H39V22H31z", "#b0a1c8")),
    "tdbank": ("#008a00", fl("M8.500 13.500H31C37.500 13.500 40.500 17.500 40.500 24.500S37 35.500 30.500 35.500H22.500V18.200H18.700V35.500H14V18.200H8.500zM27.200 18.200V30.900H30C34 30.900 35.600 28.800 35.600 24.500S34 18.200 30 18.200z")),
    "ally": ("#650360", fl("M24 8A16 16 0 0 0 20 39.500L25.500 31.900A8 8 0 1 1 32 24V40H40V24A16 16 0 0 0 24 8z") + fl("M27 32 21.500 39.800Q28 40.500 32 36z", W, HALF)),
    "chime": ("#1ec677", fl("M39 10V20C35.500 17.800 32 16.200 28.500 16.200A8 8 0 0 0 28.500 31.800C32 31.800 35.500 30.200 39 28V38C35.500 39.300 31.500 40.500 27.500 40.500A16.500 16.500 0 0 1 27.500 7.500C31.500 7.500 35.500 8.700 39 10z")),
    "citizens": ("#008555", dot(24, 24, 7) + spin("M21 14.500V7.500H23.300V14.500zM24.700 14.500V7.500H27V14.500z", 4) + spin("M22.700 14.500V6H25.300V14.500z", 4, 45)),
    "redstone": ("#00573f", lines("RED", "STONE")),
    "becu": ("#c8102e", lines("BECU")),
    "alliant": ("#0033a0", '<g fill="none" stroke="#fff" stroke-width="2.800"><circle cx="24" cy="17.300" r="8"/><circle cx="16.500" cy="29.300" r="8"/><circle cx="31.500" cy="29.300" r="8"/></g>'),
    "penfed": ("#00447c", st("M24 9.500 39 20.500 33.300 38H14.700L9 20.500z", 3.2, extra='stroke-linejoin="round" ') + fl("M24 18 31 23.200 28.300 31.500H19.700L17 23.200z")),
    "axos": ("#1b2f5b", lines("axos")),
    "varo": ("#6b2fd9", lines("Varo", font=SEMI)),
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
    "jpmorgan": ("#4a2c1a", lines("J.P.", "Morgan", font=SLAB)),
    "healthequity": ("#5a2d81", lines("Health", "Equity")),
    "hsabank": ("#0077c8", lines("HSA", "BANK")),
    "optumbank": ("#ff612b", lines("Optum")),
    "lively": ("#1f3f8f", lines("lively")),
    "netspend": ("#e4002b", lines("net", "spend")),
    "firstnational": ("#006747", lines("FNBO")),
    "oldnational": ("#003da5", lines("Old", "National")),
    "bokfinancial": ("#00558c", lines("BOK")),
    "frostbank": ("#003a70", lines("Frost", font=SLAB)),
    "eastwest": ("#c8102e", lines("East", "West")),
    # Cards, and paying over time
    "creditone": ("#00467f", lines("Credit", "One", font=ITAL)),
    "bilt": ("#111111", fl("M13.500 6.500H34.500L45 24 34.500 41.500H13.500L3 24z") + dot(24, 24, 8, "#111111")),
    "missionlane": ("#0f4c3a", lines("Mission", "Lane")),
    "breadfinancial": ("#151a2d", lines("bread")),
    "carecredit": ("#00857c", lines("Care", "Credit")),
    "synchrony": ("#34657f", lines("syn", "chrony")),
    "affirm": ("#4a4af4", st("M8.500 32A17 17 0 1 1 39.500 32", 3.2, extra='stroke-linecap="round" ') + text("a", 24, 27.5, 16, 16)),
    "sezzle": ("#382757", lines("sezzle")),
    "upgrade": ("#0f7b4f", fl("M24 9 38 24H30V38H18V24H10z")),
    # Brokers and retirement
    "vanguard": ("#96151d", text("V", 24, 24.5, 27, 25, font=SLAB)),
    "schwab": ("#00a0df", lines("charles", "schwab", font="montserrat-latin-700-italic")),
    "etrade": ("#5627d8", spin("M20.700 7H27.300V24H20.700z", 6, 30) + "".join(f'<path fill="#b6f23c" transform="rotate({a} 24 24)" d="M20.700 7H27.300V20.200L24 24 20.700 20.200z"/>' for a in (210, 270, 330))),
    "interactivebrokers": ("#d81222", lines("IBKR")),
    "traderepublic": ("#000000", fl("M9 16 21 12.500 27 14.500 39 11V20L27 23.500 21 21.500 9 25zM9 29 21 25.500 27 27.500 39 24V33L27 36.500 21 34.500 9 38z")),
    "betterment": ("#1a5bdb", fl("M9.500 34.500A17.500 17.500 0 1 1 38.500 34.500L24 26z", "#ffc729")),
    "wealthfront": ("#4840bb", fl("M7.500 28.500C11.500 29.500 16.500 32.500 19 37 14.500 36.800 10 34 7.500 28.500zM14 19C19.500 22 24.500 30 25.500 37.500 20 34 14.500 28 14 19zM25 11.500 37 9C36.500 19 37.500 29 41 37.500 32.500 32 26 22 25 11.500z")),
    "empower": ("#002b49", fl("M6 30C15 21 24 30 42 15 38 28 22 26 6 30z", "#3fb1e5") + fl("M10 34.500C20 28.500 28 34 41 26 35 37 22 32.500 10 34.500z", "#8bd3a0") + fl("M19 19.500C25 15 31 18 39.500 9.500 37 20 28 20 19 19.500z")),
    "acorns": ("#5fae2e", fl("M22.300 9.500 25 5.500 26 10C34 10.500 38.500 15 38.500 21.500 38.500 23 37.500 23.800 36 23.500 28 22.300 20 22.300 12 23.500 10.500 23.800 9.500 23 9.500 21.500 9.500 15 14 10.300 22.300 9.500z") + fl("M12.500 26C20 24.800 28 24.800 35.500 26 36 34 31 38.500 25.500 40L24 42.500 22.500 40C17 38.500 12 34 12.500 26z")),
    "webull": ("#0e4aff", fl("M8.500 13C13 21 18 23 24 23S35 21 39.500 13C42.500 26 36 35.500 24 35.500S5.500 26 8.500 13z")),
    "public": ("#111111", dot(26, 20, 11) + dot(17, 36, 5.2)),
    "kraken": ("#7133f5", '<path fill="#fff" transform="translate(4.800 4.800) scale(1.600)" d="M11.998 4.500C7.028 4.500 3 8.774 3 14.047v4.090c0 .753.575 1.363 1.285 1.363s1.288-.610 1.288-1.362v-4.091c0-.755.573-1.365 1.285-1.365.710 0 1.284.610 1.284 1.365v4.090c0 .753.575 1.363 1.285 1.363.712 0 1.286-.610 1.286-1.362v-4.091c0-.755.575-1.365 1.285-1.365s1.289.610 1.289 1.365v4.091c0 .752.575 1.362 1.285 1.362s1.285-.610 1.285-1.363v-4.090c0-.755.575-1.365 1.288-1.365.710 0 1.285.610 1.285 1.365v4.091c0 .752.574 1.362 1.286 1.362.710 0 1.284-.610 1.284-1.363v-4.090C21 8.774 16.968 4.500 11.998 4.500"/>'),
    "gemini": ("#00dcfa", '<g fill="none" stroke="#0b1b2b" stroke-width="2.800"><circle cx="30" cy="18" r="10"/><circle cx="18" cy="30" r="10"/><path d="M20 18H30V28M28 30H18V20"/></g>'),
    "cryptocom": ("#03316c", st("M24 7 38.700 15.500V32.500L24 41 9.300 32.500V15.500z", 2.4) + fl("M17 14H31L33 20.500H15zM14 23 19 26 21.500 30V32L18 35.500 12.800 32.300zM34 23 29 26 26.500 30V32L30 35.500 35.200 32.300zM20.500 23H27.500L26.500 28.500H21.500z")),
    "edwardjones": ("#f7b500", lines("Edward", "Jones", fill="#333f48", font=SLAB)),
    "troweprice": ("#005eb8", lines("T.Rowe", "Price", font=SLAB)),
    "ameriprise": ("#00558c", spin("M21.500 21.500 24 7 26.500 21.500z", 4) + spin("M22.300 21.500 24 13 25.700 21.500z", 4, 45) + dot(24, 24, 3.6)),
    "tiaa": ("#0059b3", lines("TIAA")),
    "merrill": ("#012169", lines("Merrill", font=SLAB)),
    "morganstanley": ("#002b51", lines("Morgan", "Stanley", font=SLAB)),
    "stash": ("#6437f0", fl("M24 9 41 17.500 36 22 24 16.500 12 22 7 17.500z") + fl("M11 24.500 22.500 19.500V38.500L11 33zM37 24.500 25.500 19.500V38.500L37 33z", W, HALF)),
    "m1finance": ("#111111", lines("M1")),
    "tastytrade": ("#c8102e", lines("tasty", "trade")),
    "voya": ("#d75426", lines("VOYA")),
    "principal": ("#0076cf", lines("Principal", font=SEMI)),
    "johnhancock": ("#0000c1", lines("John", "Hancock", font="montserrat-latin-700-italic")),
    "lincolnfinancial": ("#822433", lines("Lincoln", font=SLAB)),
    "transamerica": ("#c8102e", fl("M24 6.500 35.500 40H30.300L24 20 17.700 40H12.500z") + fl("M21 33H27V36.500H21z")),
    "fundrise": ("#b85a3c", lines("Fund", "rise", font=SLAB)),
    "blackrock": ("#000000", lines("Black", "Rock")),
    "invesco": ("#000ad2", lines("Invesco")),
    "americanfunds": ("#005f9e", lines("American", "Funds")),
    "franklintempleton": ("#00847e", lines("Franklin", "Templeton", font=SLAB)),
    "lplfinancial": ("#002d72", lines("LPL")),
    "raymondjames": ("#1c3f94", lines("Raymond", "James", font=SLAB)),
    "ubs": ("#e60000", lines("UBS", font=SLAB)),
    "stifel": ("#1d3c6e", lines("STIFEL", font=SLAB)),
    "northwesternmutual": ("#0e497b", lines("North", "western", "Mutual")),
    "newyorklife": ("#0072ce", lines("NEW", "YORK", "LIFE")),
    "massmutual": ("#1f4e9c", lines("Mass", "Mutual")),
    "equitable": ("#003da5", lines("Equitable")),
    "corebridge": ("#0a3cff", lines("core", "bridge")),
    "guideline": ("#00524c", lines("Guide", "line")),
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
    "carvana": ("#00aed9", lines("CAR", "VANA", fill="#0b2a4a")),
    "carmax": ("#0a4da2", text("CarMax", 24, 22.5, 36, 13, font=ITAL) + fl("M9 31H39V34H9z", "#ffd000")),
    "gmfinancial": ("#0170ce", lines("gm")),
}

# Shops and bills logos.ts has as letters: their names, on the colour and in the ink they have there. A real logo
# fetched for one takes this one's place.
SHOPS = {
    "disneyplus": ["Disney+"], "peacock": ["peacock"], "xfinity": ["xfinity"], "progressive": ["PRO", "GRESSIVE"],
    "visiblebyverizon": ["visible"], "mintmobile": ["mint", "mobile"], "googlefi": ["Google", "Fi"], "usmobile": ["US", "Mobile"],
    "boostmobile": ["boost", "mobile"], "costco": ["COSTCO"], "kohls": ["KOHL'S"], "fubotv": ["fubo"],
    "irs": ["IRS"], "ynab": ["YNAB"], "geico": ["GEICO"], "statefarm": ["State", "Farm"],
    "allstate": ["Allstate"], "lemonade": ["Lemon", "ade"], "libertymutual": ["Liberty", "Mutual"], "nationwide": ["Nation", "wide"],
    "farmers": ["FARMERS"], "travelers": ["Travelers"], "metlife": ["MetLife"], "prudential": ["Prudential"],
    "aetna": ["aetna"], "cigna": ["cigna"], "unitedhealthcare": ["United", "Health", "care"], "kaiser": ["KAISER", "PERMANENTE"],
    "humana": ["Humana"], "bluecross": ["Blue", "Cross"], "anthem": ["Anthem"], "creditkarma": ["credit", "karma"],
    "cox": ["COX"], "optimum": ["optimum"], "googlefiber": ["Google", "Fiber"], "starlink": ["STAR", "LINK"],
    "frontier": ["Frontier"], "centurylink": ["Century", "Link"], "dukeenergy": ["DUKE", "ENERGY"], "fpl": ["FPL"],
    "royalcaribbean": ["Royal", "Caribbean"], "pge": ["PG&E"], "coned": ["con", "Edison"], "siriusxm": ["Sirius", "XM"],
    "kindle": ["kindle"], "regal": ["REGAL"], "googleworkspace": ["Google", "Work", "space"], "slingtv": ["sling"],
    "directv": ["DIRECTV"], "philo": ["philo"], "planetfitness": ["planet", "fitness"], "calm": ["Calm"],
    "chewy": ["chewy"], "lowes": ["LOWE'S"], "thehomedepot": ["THE", "HOME", "DEPOT"], "bestbuy": ["BEST", "BUY"],
    "kroger": ["Kroger"], "walgreens": ["Walgreens"], "cvs": ["CVS"], "chipotle": ["CHIPOTLE"],
    "chevron": ["Chevron"], "exxon": ["Exxon"], "bp": ["bp"], "amc": ["amc"],
    "traderjoes": ["TRADER", "JOE'S"], "wholefoods": ["WHOLE", "FOODS"], "chickfila": ["Chick", "fil-A"], "dunkin": ["DUNKIN'"],
    "subway": ["SUBWAY"], "wendys": ["Wendy's"], "publix": ["Publix"], "aldi": ["ALDI"],
    "seveneleven": ["7", "ELEVEN"], "dominos": ["Domino's"], "pizzahut": ["Pizza", "Hut"], "safeway": ["SAFEWAY"],
    "panerabread": ["Panera", "BREAD"], "dollargeneral": ["DOLLAR", "GENERAL"], "gap": ["GAP"], "oldnavy": ["OLD", "NAVY"],
    "nordstrom": ["NORD", "STROM"], "sephora": ["SEPHORA"], "petco": ["petco"], "petsmart": ["Pet", "Smart"],
    "gamestop": ["Game", "Stop"], "barnesandnoble": ["BARNES", "& NOBLE"], "wayfair": ["wayfair"], "dollartree": ["DOLLAR", "TREE"],
    "uptimerobot": ["Uptime", "Robot"], "marvel": ["MARVEL"], "adobeacrobat": ["Acrobat"], "raindrop": ["raindrop"],
}
SHOPS_SLAB = {"gap", "wendys", "nordstrom", "chickfila", "barnesandnoble", "traderjoes", "royalcaribbean"}

# Brands logos.ts has already are drawn over; these are new: their names, and what kind of account they are.
# A name that is also a word (or a person's) carries its kind, so "Dave" is a friend and "Dave Bank" the bank.
NEW = {
    "bank": "becu:BECU alliant:Alliant penfed:PenFed axos:Axos varo:Varo current:Current_Bank dave:Dave_Bank greendot:Green_Dot greenlight:Greenlight comerica:Comerica zions:Zions_Bank flagstar:Flagstar firstcitizens:First_Citizens firsthorizon:First_Horizon webster:Webster_Bank synovus:Synovus popular:Popular_Bank valleybank:Valley_Bank mercury:Mercury_Bank novo:Novo_Bank bluevine:Bluevine schoolsfirst:SchoolsFirst golden1:Golden_1 firsttech:First_Tech dcu:DCU americafirst:America_First mountainamerica:Mountain_America suncoast:Suncoast vystar:VyStar secu:SECU jpmorgan:J.P._Morgan healthequity:HealthEquity hsabank:HSA_Bank optumbank:Optum_Bank lively:Lively_HSA netspend:Netspend firstnational:FNBO oldnational:Old_National bokfinancial:BOK_Financial frostbank:Frost_Bank eastwest:East_West_Bank salliemae:Sallie_Mae navient:Navient aidvantage:Aidvantage studentaid:Student_Aid earnest:Earnest_Loans upstart:Upstart lightstream:LightStream lendingclub:LendingClub prosper:Prosper_Loans onemain:OneMain freedommortgage:Freedom_Mortgage pennymac:Pennymac loandepot:loanDepot newrez:Newrez carvana:Carvana carmax:CarMax gmfinancial:GM_Financial",
    "card": "creditone:Credit_One bilt:Bilt missionlane:Mission_Lane breadfinancial:Bread_Financial carecredit:CareCredit sezzle:Sezzle upgrade:Upgrade_Card",
    "investment": "stash:Stash_Invest m1finance:M1_Finance tastytrade:tastytrade voya:Voya principal:Principal_Financial johnhancock:John_Hancock lincolnfinancial:Lincoln_Financial transamerica:Transamerica fundrise:Fundrise blackrock:BlackRock invesco:Invesco americanfunds:American_Funds franklintempleton:Franklin_Templeton lplfinancial:LPL_Financial raymondjames:Raymond_James ubs:UBS stifel:Stifel northwesternmutual:Northwestern_Mutual newyorklife:New_York_Life massmutual:MassMutual equitable:Equitable_Financial corebridge:Corebridge guideline:Guideline_401(k) moomoo:moomoo treasurydirect:TreasuryDirect thriftsavingsplan:Thrift_Savings_Plan ledger:Ledger_Wallet",
}


def tidy(body):
    return re.sub(r"(\d+\.\d*?)0+(?=[^\d]|$)", lambda m: m[1].rstrip("."), body)


def main():
    out = ["// Written by web/accountlogos.py; change the drawings there. The accounts' logos drawn for the app, each a 48 by 48 tile",
           "// in the company's colours. The lettering is outlines of Montserrat and Zilla Slab (SIL Open Font License 1.1).",
           "", "/** A brand's background and its drawing (SVG, over that background). */",
           "export const drawn: Record<string, [bg: string, body: string]> = {"]
    for k, v in MARKS.items():
        if v and v[1]:
            out.append(f"  {json.dumps(k)}: [{json.dumps(v[0])}, {json.dumps(tidy(v[1]), ensure_ascii=False)}],")
    out += ["};", "", "/** Shops and bills: their name's lettering, on logos.ts's colour, in its ink (currentColor's place). */", "export const shops: Record<string, string> = {"]
    for k, v in SHOPS.items():
        out.append(f"  {k}: {json.dumps(tidy(lines(*v, fill='INK', font=SLAB if k in SHOPS_SLAB else 'montserrat-latin-800-normal')))},")
    out += ["};", "", "/** Accounts logos.ts has no entry for: their names, by kind. */", "export const more: Record<string, Record<string, string>> = {"]
    for kind, names in NEW.items():
        d = {a.split(":")[0]: a.split(":")[1].replace("_", " ") for a in names.split()}
        assert all(MARKS.get(k) for k in d), [k for k in d if not MARKS.get(k)]
        out.append(f"  {kind}: {json.dumps(d)},")
    out += ["};", "", "/** The letters the names are set in, each once: by font (a to e) and letter. */",
            f"export const letters: Record<string, string> = {json.dumps(LETTERS, ensure_ascii=False, separators=(',', ':'))};", ""]
    OUT.write_text("\n".join(out))


if __name__ == "__main__":
    main()
