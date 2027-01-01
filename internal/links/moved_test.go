package links

import (
	"strings"
	"testing"
)

func TestRebaseChangesOnlyWhereItOpens(t *testing.T) {
	at := "/stream/" + strings.Repeat("aB", 20) + "/0123456789abcdef/A%20film/stream/x.mkv?s=sig&n=1#t"
	for line, want := range map[string]string{
		"https://old.example.org" + at:                         "https://new.example.net:8283" + at,
		"  http://localhost:8283" + at + "\r":                  "  https://new.example.net:8283" + at + "\r",
		"https://old.example.org/links" + at:                   "https://new.example.net:8283" + at,
		"http://old.example.org/webdav/stream/__all__/A/a.mkv": "https://new.example.net:8283/webdav/stream/__all__/A/a.mkv",
		"http://tv.example.org/live/1.ts":                      "http://tv.example.org/live/1.ts",
		"http://tv.example.org/stream/news/1.ts":               "http://tv.example.org/stream/news/1.ts",
		"http://tv.example.org/?u=http://old.example.org" + at: "http://tv.example.org/?u=http://old.example.org" + at,
		"see https://old.example.org" + at:                     "see https://old.example.org" + at,
		"":                                                     "",
	} {
		if got := Rebase(line, "https://new.example.net:8283/"); got != want {
			t.Errorf("%q became %q, want %q", line, got, want)
		}
		if (Base(line) == "") != (want == line) {
			t.Errorf("%q: base %q", line, Base(line))
		}
	}
}

// A link moves when its signature or its address says that it is the homelab's own. Any other stays as it is.
func TestParseMovedTakesOnlyOurOwn(t *testing.T) {
	at := func(base string) string {
		return base + "/stream/" + strings.Repeat("a", 40) + "/0123456789abcdef/x.mkv"
	}
	right := func(base string) string { s, _ := Sign(at(base), "made-up"); return s }
	l := ParseMoved([]byte(strings.Join([]string{
		"/tv/new.strm\t" + right("https://NEW.example.org"),
		"/tv/signed.strm\t" + right("https://any.example.org"),
		"/tv/known.strm\t" + at("https://was.example.org") + "?s=old",
		"/tv/theirs.strm\t" + at("https://friend.example.org") + "?s=theirs",
		"/tv/._signed.strm\t" + right("https://any.example.org"),
		"/tv/live.strm\thttp://tv.example.org/live/1.ts",
		"half a line",
	}, "\n")), "made-up", "https://new.example.org/", func(b string) bool { return b == "https://was.example.org" })
	if l.Links != 4 || l.Left != 1 || len(l.Old) != 2 {
		t.Fatalf("%+v", l)
	}
	if l.Old[0].Now != right("https://new.example.org") || l.Old[1].Now != at("https://new.example.org")+"?s=old" {
		t.Errorf("%+v", l.Old)
	}
}
