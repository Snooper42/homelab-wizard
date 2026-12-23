package links

// How long a link's video is, from the first bytes of the file it plays:
// a TorBox release holds the film and, often, its trailer and bonus clips,
// each a link of its own, and only the length tells them apart (a clip can
// be named like the film, and a film like a clip).

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Video is what a link plays.
type Video struct {
	Minutes float64 // 0: its header doesn't say
	Size    int64   // bytes; 0: not told
}

// headBytes is how much of a video is read for its length.
const headBytes = 1 << 20

var (
	errNoVideo = errors.New("the link doesn't open a video")
	rangeSize  = regexp.MustCompile(`/(\d+)$`)
)

// Probe opens a link and reads what it plays. base is Decypharr as this
// machine reaches it: a link's own address is the household's, which may be
// a name only the tailnet knows. The address holds a signature, so no error
// repeats it.
func Probe(ctx context.Context, client *http.Client, base, address string) (Video, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || !streamRe.MatchString(address) {
		return Video{}, errNoVideo
	}
	b, err := url.Parse(base)
	if err != nil || b.Host == "" {
		return Video{}, errors.New("Decypharr's address can't be read")
	}
	u.Scheme, u.Host, u.User = b.Scheme, b.Host, nil
	if client == nil {
		client = &http.Client{Timeout: time.Minute}
	}
	r := &ranged{ctx: ctx, client: client, url: u.String()}
	head, err := r.read(0, headBytes)
	if err != nil {
		return Video{}, err
	}
	v := Video{Size: r.size}
	switch {
	case bytes.HasPrefix(head, []byte{0x1a, 0x45, 0xdf, 0xa3}):
		v.Minutes = mkvMinutes(head)
	case len(head) >= 8 && string(head[4:8]) == "ftyp":
		v.Minutes = r.mp4Minutes()
	}
	return v, nil
}

// ranged reads parts of one video.
type ranged struct {
	ctx    context.Context
	client *http.Client
	url    string
	size   int64
}

func (r *ranged) read(at, n int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, r.url, nil)
	if err != nil {
		return nil, errNoVideo
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", at, at+n-1))
	resp, err := r.client.Do(req)
	if err != nil {
		if r.ctx.Err() != nil {
			return nil, r.ctx.Err()
		}
		return nil, errors.New("Decypharr isn't answering for a link") // err names the address
	}
	defer resp.Body.Close()
	kind := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode/100 != 2 || strings.Contains(kind, "text/") || strings.Contains(kind, "json") {
		return nil, errNoVideo
	}
	if m := rangeSize.FindStringSubmatch(resp.Header.Get("Content-Range")); m != nil {
		r.size, _ = strconv.ParseInt(m[1], 10, 64)
	} else if at > 0 {
		return nil, errNoVideo // it answers from the start, whatever is asked
	} else {
		r.size = max(resp.ContentLength, 0)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, n))
	if err != nil || len(data) == 0 {
		return nil, errNoVideo
	}
	return data, nil
}

// mp4Minutes walks an MP4's boxes to the one with its length (moov's mvhd),
// which may stand at the file's very end.
func (r *ranged) mp4Minutes() float64 {
	at := int64(0)
	for range 20 {
		box, err := r.read(at, 16)
		if err != nil || len(box) < 8 {
			return 0
		}
		n := uint64(binary.BigEndian.Uint32(box))
		if n == 1 && len(box) == 16 {
			n = binary.BigEndian.Uint64(box[8:])
		}
		if string(box[4:8]) == "moov" {
			b, err := r.read(at, 4096)
			if err != nil {
				return 0
			}
			return mvhdMinutes(b)
		}
		if n < 8 || r.size <= 0 || n >= uint64(r.size) || at+int64(n) >= r.size { // #nosec G115 -- n < r.size, an int64
			return 0
		}
		at += int64(n) // #nosec G115 -- n < r.size, an int64
	}
	return 0
}

func mvhdMinutes(b []byte) float64 {
	i := bytes.Index(b, []byte("mvhd"))
	if i < 0 || len(b) < i+4+32 {
		return 0
	}
	b = b[i+4:]
	scale, long := uint64(binary.BigEndian.Uint32(b[12:])), uint64(binary.BigEndian.Uint32(b[16:]))
	if b[0] == 1 {
		scale, long = uint64(binary.BigEndian.Uint32(b[20:])), binary.BigEndian.Uint64(b[24:])
	}
	if scale == 0 {
		return 0
	}
	return sane(float64(long) / float64(scale) / 60)
}

// mkvMinutes is a Matroska file's length, from its Info part.
func mkvMinutes(b []byte) float64 {
	info := []byte{0x15, 0x49, 0xa9, 0x66}
	for at := bytes.Index(b, info); at >= 0; {
		if m := infoMinutes(b[at+4:]); m > 0 {
			return m
		}
		next := bytes.Index(b[at+4:], info)
		if next < 0 {
			break
		}
		at += 4 + next
	}
	return 0
}

func infoMinutes(b []byte) float64 {
	size, i, ok := vint(b, 0, false)
	if !ok || size > 1<<20 {
		return 0
	}
	end := min(i+int(size), len(b)) // #nosec G115 -- size <= 1<<20
	scale, long := uint64(1000000), 0.0
	for i < end {
		var tag, n uint64
		if tag, i, ok = vint(b, i, true); !ok {
			break
		}
		if n, i, ok = vint(b, i, false); !ok || n > uint64(end-i) { // #nosec G115 -- i <= end is kept
			break
		}
		v := b[i : i+int(n)] // #nosec G115 -- n <= end-i
		switch {
		case tag == 0x2AD7B1 && n <= 8:
			scale = 0
			for _, x := range v {
				scale = scale<<8 | uint64(x)
			}
		case tag == 0x4489 && n == 4:
			long = float64(math.Float32frombits(binary.BigEndian.Uint32(v)))
		case tag == 0x4489 && n == 8:
			long = math.Float64frombits(binary.BigEndian.Uint64(v))
		}
		i += int(n) // #nosec G115 -- n <= end-i
	}
	return sane(long * float64(scale) / 6e10)
}

// vint reads a Matroska number at i; a tag keeps its length marker.
func vint(b []byte, i int, tag bool) (uint64, int, bool) {
	if i < 0 || i >= len(b) || b[i] == 0 {
		return 0, i, false
	}
	n, mark := 1, byte(0x80)
	for b[i]&mark == 0 {
		n, mark = n+1, mark>>1
	}
	if i+n > len(b) {
		return 0, i, false
	}
	v := uint64(b[i])
	if !tag {
		v = uint64(b[i] &^ mark)
	}
	for _, x := range b[i+1 : i+n] {
		v = v<<8 | uint64(x)
	}
	return v, i + n, true
}

// sane is a length a video can have; anything else is a header misread.
func sane(minutes float64) float64 {
	if math.IsNaN(minutes) || minutes <= 0 || minutes > 100*60 {
		return 0
	}
	return minutes
}

// ParseFolder reads ReadLibraryScript's output into each link's address by
// its path, for the links in folder. The addresses are for Probe, and are kept nowhere.
func ParseFolder(out []byte, folder string) map[string]string {
	at := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		p, body, ok := strings.Cut(line, "\t")
		if ok && strings.HasPrefix(p, strings.TrimRight(folder, "/")+"/") && streamRe.MatchString(body) {
			at[p] = strings.TrimSpace(body)
		}
	}
	return at
}
