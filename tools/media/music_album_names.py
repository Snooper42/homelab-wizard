"""An album's name without what's only about the copy: "Views (explicit)", "SOUR (Clean)", "39/Smooth [FLAC 24-96]". Which edition it is
(Deluxe, Live, a remaster) stays. Navidrome shows an album's version beside its name, so that is cleaned the same way."""
import re

# What only says which copy it is; a label is made of these and nothing else.
COPY = set("explicit uncensored version flac alac mp3 aac m4a lossless hires hi res web vinyl lp cd rip pbthal bit khz kbps 16bit 24bit clean censored edited".split())
WEAK = {"version", "hi", "res", "bit", "cd", "lp"}  # these alone say nothing of a copy
DEPTH = re.compile(r"^(16|24)(bit)?$")
RATE = re.compile(r"^(44|44\.1|48|88|88\.2|96|176|176\.4|192)(khz)?$")


def about_the_copy(text):
    if re.match(r"(?i)\s*apple music release\b", text):
        return True
    said = [w for w in re.split(r"[\s_\-/,+]+", text.lower()) if w]
    words = {w for w in said if not DEPTH.match(w) and not RATE.match(w)}
    pair = any(DEPTH.match(a) and RATE.match(b) for a, b in zip(said, said[1:]))
    return words <= COPY and (pair or bool(words - WEAK) or {"hi", "res"} <= words)


def version(text):
    """A version, or what a name's brackets say, without the parts only about the copy; as it was where there are none."""
    parts = [p.strip() for p in re.split(r"[,;]", text)]
    if about_the_copy(text):
        return ""
    if not any(p and about_the_copy(p) for p in parts):
        return text
    return ", ".join(p for p in parts if p and not about_the_copy(p))


def name(text):
    def said(m):
        left = version(m.group(2))
        return m.group(0) if left == m.group(2) else "%s%s%s%s" % (m.group(1), m.group(0).strip()[0], left, m.group(0)[-1]) if left else ""
    new = re.sub(r"(\s*)[(\[]([^()\[\]]*)[)\]]", said, text)
    return text if new == text else re.sub(r"\s{2,}", " ", new).strip() or text
