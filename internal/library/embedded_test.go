package library

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func tinyJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for i := range 8 {
		img.Set(i, i, color.RGBA{200, 20, 20, 255})
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func be32(n int) []byte { b := make([]byte, 4); binary.BigEndian.PutUint32(b, uint32(n)); return b }

// A FLAC with a STREAMINFO block and a PICTURE block (front cover).
func flacWith(pic []byte) []byte {
	var p bytes.Buffer
	p.Write(be32(3))
	p.Write(be32(10))
	p.WriteString("image/jpeg")
	p.Write(be32(0))
	p.Write(make([]byte, 16))
	p.Write(be32(len(pic)))
	p.Write(pic)
	var b bytes.Buffer
	b.WriteString("fLaC")
	b.Write([]byte{0, 0, 0, 34})
	b.Write(make([]byte, 34))
	n := p.Len()
	b.Write([]byte{0x80 | 6, byte(n >> 16), byte(n >> 8), byte(n)})
	b.Write(p.Bytes())
	b.WriteString("audio frames")
	return b.Bytes()
}

// An MP3 with an ID3v2.3 tag: a TIT2 frame, then an APIC frame (front cover, UTF-16 description).
func mp3With(pic []byte) []byte {
	frame := func(id string, body []byte) []byte {
		return append(append([]byte(id), append(be32(len(body)), 0, 0)...), body...)
	}
	apicBody := append([]byte{1}, []byte("image/jpeg\x00")...)
	apicBody = append(apicBody, 3, 0xff, 0xfe, 'x', 0, 0, 0)
	apicBody = append(apicBody, pic...)
	tag := append(frame("TIT2", []byte{0, 'S', 'o', 'n', 'g'}), frame("APIC", apicBody)...)
	n := len(tag)
	head := []byte{'I', 'D', '3', 3, 0, 0, byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
	return append(append(head, tag...), []byte("\xff\xfbaudio")...)
}

// An M4A: ftyp, then moov › udta › meta › ilst › covr › data.
func m4aWith(pic []byte) []byte {
	atom := func(name string, body ...[]byte) []byte {
		b := bytes.Join(body, nil)
		return append(append(be32(len(b)+8), name...), b...)
	}
	data := atom("data", be32(13), be32(0), pic)
	meta := atom("meta", []byte{0, 0, 0, 0}, atom("hdlr", make([]byte, 25)), atom("ilst", atom("covr", data)))
	return append(atom("ftyp", []byte("M4A "), be32(0)), atom("moov", atom("mvhd", make([]byte, 100)), atom("udta", meta))...)
}

func TestEmbeddedArtFromEachFormat(t *testing.T) {
	pic := tinyJPEG(t)
	dir := t.TempDir()
	for name, b := range map[string][]byte{"a.flac": flacWith(pic), "b.mp3": mp3With(pic), "c.m4a": m4aWith(pic)} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		if got := embeddedArt(p); !bytes.Equal(got, pic) {
			t.Errorf("%s: %d bytes, want the %d-byte picture", name, len(got), len(pic))
		}
	}
	plain := filepath.Join(dir, "d.mp3")
	_ = os.WriteFile(plain, []byte("\xff\xfbno tag here"), 0o644)
	if embeddedArt(plain) != nil {
		t.Error("a song with no tag has art")
	}
	bad := filepath.Join(dir, "e.flac")
	_ = os.WriteFile(bad, []byte("fLaC\x86\xff\xff\xffshort"), 0o644)
	if embeddedArt(bad) != nil {
		t.Error("a broken FLAC has art")
	}
}

// An album with no cover file gets its first track's picture as its small cover; the track is untouched.
func TestItemCoverFromTheFirstTrack(t *testing.T) {
	root, media := collectionHome(t)
	covers, was := filepath.Join(t.TempDir(), "covers"), CoverDir
	CoverDir = func() string { return covers }
	t.Cleanup(func() { CoverDir = was })
	album := filepath.Join(media, "music", "Radiohead", "OK Computer (1997)")
	if err := os.MkdirAll(album, 0o755); err != nil {
		t.Fatal(err)
	}
	song := flacWith(tinyJPEG(t))
	first := filepath.Join(album, "01 Airbag.flac")
	_ = os.WriteFile(first, song, 0o644)
	_ = os.WriteFile(filepath.Join(album, "02 Paranoid Android.flac"), []byte("fLaC"), 0o644)
	at := time.Now().Add(-time.Hour)
	_ = os.Chtimes(first, at, at)
	got, _ := Items(root, "music", "", "", "", 0, 10)
	if len(got.Items) != 1 || !got.Items[0].Cover {
		t.Fatalf("the album isn't offered a cover: %+v", got.Items)
	}
	out := ItemCover(root, "music", "Radiohead/OK Computer (1997)")
	if out == "" {
		t.Fatal("no small cover made from the first track")
	}
	if f, err := os.Open(out); err != nil {
		t.Fatal(err)
	} else {
		_, err := jpeg.Decode(f)
		f.Close()
		if err != nil {
			t.Errorf("the small cover isn't a JPEG: %v", err)
		}
	}
	if after, _ := os.ReadFile(first); !bytes.Equal(after, song) {
		t.Error("the track changed")
	}
	if fi, _ := os.Stat(first); !fi.ModTime().Equal(at) {
		t.Error("the track's date changed")
	}
}
