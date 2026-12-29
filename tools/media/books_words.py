"""Books' words: your genres, publishers and series that are junk, and cleaning a title.
"""

import difflib
import re
import unicodedata


# ============================================================== your genres (edit freely)
FICTION_GENRES = {"Fiction & Literary", "Sci-Fi & Dystopian", "Horror & Supernatural",
                  "Romance", "Mystery & Detective"}
NONFICTION_GENRES = {"History & Geopolitics", "Business & Economics", "Biography & Memoir",
                     "Cookbooks & Food", "Self-Help & Productivity", "Self-Help & Psychology",
                     "Science & Tech", "Non-Fiction & Essay"}
# Tags seen in your library that are also genres. Any tag a book already has is respected:
# the script never adds a second genre, it only fixes the specific books listed in OVERRIDES.
FICTION_GENRES |= {"Fantasy & Epic", "Thriller & Suspense", "Historical Fiction"}
OTHER_GENRES = {"Poetry"}
ALL_GENRES = FICTION_GENRES | NONFICTION_GENRES | OTHER_GENRES
GENERIC_GENRES = {"Fiction & Literary", "Non-Fiction & Essay"}  # only these get auto-corrected

# Online subject keywords -> your genre. Checked in order; first hit wins.
GENRE_RULES = [
    ("Cookbooks & Food", ["cookbook", "cooking", "cookery", "recipes", "food & wine"]),
    ("Historical Fiction", ["historical fiction"]),
    ("Sci-Fi & Dystopian", ["science fiction", "dystopia", "dystopian", "sci-fi"]),
    ("Fantasy & Epic", ["fantasy"]),
    ("Thriller & Suspense", ["thriller", "suspense"]),
    ("Horror & Supernatural", ["horror", "supernatural", "gothic"]),
    ("Mystery & Detective", ["mystery", "thriller", "suspense", "detective", "crime fiction"]),
    ("Romance", ["romance"]),
    ("Biography & Memoir", ["memoir", "biography", "biographies", "autobiography"]),
    ("History & Geopolitics", ["history", "military", "world war", "geopolitics", "terrorism"]),
    ("Business & Economics", ["business", "economics", "finance", "investing", "wall street"]),
    ("Science & Tech", ["science", "technology", "computers", "programming", "neuroscience",
                        "engineering", "physics", "chemistry", "climate", "environment"]),
    ("Self-Help & Productivity", ["productivity", "time management", "habits"]),
    ("Self-Help & Psychology", ["self-help", "psychology", "personal growth", "spirituality"]),
    ("Non-Fiction & Essay", ["essays", "political science", "politics", "sociology",
                             "social science", "current affairs", "nonfiction", "non-fiction"]),
    ("Fiction & Literary", ["fiction", "novel", "literary", "poetry", "poems"]),
]

JUNK_PUBLISHERS = ("epublibre", "manybooks", "unknown", "calibre", "z-library", "zlibrary",
                   "anna's archive", "libgen", "standard ebooks")

# Only the broad genres above are ever assigned; online sub-genres are never added as tags.
# Fixes I spotted in your screenshot. Keyed by (cleaned title, author fragment).
OVERRIDES = {
    ("the mysterious case of rudolf diesel", "brunt"): {"genre": "History & Geopolitics"},
    ("we are eating the earth", "grunwald"): {"genre": "Science & Tech"},
    ("the looming tower", "wright"): {"genre": "History & Geopolitics"},
    ("brave new world", "huxley"): {"genre": "Sci-Fi & Dystopian"},
    ("liar's poker", "lewis"): {"genre": "Business & Economics"},
    ("a night to remember", "lord"): {"genre": "History & Geopolitics"},
    ("day of infamy", "lord"): {"genre": "History & Geopolitics"},
    ("can't even", "petersen"): {"genre": "Non-Fiction & Essay"},
    ("phantoms in the brain", "ramacha"): {"genre": "Science & Tech"},
    ("why we're polarized", "klein"): {"genre": "Non-Fiction & Essay"},
    ("abundance", "klein"): {"genre": "Non-Fiction & Essay"},
    ("a room of one's own and three guineas", "woolf"): {"genre": "Non-Fiction & Essay"},
    ("just kids", "smith"): {"genre": "Biography & Memoir"},
    ("before the coffee gets cold", "kawaguchi"): {"series": "Before the Coffee Gets Cold",
                                                   "series_index": 1},
    ("the silence of the girls", "barker"): {"series": "Women of Troy", "series_index": 1},
    ("gone girl", "flynn"): {"publisher": "Crown"},
    # checked by hand from your preview: fantasy/sci-fi tagged as general fiction
    ("a game of thrones", ""): {"genre": "Fantasy & Epic"},
    ("a clash of kings", ""): {"genre": "Fantasy & Epic"},
    ("a storm of swords", ""): {"genre": "Fantasy & Epic"},
    ("a feast for crows", ""): {"genre": "Fantasy & Epic"},
    ("a dance with dragons", ""): {"genre": "Fantasy & Epic"},
    ("the way of kings", ""): {"genre": "Fantasy & Epic", "publisher": "Tor Books"},
    ("words of radiance", ""): {"genre": "Fantasy & Epic"},
    ("oathbringer", ""): {"genre": "Fantasy & Epic"},
    ("rhythm of war", ""): {"genre": "Fantasy & Epic"},
    ("darth plagueis", ""): {"genre": "Sci-Fi & Dystopian"},
    # non-fiction tagged as fiction
    ("born a crime", ""): {"genre": "Biography & Memoir"},
    ("shoe dog", ""): {"genre": "Biography & Memoir"},
    ("steve jobs", ""): {"genre": "Biography & Memoir"},
    ("how to build a car", ""): {"genre": "Biography & Memoir"},
    ("107 days", ""): {"genre": "Biography & Memoir"},
    ("leading with the heart", ""): {"genre": "Biography & Memoir"},
    ("shackleton's boat journey", ""): {"genre": "Biography & Memoir"},
    ("dead wake", ""): {"genre": "History & Geopolitics"},
    ("all about love", ""): {"genre": "Non-Fiction & Essay"},
    ("play nice", ""): {"genre": "Business & Economics"},
    ("blood, sweat, and pixels", ""): {"genre": "Business & Economics"},
    ("press reset", ""): {"genre": "Business & Economics"},
    ("the nvidia way", ""): {"genre": "Business & Economics"},
    ("the goal", ""): {"genre": "Business & Economics"},
}

SMALL_WORDS = {"a", "an", "and", "as", "at", "but", "by", "for", "in", "nor", "of", "on",
               "or", "the", "to", "with", "from", "into", "vs"}

# ---------------------------------------------------------------- text helpers
def norm(s):
    s = (s or "").replace("\u2019", "'").replace("\u2018", "'")
    return re.sub(r"\s+", " ", s).strip()


def norm_key(s):
    return re.sub(r"[^a-z0-9' ]", "", norm(s).lower()).strip()


def with_colons(title):
    """"Thrawn_ Alliances" is "Thrawn: Alliances": a colon a file name couldn't keep. A word set between two
    (_this_) stays. (internal/library/booknames.go, for what the page shows.)"""
    words = title.split(" ")
    for i, w in enumerate(words[:-1]):
        if len(w) > 1 and w.endswith("_") and not w.startswith("_") and not w.endswith("__"):
            words[i] = w[:-1] + ":"
    return " ".join(words)


def strip_junk(title):
    t = with_colons(norm(title))
    # trailing "(Barnes & Noble Classics Series)", "[Kindle Edition]", etc.
    t = re.sub(r"\s*[\(\[][^)\]]*\b(series|edition|classics?|novel|memoir|unabridged|"
               r"illustrated|annotated|ebook|kindle|epub|retail|azw3?)\b[^)\]]*[\)\]]\s*$",
               "", t, flags=re.I)
    # trailing "A Memoir" / ": A Novel"
    t = re.sub(r"[\s:\-\u2013\u2014]+an?\s+(novel|memoir)\s*$", "", t, flags=re.I)
    return t.strip(" -:")


LOWER_MID = {"and", "as", "at", "but", "by", "for", "in", "nor", "of", "on", "or", "to", "with",
             "from", "into", "vs", "via"}


def fix_case(title):
    words = title.split(" ")
    letters = [c for c in title if c.isalpha()]
    rebuilt = False
    # ALL CAPS or all lower titles (2+ words, so "IT" stays "IT") -> Title Case
    if len(words) >= 2 and letters and (all(c.isupper() for c in letters) or all(c.islower() for c in letters)):
        words = [w[:1].upper() + w[1:].lower() for w in words]
        rebuilt = True
    small = LOWER_MID | ({"a", "an", "the"} if rebuilt else set())
    out = []
    for i, w in enumerate(words):
        prev = out[-1] if out else ""
        starts_part = i == 0 or prev in ("-", "–", "—") or prev.endswith((":", "—", "?", "!"))
        if not starts_part and i < len(words) - 1 and w.lower() in small and w[:1].isupper() and w[1:].islower():
            w = w.lower()  # "Day Of Infamy" -> "Day of Infamy" (but never the last word)
        out.append(w)
    return " ".join(out)


def similar(a, b):
    a, b = norm_key(a), norm_key(b)
    if not a or not b:
        return False
    wa, wb = a.split(), b.split()
    n = min(len(wa), len(wb))
    if wa[:n] == wb[:n]:  # whole-word prefix: "Dopamine Detox" ~ "Dopamine Detox A Short Guide"
        return True
    return difflib.SequenceMatcher(None, a, b).ratio() >= 0.85  # tolerate small typos only


def nk(s):
    return " ".join(norm_key(s).split())


# Online results that are a different product even when the title is inside them.
NOT_THE_BOOK = {"workbook", "study", "guide", "summary", "analysis", "box", "boxed", "collection", "bundle",
                "set", "books", "cookbook", "novellas", "trilogy", "series", "omnibus"}


def same_book(online_title, local_title):
    """'Star Wars: Thrawn: Alliances (Book 2)' is 'Thrawn: Alliances';
    'Study Guide: In the Dream House' and box sets are not."""
    local = strip_junk(local_title)
    if similar(online_title.split(":")[0], local):
        return True
    o = re.sub(r"\([^)]*\)|\[[^\]]*\]", " ", online_title)
    o = re.sub(r"\b(paperback|hardcover|hardback|kindle edition|mass market)\b", " ", o, flags=re.I)
    lk = nk(local)
    if (set(nk(o).split()) - set(lk.split())) & NOT_THE_BOOK:
        return False
    segs = [re.sub(r"\s+by\s+[A-Z][\w.' -]+$", "", x).strip() for x in re.split(r":|\s[-–—]\s", o)]
    segs = [x for x in segs if x]
    for i in range(len(segs)):
        for j in range(i + 1, len(segs) + 1):
            if nk(" ".join(segs[i:j])) == lk:
                return True
    return False


# how a subtitle that only describes a book starts ("A Brief History of…"), never one that names it
DESCRIBES = re.compile(r"(an?|how|why|what|when|inside|lessons|notes|from)\b|"
                       r"the\b.*\b(story|history|guide|science|art|secrets?|power|rise|fall|life|making)\b", re.I)


def part(title):
    """What comes before a title's first colon, to compare; "" with none."""
    head, colon, _ = strip_junk(title).partition(":")
    return nk(head) if colon else ""


# "River Saga [07]: The Glass Harbor", "River Saga, Book 9 - Low Water": a series and its number, then the book's own
# name. The number is marked as one: "Fahrenheit 451: A Novel" and "Catch-22: …" are titles.
NUMBERED = re.compile(r"^(?P<series>\D.*?)[\s,]*(?:\[\s*#?(?P<a>\d{1,3}(?:\.\d)?)\s*\]|\(\s*#?(?P<b>\d{1,2}(?:\.\d)?)\s*\)|"
                      r"(?:#|\b(?:book|vol\.?|volume)\s+)(?P<c>\d{1,3}(?:\.\d)?))\s*(?::|\s[-\u2013\u2014]\s)\s*(?P<title>\S.*)$", re.I)


# "River Saga 05 - The Glass Harbor", "River Saga - 05 - The Glass Harbor": a zero before it, or a dash on each side, marks
# it as well. A plain "River Saga 12 - Low Tide" could be a title ("Apollo 13 - …"): only where the author has that series.
PADDED = re.compile(r"^(?P<series>\D.*?)(?:\s+(?P<a>0\d)|\s+[-\u2013\u2014]\s+#?(?P<b>\d{1,2}(?:\.\d)?))\s+[-\u2013\u2014]\s+(?P<title>\S.*)$")
PLAIN = re.compile(r"^(?P<series>\D.*?)\s+(?P<a>\d{1,2}(?:\.\d)?)\s*(?::|\s[-\u2013\u2014])\s+(?P<title>\S.*)$")
COUNT = ["one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve", "thirteen",
         "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty"]
# "The Glass Harbor: Book Four of 'The River Saga'", "The Glass Harbor (River Saga, #4)": the name first, then its series.
AFTER = [re.compile(r"^(?P<title>.+?)[\s:,(\[\u2013\u2014-]+(?:book|volume|vol\.?)\s+(?P<a>\d{1,2}(?:\.\d)?|" + "|".join(sorted(COUNT, key=len, reverse=True)) +
                    r")\s+(?:of|in)\s+['\"\u201c]?(?P<series>[^'\"\u201c\u201d()\[\]].*?)['\"\u201d)\]]*$", re.I),
         re.compile(r"^(?P<title>.+?)\s*[(\[](?P<series>\D[^()\[\]]*?)[\s,]*(?:#|\b(?:book|vol\.?|volume)\s+)(?P<a>\d{1,3}(?:\.\d)?)\s*[)\]]$", re.I)]
# "River Saga 12", "River Saga, Book 12": the series and the number, and no name at all.
NAMELESS = re.compile(r"^(?P<series>\D.*?)(?:[\s,]+(?:#|book\s+|vol\.?\s+|volume\s+)|\s+)(?P<a>\d{1,2}(?:\.\d)?)$", re.I)


def series_key(name):
    """What "The River Saga" and "River Saga Series" have in common."""
    return re.sub(r"^the\s+|\s+series$", "", nk(name))


def count(said):
    n = float(COUNT.index(said.lower()) + 1 if said.lower() in COUNT else said)
    return int(n) if n.is_integer() else n


def numbered(title, serials=()):
    """The series, its number and the book's own name in a title that has all three, or None. serials is the series
    (series_key) its author is known to have."""
    t = with_colons(norm(title))
    for form in (NUMBERED, PADDED, *AFTER, PLAIN):
        m = form.match(t)
        if not m or len(nk(m["series"])) < 3 or not nk(m["title"]) or form is PLAIN and series_key(m["series"]) not in serials:
            continue
        g = m.groupdict()
        series = re.sub(r"\s+series$", "", m["series"].strip(" ,-:"), flags=re.I)
        return series[:1].upper() + series[1:] if form in AFTER else series, count(g["a"] or g.get("b") or g.get("c")), m["title"].strip()
    return None


def nameless(title):
    """The series and the number in a title that is only those, or None. "Catch 22" looks like one too: only a book
    found at that place in that series says so (books_hardcover.at)."""
    m = NAMELESS.match(norm(title))
    return (m["series"].strip(" ,-:"), count(m["a"])) if m and len(nk(m["series"])) >= 3 else None


def without_author(title, authors):
    """"Maria Elena Lopez - Letters from the Quiet Coast" without its author, who has a field of their own."""
    head, dash, rest = norm(title).partition(" - ")
    plain = lambda s: "".join(c for c in unicodedata.normalize("NFD", norm(s)) if not unicodedata.combining(c)).lower()  # noqa: E731
    if not dash or len(head.split()) < 2 or not nk(rest):
        return title
    for a in re.split(r"\s*[&;]\s*", authors or ""):
        if a and difflib.SequenceMatcher(None, plain(head), plain(a)).ratio() >= 0.9:
            return rest.strip()
    return title


def clean_title(local, online_title, keep_subtitles, shared=(), serials=()):
    """A tidier title. shared is the parts before a colon more than one book has: a series', so nothing is
    dropped after one ("Star Wars: …" would leave each of them "Star Wars")."""
    n = numbered(local, serials)  # its series is kept in the series field (books_plan)
    t = strip_junk(n[2] if n else local)
    if not keep_subtitles:
        head, _, sub = t.partition(":")
        # drop long descriptive subtitles only ("Sapiens: A Brief History of Humankind"),
        # never short ones that tell books apart ("Thrawn: Alliances" / "Thrawn: Treason")
        if sub and (nk(head) in shared or ":" in sub or "(" in sub):
            pass
        elif sub and len(head.strip()) >= 3 and len(sub.split()) >= 4 and DESCRIBES.match(sub.strip()):
            t = head.strip()
        elif online_title and ":" in online_title and len(t) > 45:
            # "Dopamine Detox A Short Guide to ..." -> online says "Dopamine Detox: A Short..."
            head = norm(online_title.split(":")[0])
            if ":" not in t and nk(head) not in shared and norm_key(t).startswith(norm_key(head)) and len(head) >= 3:
                t = t[:len(head)].strip()
    return fix_case(t)


def classify(subjects):
    tokens = set()
    for s in subjects:
        for part in re.split(r"[/>,;]| & ", s.lower()):
            part = part.strip()
            if part:
                tokens.add(part)
    blob = " | ".join(sorted(tokens))
    is_nonfic = any(t in ("nonfiction", "non-fiction") for t in tokens) or \
        any(t.startswith(("biograph", "history", "business", "science", "self-help", "politic",
                          "psychology", "true crime", "social science", "memoir", "essays"))
            for t in tokens)
    for genre, keys in GENRE_RULES:
        for k in keys:
            if k == "fiction":
                hit = any(re.search(r"(?<!non)(?<!non-)\bfiction\b", t) for t in tokens)
            else:
                hit = k in blob
            if hit:
                # don't call a non-fiction book Sci-Fi just because it mentions dystopia
                if genre in FICTION_GENRES and is_nonfic and genre != "Fiction & Literary":
                    continue
                if genre == "Fiction & Literary" and is_nonfic:
                    continue
                return genre
    return None


def genre_class(g):
    if g in FICTION_GENRES:
        return "fiction"
    if g in NONFICTION_GENRES:
        return "nonfiction"
    return g
