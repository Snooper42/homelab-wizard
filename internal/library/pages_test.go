package library

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pagePNG is a page all of one colour, so the test can tell which was read.
func pagePNG(t *testing.T, c color.Color) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 200, 300))
	for i := range 200 * 300 {
		m.Set(i%200, i/200, c)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type entry struct {
	name string
	data []byte
}

func zipOf(t *testing.T, es ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, e := range es {
		w, err := z.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(e.data)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// rarOf is a RAR 4 archive with its files stored as they are (method 0x30), by the format's own notes.
func rarOf(es ...entry) []byte {
	b := []byte("Rar!\x1a\x07\x00")
	block := func(body []byte) {
		b = binary.LittleEndian.AppendUint16(b, uint16(crc32.ChecksumIEEE(body))) // #nosec G115 -- the low half is the header's checksum
		b = append(b, body...)
	}
	block([]byte{0x73, 0, 0, 13, 0, 0, 0, 0, 0, 0, 0})
	le := binary.LittleEndian
	for _, e := range es {
		h := []byte{0x74}
		h = le.AppendUint16(h, 0x8000)
		h = le.AppendUint16(h, uint16(32+len(e.name))) // #nosec G115
		h = le.AppendUint32(h, uint32(len(e.data)))    // #nosec G115
		h = le.AppendUint32(h, uint32(len(e.data)))    // #nosec G115
		h = append(h, 3)                               // Unix
		h = le.AppendUint32(h, crc32.ChecksumIEEE(e.data))
		h = le.AppendUint32(h, 0x5a21_0000)
		h = append(h, 20, 0x30)
		h = le.AppendUint16(h, uint16(len(e.name))) // #nosec G115
		h = le.AppendUint32(h, 0o644)
		h = append(h, e.name...)
		block(h)
		b = append(b, e.data...)
	}
	return b
}

func TestAComicsCoverIsItsFirstPage(t *testing.T) {
	red, blue := pagePNG(t, color.RGBA{R: 255, A: 255}), pagePNG(t, color.RGBA{B: 255, A: 255})
	pages := []entry{{"Batman/page 10.png", blue}, {"__MACOSX/Batman/._page 1.png", []byte("x")}, {"Batman/.hidden.png", blue}, {"Batman/page 2.png", red}, {"ComicInfo.xml", []byte("<a/>")}}
	broken := rarOf(pages...)
	for name, c := range map[string]struct {
		data []byte
		want bool
	}{
		"a.cbz":             {zipOf(t, pages...), true},
		"a zip named.cbr":   {zipOf(t, pages...), true},
		"a.cbr":             {rarOf(pages...), true},
		"cut off.cbr":       {broken[:len(broken)/3], false},
		"cut off.cbz":       {zipOf(t, pages...)[:300], false},
		"no pages.cbz":      {zipOf(t, entry{"readme.txt", []byte("hi")}), false},
		"not a picture.cbz": {zipOf(t, entry{"1.jpg", []byte("not one")}), false},
		"empty.cbz":         {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), name)
			if err := os.WriteFile(p, c.data, 0o444); err != nil {
				t.Fatal(err)
			}
			got := firstPage(p, 96)
			if (got != nil) != c.want {
				t.Fatalf("read a page: %v, want %v", got != nil, c.want)
			}
			if got == nil {
				return
			}
			if r, _, b, _ := got.At(10, 10).RGBA(); r < 0xf000 || b > 0x1000 {
				t.Errorf("not the first page: r %x b %x", r, b)
			}
			if s := got.Bounds(); s.Dy() != 96 || s.Dx() != 64 {
				t.Errorf("its size: %v", s)
			}
			if now, _ := os.ReadFile(p); !bytes.Equal(now, c.data) {
				t.Error("the comic changed")
			}
		})
	}
	if firstPage(filepath.Join(t.TempDir(), "gone.cbz"), 96) != nil {
		t.Error("a page out of nothing")
	}
}

func TestTheFirstIssueOfASeries(t *testing.T) {
	dir := t.TempDir()
	put := func(p string) {
		t.Helper()
		p = filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("Saga/Saga 010.cbz")
	put("Saga/Saga 9.cbr")
	put("Saga/Saga 001.pdf") // no page is read from a PDF
	put("Notes/readme.txt")
	for name, want := range map[string]string{"Saga": "Saga 9.cbr", "Notes": ""} {
		got := firstIssue(filepath.Join(dir, name))
		if want == "" && got != "" || want != "" && filepath.Base(got) != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	names := []string{"b", "page 10", "Page 2", "page 02a", "a", "page 1"}
	slices.SortFunc(names, naturally)
	if want := []string{"a", "b", "page 1", "Page 2", "page 02a", "page 10"}; !slices.Equal(names, want) {
		t.Errorf("in order: %q, want %q", names, want)
	}
}

func TestAComicKeyIsKeptOnlyOnceComicVineTakesIt(t *testing.T) {
	const good = "0123456789abcdef0123456789abcdef01234567"
	status, body := 200, `{"error":"OK","status_code":1,"results":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	ComicVineURL = srv.URL
	t.Cleanup(func() { ComicVineURL = "" })
	var kept map[string]string
	save := func(m map[string]string) error { kept = m; return nil }
	if err := KeepComicKey(t.Context(), "  Your key: "+good+"\n", save); err != nil || kept["COMICVINE_API_KEY"] != good {
		t.Fatalf("a good key: %v, kept %v", err, kept != nil)
	}
	for name, c := range map[string]struct {
		status int
		body   string
		pasted string
	}{
		"refused":      {401, `{"error":"Invalid API Key","status_code":100}`, good},
		"busy":         {500, "", good},
		"not a key":    {200, body, "hello"},
		"a letter off": {200, body, good[:39]},
		"nothing":      {200, body, ""},
	} {
		status, kept = c.status, nil
		body = c.body
		err := KeepComicKey(t.Context(), c.pasted, save)
		if err == nil || kept != nil {
			t.Errorf("%s: kept %v, %v", name, kept != nil, err)
		} else if c.pasted != "" && strings.Contains(err.Error(), c.pasted) {
			t.Errorf("%s: the error says what was pasted", name)
		}
	}
	status, body = 200, `{"error":"OK","status_code":1,"results":[]}`
	if err := KeepComicKey(t.Context(), good, func(map[string]string) error { return errors.New("the disk is full") }); err == nil {
		t.Error("one that couldn't be saved is said to be kept")
	}
}
