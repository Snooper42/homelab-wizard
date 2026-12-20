// The cover a song keeps inside itself (the music clean-up embeds the art and keeps no cover.jpg): read from an
// album's first track when its folder has no cover file. FLAC's PICTURE block, MP3's ID3v2 APIC frame, an M4A's
// covr atom; the file is only read, at most artMaxBytes of picture, and never written.

package library

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strings"
)

// embeddedArt is the front cover inside an audio file (or its first picture), nil when it keeps none.
func embeddedArt(path string) []byte {
	f, err := os.Open(path) // #nosec G304 -- a track inside a library folder, opened read only
	if err != nil {
		return nil
	}
	defer f.Close()
	head := make([]byte, 12)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil
	}
	switch {
	case string(head[:4]) == "fLaC":
		return flacArt(f)
	case string(head[:3]) == "ID3":
		return id3Art(f, head)
	case string(head[4:8]) == "ftyp":
		fi, err := f.Stat()
		if err != nil {
			return nil
		}
		return mp4Art(f, 0, fi.Size(), 0)
	}
	return nil
}

// flacArt walks FLAC's metadata blocks (after "fLaC") for a PICTURE block, the front cover first.
func flacArt(f *os.File) []byte {
	if _, err := f.Seek(4, io.SeekStart); err != nil {
		return nil
	}
	var first []byte
	for range 64 {
		h := make([]byte, 4)
		if _, err := io.ReadFull(f, h); err != nil {
			return first
		}
		last, kind, n := h[0]&0x80 != 0, h[0]&0x7f, int64(h[1])<<16|int64(h[2])<<8|int64(h[3])
		if kind == 6 && n <= artMaxBytes+4096 {
			b := make([]byte, n)
			if _, err := io.ReadFull(f, b); err != nil {
				return first
			}
			if typ, data := flacPicture(b); data != nil {
				if typ == 3 {
					return data
				}
				if first == nil {
					first = data
				}
			}
		} else if _, err := f.Seek(n, io.SeekCurrent); err != nil {
			return first
		}
		if last {
			break
		}
	}
	return first
}

// flacPicture reads a PICTURE block: its picture type and its image bytes.
func flacPicture(b []byte) (uint32, []byte) {
	r := bytes.NewReader(b)
	var typ, l uint32
	read := func(v *uint32) bool { return binary.Read(r, binary.BigEndian, v) == nil }
	if !read(&typ) || !read(&l) || int64(l) > int64(r.Len()) {
		return 0, nil
	}
	_, _ = r.Seek(int64(l), io.SeekCurrent) // MIME type
	if !read(&l) || int64(l) > int64(r.Len()) {
		return 0, nil
	}
	_, _ = r.Seek(int64(l)+16, io.SeekCurrent) // description; width, height, depth, colours
	if !read(&l) || int64(l) > int64(r.Len()) || l == 0 {
		return 0, nil
	}
	data := make([]byte, l)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, nil
	}
	return typ, data
}

// id3Art reads an ID3v2.3 or 2.4 tag at the file's start for an APIC frame, the front cover first. A tag
// written unsynchronised as a whole (rare) is left alone.
func id3Art(f *os.File, head []byte) []byte {
	major, flags := head[3], head[5]
	size := int64(head[6]&0x7f)<<21 | int64(head[7]&0x7f)<<14 | int64(head[8]&0x7f)<<7 | int64(head[9]&0x7f)
	if (major != 3 && major != 4) || flags&0x80 != 0 || size > 64<<20 {
		return nil
	}
	if _, err := f.Seek(10, io.SeekStart); err != nil {
		return nil
	}
	tag := make([]byte, size)
	if _, err := io.ReadFull(f, tag); err != nil {
		return nil
	}
	pos := 0
	if flags&0x40 != 0 && len(tag) >= 4 { // an extended header
		n := int(binary.BigEndian.Uint32(tag[:4]))
		if major == 4 {
			n = int(tag[0]&0x7f)<<21 | int(tag[1]&0x7f)<<14 | int(tag[2]&0x7f)<<7 | int(tag[3]&0x7f)
		} else {
			n += 4
		}
		pos = n
	}
	var first []byte
	for pos+10 <= len(tag) && tag[pos] != 0 {
		id := string(tag[pos : pos+4])
		n := int(binary.BigEndian.Uint32(tag[pos+4 : pos+8]))
		if major == 4 {
			n = int(tag[pos+4]&0x7f)<<21 | int(tag[pos+5]&0x7f)<<14 | int(tag[pos+6]&0x7f)<<7 | int(tag[pos+7]&0x7f)
		}
		body := pos + 10
		if n < 0 || body+n > len(tag) {
			break
		}
		if id == "APIC" {
			if typ, data := apic(tag[body : body+n]); data != nil {
				if typ == 3 {
					return data
				}
				if first == nil {
					first = data
				}
			}
		}
		pos = body + n
	}
	return first
}

// apic reads an APIC frame's body: text encoding, MIME type, picture type, description, then the image.
func apic(b []byte) (byte, []byte) {
	if len(b) < 4 {
		return 0, nil
	}
	enc, rest := b[0], b[1:]
	i := bytes.IndexByte(rest, 0)
	if i < 0 || i+2 > len(rest) {
		return 0, nil
	}
	typ, rest := rest[i+1], rest[i+2:]
	if enc == 1 || enc == 2 { // UTF-16: a two-byte terminator on a two-byte boundary
		for j := 0; j+1 < len(rest); j += 2 {
			if rest[j] == 0 && rest[j+1] == 0 {
				return typ, rest[j+2:]
			}
		}
		return 0, nil
	}
	j := bytes.IndexByte(rest, 0)
	if j < 0 {
		return 0, nil
	}
	return typ, rest[j+1:]
}

// mp4Art walks an M4A's atoms (moov › udta › meta › ilst › covr › data) for its cover, reading only headers
// on the way.
func mp4Art(f *os.File, start, end int64, depth int) []byte {
	if depth > 6 {
		return nil
	}
	for pos := start; pos+8 <= end; {
		h := make([]byte, 8)
		if _, err := f.ReadAt(h, pos); err != nil {
			return nil
		}
		size, name := int64(binary.BigEndian.Uint32(h[:4])), string(h[4:8])
		hdr := int64(8)
		if size == 1 {
			x := make([]byte, 8)
			if _, err := f.ReadAt(x, pos+8); err != nil {
				return nil
			}
			if x[0]&0x80 != 0 { // more than any file holds
				return nil
			}
			size, hdr = 0, 16
			for _, c := range x {
				size = size<<8 | int64(c)
			}
		} else if size == 0 {
			size = end - pos
		}
		if size < hdr || pos+size > end {
			return nil
		}
		switch name {
		case "moov", "udta", "ilst":
			if art := mp4Art(f, pos+hdr, pos+size, depth+1); art != nil {
				return art
			}
		case "meta": // a full box: four bytes of version and flags first
			if art := mp4Art(f, pos+hdr+4, pos+size, depth+1); art != nil {
				return art
			}
		case "covr":
			data := pos + hdr
			if size-hdr > 16 && size-hdr <= artMaxBytes+16 {
				dh := make([]byte, 16)
				if _, err := f.ReadAt(dh, data); err == nil && string(dh[4:8]) == "data" {
					img := make([]byte, int64(binary.BigEndian.Uint32(dh[:4]))-16)
					if len(img) > 0 && int64(len(img)) <= size-hdr-16 {
						if _, err := f.ReadAt(img, data+16); err == nil {
							return img
						}
					}
				}
			}
			return nil
		}
		pos += size
	}
	return nil
}

// firstTrack is the first audio file in a folder, by name: the one an album's embedded cover is read from.
func firstTrack(dir string, entries []os.DirEntry) string {
	best := ""
	for _, e := range entries {
		x := strings.ToLower(e.Name())
		if e.Type().IsRegular() && !strings.HasPrefix(x, ".") && hasAudioExt(x) && (best == "" || e.Name() < best) {
			best = e.Name()
		}
	}
	if best == "" {
		return ""
	}
	return dir + string(os.PathSeparator) + best
}

func hasAudioExt(name string) bool {
	for _, x := range audioExts {
		if strings.HasSuffix(name, x) {
			return true
		}
	}
	return false
}
