package links

import (
	"strings"
	"testing"
)

const (
	signRelease = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	signFile    = "0123456789abcdef"
	// what openssl makes of "<release>/<file>" with the secret "made-up"
	signWant = "4a192e1bc445f38d9f5449bbc5897295df7e16c926933b00555b12e3dac1abac"
)

// Only the signature's value changes; what isn't Decypharr's is left as it is.
func TestSignChangesTheSignatureAlone(t *testing.T) {
	at := "https://links.example.org/base/stream/" + signRelease + "/" + signFile + "/A%20Film%3F.mkv"
	for _, c := range []struct {
		line, want string
		how        Signed
	}{
		{at + "?s=" + signWant, at + "?s=" + signWant, Right},
		{at + "?s=old", at + "?s=" + signWant, Old},
		{at + "?s=old&amp;n=1\r", at + "?s=" + signWant + "&amp;n=1\r", Old},
		{at + "?n=1&s=", at + "?n=1&s=" + signWant, Old},
		{at, at + "?s=" + signWant, Old},
		{at + "?n=1", at + "?s=" + signWant + "&n=1", Old},
		{"  " + at + "?s=old ", "  " + at + "?s=" + signWant + " ", Old},
		{"https://tv.example.org/live.m3u8?s=old", "https://tv.example.org/live.m3u8?s=old", Elsewhere},
		{"", "", Elsewhere},
		{"http://links.example.org/webdav/stream/__all__/A/a.mkv", "http://links.example.org/webdav/stream/__all__/A/a.mkv", Unsignable},
		{"http://links.example.org/stream/" + signRelease + "/a.mkv", "http://links.example.org/stream/" + signRelease + "/a.mkv", Unsignable},
	} {
		if got, how := Sign(c.line, "made-up"); got != c.want || how != c.how {
			t.Errorf("Sign(%q) = %q, %d, want %q, %d", c.line, got, how, c.want, c.how)
		}
	}
	if _, how := Sign(at+"?s="+signWant, "another"); how != Old {
		t.Error("a new secret left the old signature as it was")
	}
}

func TestParseSigned(t *testing.T) {
	at := "http://localhost:8283/stream/" + signRelease + "/" + signFile + "/x.mkv?s="
	theirs := strings.Replace(at, "localhost:8283", "friend.example.org", 1) + "theirs"
	mine := at + "the-players" // at Decypharr's address even: who signed it counts
	l := ParseSigned([]byte(strings.Join([]string{
		"/tv/A/1.strm\t" + at + signWant, "/tv/A/2.strm\t" + at + "old", "/tv/A/._2.strm\t" + at + "old",
		"/tv/A/3.strm\thttp://tv.example.org/live", "/tv/A/4.strm\t" + theirs, "/tv/A/5.strm\thttp://friend.example.org/webdav/__all__/B/b.mkv", "/movies/B/b.strm\thttp://localhost:8283/webdav/__all__/B/b.mkv", "/movies/C/c.strm\t" + mine, "", "no tab",
	}, "\n")), "made-up", func(base string) bool { return base == "http://localhost:8283" }, Own{Signed: func(a string) bool { return a == mine }})
	if l.Links != 6 || l.Others != 2 || l.Unsignable != 1 || len(l.Old) != 1 || l.Old[0] != (Resign{"/tv/A/2.strm", at + "old", at + signWant}) || len(l.Some) != 1 {
		t.Errorf("%+v", l)
	}
}
