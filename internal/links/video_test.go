package links

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const streamAt = "/stream/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/1/Film.mkv?s=secretsig"

// mkv is a Matroska file's first bytes, with its length in minutes.
func mkv(minutes float64, float32bits bool) []byte {
	ms := minutes * 60000
	info := []byte{0x2a, 0xd7, 0xb1, 0x83, 0x0f, 0x42, 0x40}
	if float32bits {
		info = append(info, 0x44, 0x89, 0x84)
		info = binary.BigEndian.AppendUint32(info, math.Float32bits(float32(ms)))
	} else {
		info = append(info, 0x44, 0x89, 0x88)
		info = binary.BigEndian.AppendUint64(info, math.Float64bits(ms))
	}
	b := append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x80, 0x18, 0x53, 0x80, 0x67, 0x01, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, 0x15, 0x49, 0xa9, 0x66, 0x80|byte(len(info)))
	return append(append(b, info...), make([]byte, 500)...)
}

// mp4 is an MP4 whose length stands after its picture, as many are.
func mp4(minutes, version int) []byte {
	box := func(kind string, body []byte) []byte {
		return append(append(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8)), kind...), body...)
	}
	head := make([]byte, 40)
	head[0] = byte(version)
	if version == 1 {
		binary.BigEndian.PutUint32(head[20:], 1000)
		binary.BigEndian.PutUint64(head[24:], uint64(minutes*60000))
	} else {
		binary.BigEndian.PutUint32(head[12:], 1000)
		binary.BigEndian.PutUint32(head[16:], uint32(minutes*60000))
	}
	return bytes.Join([][]byte{box("ftyp", []byte("isom0000")), box("mdat", make([]byte, 3<<20)), box("moov", box("mvhd", head))}, nil)
}

func serveVideo(t *testing.T, b []byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path+"?"+r.URL.RawQuery != streamAt {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/x-matroska")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// A link's length and size are read from the video it plays, through
// Decypharr as this machine reaches it, whatever name the link gives it.
func TestProbe(t *testing.T) {
	for name, c := range map[string]struct {
		file []byte
		want float64
	}{
		"mkv":                   {mkv(124.5, false), 124.5},
		"mkv, a short float":    {mkv(2, true), 2},
		"mp4, length at end":    {mp4(97, 0), 97},
		"mp4, long numbers":     {mp4(131, 1), 131},
		"no length in the file": {append([]byte{0x1a, 0x45, 0xdf, 0xa3}, make([]byte, 90)...), 0},
		"another kind":          {[]byte("RIFF....AVI LIST"), 0},
		"cut mid-number":        {mkv(90, false)[:33], 0},
	} {
		v, err := Probe(context.Background(), nil, serveVideo(t, c.file), "https://links.example.org"+streamAt)
		if err != nil || math.Abs(v.Minutes-c.want) > 0.01 || v.Size != int64(len(c.file)) {
			t.Errorf("%s: %+v, %v; want %v minutes, %d bytes", name, v, err, c.want, len(c.file))
		}
	}
}

// What isn't a video says so, and no error repeats the link's signature.
func TestProbeRefuses(t *testing.T) {
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<h1>gone</h1>"))
	}))
	defer page.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	defer gone.Close()
	off := httptest.NewServer(nil)
	off.Close()
	for name, c := range map[string][2]string{
		"a page": {page.URL, "http://x" + streamAt}, "gone": {gone.URL, "http://x" + streamAt}, "off": {off.URL, "http://x" + streamAt},
		"not a Decypharr link": {page.URL, "http://169.254.169.254/latest"}, "no address": {"", "http://x" + streamAt},
	} {
		if v, err := Probe(context.Background(), nil, c[0], c[1]); err == nil || strings.Contains(err.Error(), "secretsig") {
			t.Errorf("%s: %+v, %v", name, v, err)
		}
	}
}

func TestParseFolder(t *testing.T) {
	out := "/downloads/strm/Film/Film.strm\thttp://x" + streamAt + "\n/downloads/strm/Film 2/Other.strm\thttp://x" + streamAt + "\n/downloads/strm/Film/note.strm\thello\n\n"
	at := ParseFolder([]byte(out), "/downloads/strm/Film")
	if len(at) != 1 || at["/downloads/strm/Film/Film.strm"] != "http://x"+streamAt {
		t.Fatalf("%v", at)
	}
}

// A damaged or odd file never says a length it hasn't, nor holds the
// reading up: its length is then unknown, and it still counts as a video.
func TestProbeOddFiles(t *testing.T) {
	size := func(n uint32, kind string) []byte { return append(binary.BigEndian.AppendUint32(nil, n), kind...) }
	ftyp := append(size(16, "ftyp"), "isom0000"...)
	twoInfos := append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0x15, 0x49, 0xa9, 0x66, 0x83, 0x4d, 0x80, 0x80}, mkv(88, false)[17:]...)
	for name, c := range map[string]struct {
		file []byte
		want float64
	}{
		"a box of no size":          {append(append([]byte{}, ftyp...), size(0, "free")...), 0},
		"a box past the end":        {append(append([]byte{}, ftyp...), size(1<<31, "mdat")...), 0},
		"a length with no scale":    {append(append(append([]byte{}, ftyp...), size(60, "moov")...), append(size(52, "mvhd"), make([]byte, 44)...)...), 0},
		"moov with no length":       {append(append(append([]byte{}, ftyp...), size(16, "moov")...), make([]byte, 8)...), 0},
		"boxes without end":         {append(append([]byte{}, ftyp...), bytes.Repeat(size(8, "free"), 40)...), 0},
		"an earlier empty Info":     {twoInfos, 88},
		"a length that's no number": {mkv(math.NaN(), false), 0},
		"a length of a month":       {mkv(43200, false), 0},
	} {
		v, err := Probe(context.Background(), nil, serveVideo(t, c.file), "https://x"+streamAt)
		if err != nil || math.Abs(v.Minutes-c.want) > 0.01 {
			t.Errorf("%s: %+v, %v; want %v", name, v, err, c.want)
		}
	}
}

// A server that answers from the start whatever is asked can't tell an
// MP4's length, which stands at its end: unknown, never misread.
func TestProbeWithoutRanges(t *testing.T) {
	film := mp4(97, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(film) }))
	defer srv.Close()
	if v, err := Probe(context.Background(), nil, srv.URL, "https://x"+streamAt); err != nil || v.Minutes != 0 {
		t.Fatalf("%+v, %v", v, err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := Probe(ctx, nil, srv.URL, "https://x"+streamAt); err != context.Canceled {
		t.Fatalf("stopped, it said %v", err)
	}
}
