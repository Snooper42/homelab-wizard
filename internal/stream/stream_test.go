package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/links"
)

const (
	hash   = "0123456789abcdef0123456789abcdef01234567"
	film   = "Heat (1995)/Heat (1995).mkv"
	key    = "tb-SECRET-key"
	secret = "signing-SECRET"
)

// torBoxes is TorBox's API and the server its files come from, both made up.
type torBoxes struct {
	mu       sync.Mutex
	data     []byte
	asked    map[string]int // questions by path
	ranges   []string       // what was asked of the files' server
	address  int            // the address given out last
	good     int            // addresses below this have lapsed
	status   int            // the API answers this, when set
	files    int            // the files' server answers this, when set
	cut      int            // bytes after which it breaks off, when set
	cuts     int            // how many times
	list     string         // the whole list, when set
	to       string         // where a file is said to be, when set
	redirect string         // where the files' server points on to
	refs     []string
}

func (b *torBoxes) count(path string) int { b.mu.Lock(); defer b.mu.Unlock(); return b.asked[path] }

func (b *torBoxes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	held := true
	free := func() { // a file goes out without the lock: many play at once
		if held {
			held = false
			b.mu.Unlock()
		}
	}
	defer free()
	b.asked[r.URL.Path]++
	answer := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": data}) }
	if strings.HasPrefix(r.URL.Path, "/api/") {
		switch {
		case b.status != 0:
			http.Error(w, "no: "+r.URL.String(), b.status)
			return
		case r.Header.Get("Authorization") != "Bearer "+key:
			http.Error(w, "who?", http.StatusUnauthorized)
			return
		}
	}
	switch q := r.URL.Query(); r.URL.Path {
	case "/api/torrents/mylist":
		one := map[string]any{"id": 7, "hash": strings.ToUpper(hash), "download_present": true, "download_finished": true, "files": []map[string]any{
			{"id": 1, "name": "Heat (1995)/readme.txt", "size": 3}, {"id": 2, "name": film, "size": len(b.data)}, {"id": 3, "name": "empty", "size": 0}}}
		switch {
		case q.Get("id") == "7":
			answer(one)
		case b.list != "":
			_, _ = io.WriteString(w, b.list)
		case q.Get("offset") == "0":
			answer([]any{one})
		default:
			answer(nil)
		}
	case "/api/torrents/requestdl":
		if q.Get("token") != key || q.Get("torrent_id") != "7" || q.Get("file_id") != "2" {
			http.Error(w, "which?", http.StatusBadRequest)
			return
		}
		b.address++
		if b.to != "" {
			answer(b.to)
			return
		}
		answer(fmt.Sprintf("http://%s/cdn/%d?pass=CDN-SECRET", r.Host, b.address))
	default:
		var n int
		if _, err := fmt.Sscanf(r.URL.Path, "/cdn/%d", &n); err != nil {
			http.NotFound(w, r)
			return
		}
		b.ranges = append(b.ranges, r.Header.Get("Range"))
		b.refs = append(b.refs, r.Header.Get("Referer")+r.Header.Get("Authorization"))
		switch {
		case b.redirect != "" && !q.Has("on"):
			http.Redirect(w, r, b.redirect, http.StatusFound)
			return
		case b.files != 0:
			http.Error(w, "no", b.files)
			return
		case n < b.good:
			http.Error(w, "lapsed", http.StatusForbidden)
			return
		}
		if b.cuts > 0 {
			b.cuts--
			w = &cutter{w, b.cut}
			defer panic(http.ErrAbortHandler)
		}
		data := b.data
		free()
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	}
}

// cutter lets so many bytes through.
type cutter struct {
	http.ResponseWriter
	left int
}

func (c *cutter) Write(p []byte) (int, error) {
	if len(p) > c.left {
		_, _ = c.ResponseWriter.Write(p[:c.left])
		_ = http.NewResponseController(c.ResponseWriter).Flush()
		c.left = 0
		return 0, io.ErrShortWrite
	}
	c.left -= len(p)
	return c.ResponseWriter.Write(p)
}

type house struct {
	*torBoxes
	s    *Server
	url  string // the film's address
	base string
	mu   sync.Mutex
	keys Keys
	logs []string
	all  strings.Builder // everything any player was sent but a file's bytes
	at   time.Time       // the time there, once it is set: it stands still
}

// set stops the clock at a time; pass moves it on.
func (h *house) set(at time.Time)     { h.mu.Lock(); defer h.mu.Unlock(); h.at = at }
func (h *house) pass(d time.Duration) { h.mu.Lock(); defer h.mu.Unlock(); h.at = h.at.Add(d) }
func (h *house) now() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.at.IsZero() {
		return time.Now()
	}
	return h.at
}

func home(t *testing.T) *house {
	t.Helper()
	data := make([]byte, 1<<20+17)
	for i := range data {
		data[i] = byte(i * 7 >> 3)
	}
	h := &house{torBoxes: &torBoxes{data: data, asked: map[string]int{}}, keys: Keys{key, secret}}
	box := httptest.NewServer(h.torBoxes)
	t.Cleanup(box.Close)
	h.s = New(box.URL, func() Keys { h.mu.Lock(); defer h.mu.Unlock(); return h.keys }, func(l string) { h.mu.Lock(); defer h.mu.Unlock(); h.logs = append(h.logs, l) })
	h.s.files = filesClient(func(a netip.Addr) bool { return a.IsLoopback() })
	h.s.files.CheckRedirect = func(req *http.Request, _ []*http.Request) error { req.Header.Del("Referer"); return nil }
	h.s.box.now = h.now
	h.s.scheme, h.s.rest, h.s.box.gap = "http", time.Millisecond, 0
	srv := httptest.NewUnstartedServer(nil)
	srv.Config = h.s.HTTP()
	srv.Start()
	t.Cleanup(srv.Close)
	h.base = srv.URL
	h.url = Address(srv.URL, hash, film, secret)
	// Whatever went wrong, no key, secret or address of TorBox's is in an answer or a line of the log.
	t.Cleanup(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, bad := range []string{key, secret, "CDN-SECRET", "/cdn/", strings.TrimPrefix(box.URL, "http://"), hash} {
			if said := h.all.String() + strings.Join(h.logs, "\n"); strings.Contains(said, bad) {
				t.Errorf("%q got out: %s", bad, said)
			}
		}
	})
	return h
}

func (h *house) get(t *testing.T, method, address string, head ...string) (*http.Response, []byte, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(head); i += 2 {
		req.Header.Set(head[i], head[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	h.mu.Lock()
	defer h.mu.Unlock()
	fmt.Fprintln(&h.all, resp.Header)
	if resp.StatusCode/100 != 2 {
		h.all.Write(body)
	}
	return resp, body, err
}

func (h *house) want(t *testing.T, what string, status int, body []byte, head ...string) *http.Response {
	t.Helper()
	resp, got, err := h.get(t, http.MethodGet, h.url, head...)
	if err != nil || resp.StatusCode != status || body != nil && !bytes.Equal(got, body) {
		t.Errorf("%s: %s, %d bytes, %v; want %d and %d bytes", what, resp.Status, len(got), err, status, len(body))
	}
	return resp
}

func TestAFilmPlaysFromAnyPartOfIt(t *testing.T) {
	h := home(t)
	size := len(h.data)
	resp := h.want(t, "all of it", 200, h.data)
	if resp.Header.Get("Content-Type") != "video/x-matroska" || resp.Header.Get("Accept-Ranges") != "bytes" || resp.ContentLength != int64(size) {
		t.Errorf("%v", resp.Header)
	}
	tag := resp.Header.Get("ETag")
	for _, c := range []struct {
		asked       string
		first, last int
	}{{"bytes=0-0", 0, 0}, {"bytes=500000-", 500000, size - 1}, {"bytes=100-299", 100, 299}, {"bytes=-10", size - 10, size - 1}, {"bytes=5-99999999", 5, size - 1}, {"bytes=-99999999", 0, size - 1}} {
		r := h.want(t, c.asked, 206, h.data[c.first:c.last+1], "Range", c.asked)
		if want := fmt.Sprintf("bytes %d-%d/%d", c.first, c.last, size); r.Header.Get("Content-Range") != want {
			t.Errorf("%s: %q", c.asked, r.Header.Get("Content-Range"))
		}
	}
	for _, odd := range []string{"bytes=0-1,5-6", "pages=1-2", "bytes=9-3", "bytes=", "bytes=a-b", "bytes=-", "bytes=1"} {
		h.want(t, odd, 200, h.data, "Range", odd)
	}
	for _, past := range []string{fmt.Sprintf("bytes=%d-", size), "bytes=-0"} {
		if r := h.want(t, past, 416, nil, "Range", past); r.Header.Get("Content-Range") != fmt.Sprintf("bytes */%d", size) {
			t.Errorf("%s: %v", past, r.Header)
		}
	}
	h.want(t, "the same file still", 206, h.data[:5], "Range", "bytes=0-4", "If-Range", tag)
	h.want(t, "another by now", 200, h.data, "Range", "bytes=0-4", "If-Range", `"other"`)

	// TorBox was asked for its list, the release and the address once each.
	if h.count("/api/torrents/mylist") != 3 || h.count("/api/torrents/requestdl") != 1 {
		t.Errorf("asked: %v", h.asked)
	}
	before := len(h.ranges)
	r, body, _ := h.get(t, http.MethodHead, h.url, "Range", "bytes=3-9")
	if r.StatusCode != 206 || r.ContentLength != 7 || len(body) != 0 || len(h.ranges) != before {
		t.Errorf("HEAD: %s, %d, and the file was opened %d times", r.Status, r.ContentLength, len(h.ranges)-before)
	}
}

// One answer for every address that isn't right, and TorBox isn't asked.
func TestOnlyASignedAddressPlays(t *testing.T) {
	h := home(t)
	id := ID(hash, film)
	u := h.base + "/stream/" + hash + "/" + id + "/a.mkv"
	same := func(method, address string) {
		t.Helper()
		resp, body, _ := h.get(t, method, address)
		if resp.StatusCode != 404 || method != http.MethodHead && string(body) != "Not found\n" {
			t.Errorf("%s %s: %s %q", method, address, resp.Status, body)
		}
	}
	other := ID(hash, "Heat (1995)/readme.txt")
	for _, bad := range []string{
		u, u + "?s=", u + "?s=" + strings.Repeat("0", 64), u + "?s=" + sign(hash, id, "another"), u + "?s=" + sign(hash, id, ""),
		h.base + "/stream/" + hash + "/" + other + "/a.mkv?s=" + sign(hash, id, secret),
		h.base + "/stream/" + strings.Replace(hash, "0", "1", 1) + "/" + id + "/a.mkv?s=" + sign(hash, id, secret),
		h.base + "/stream/" + hash + "/" + id + "?s=" + sign(hash, id, secret), h.base + "/", h.base + "/stream/", h.base + "/webdav/", h.base + "/api/torrents",
	} {
		same(http.MethodGet, bad)
		same(http.MethodHead, bad)
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions, "PROPFIND"} {
		same(m, h.url)
		same(m, h.base+"/health")
	}
	if len(h.asked) != 0 {
		t.Errorf("TorBox was asked: %v", h.asked)
	}
	if resp, body, _ := h.get(t, http.MethodGet, h.base+"/health"); resp.StatusCode != 200 || string(body) != "ok\n" {
		t.Errorf("health: %s %q", resp.Status, body)
	}
	h.keys.Secret = "" // none made yet
	same(http.MethodGet, u+"?s="+sign(hash, id, ""))
	// Decypharr's signature is the same, so its links needn't change.
	if line, how := links.Sign(h.url, secret); how != links.Right {
		t.Errorf("links says %v of %s", how, line)
	}
}

// An address may end, and says so to nobody: its time can't be changed or left out.
func TestAnAddressEnds(t *testing.T) {
	h := home(t)
	at := time.Unix(1_800_000_000, 0)
	h.set(at)
	h.url = AddressUntil(h.base, hash, film, secret, at.Add(time.Hour))
	h.want(t, "in its time", 200, h.data)
	for _, change := range [][2]string{{"e=1800003600", "e=1900000000"}, {"e=1800003600&", ""}, {"e=1800003600", "e="}, {"e=1800003600", "e=x"}, {"?e=", "?e=1900000000&e="}} {
		u := strings.Replace(h.url, change[0], change[1], 1)
		if r, body, _ := h.get(t, http.MethodGet, u); u == h.url || r.StatusCode != 404 || string(body) != "Not found\n" {
			t.Errorf("%v: %s %q", change, r.Status, body)
		}
	}
	h.pass(time.Hour)
	h.want(t, "ended", 404, []byte("Not found\n"))
}

// Ended, it cuts what plays and frees every place, and nothing answers any more.
func TestItsEndEndsWhatPlays(t *testing.T) {
	h := home(t)
	h.data = bytes.Repeat([]byte("film"), 8<<20)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, end := context.WithCancel(t.Context())
	defer end()
	done := make(chan error, 1)
	go func() { done <- h.s.Serve(ctx, l) }()
	address := Address("http://"+l.Addr().String(), hash, film, secret)
	resp, err := http.Get(address)
	if err != nil || resp.StatusCode != 200 {
		t.Fatal(resp, err)
	}
	defer resp.Body.Close()
	end()
	select {
	case err := <-done:
		if err != nil || h.s.Playing() != 0 {
			t.Errorf("%v, and %d play", err, h.s.Playing())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("it goes on")
	}
	if n, err := io.Copy(io.Discard, resp.Body); err == nil || n >= int64(len(h.data)) {
		t.Errorf("the film went on: %d bytes, %v", n, err)
	}
	if _, err := http.Get(address); err == nil {
		t.Error("it still answers")
	}
}

func TestAnAddressThatLapsedIsAskedForAgain(t *testing.T) {
	h := home(t)
	h.want(t, "at first", 200, h.data)
	h.good = 2 // the first no longer opens
	h.want(t, "after it lapsed", 206, h.data[10:], "Range", "bytes=10-")
	if h.address != 2 {
		t.Errorf("%d addresses", h.address)
	}
}

func TestAFilmGoesOnWhereTorBoxBrokeOff(t *testing.T) {
	h := home(t)
	h.cut, h.cuts = 300_000, 3 // each opening gives so much, then breaks off
	h.want(t, "broken off three times", 200, h.data)
	if len(h.ranges) != 4 || h.ranges[1] != fmt.Sprintf("bytes=300000-%d", len(h.data)-1) {
		t.Errorf("opened at %v", h.ranges)
	}
	// With no more to be had the connection is cut: a short file never looks whole.
	h.cut, h.cuts = 0, 99
	h.ranges = nil
	resp, _, _ := h.get(t, http.MethodGet, h.url)
	if resp.StatusCode != 502 || len(h.ranges) != triesFirst {
		t.Errorf("nothing at all: %s after %d", resp.Status, len(h.ranges))
	}
	once := &onceThen{h: h.torBoxes}
	h.s.files.Transport = once
	resp, got, err := h.get(t, http.MethodGet, h.url)
	if resp.StatusCode != 200 || err == nil || len(got) != 100_000 {
		t.Errorf("cut off for good: %s, %d bytes, %v", resp.Status, len(got), err)
	}
	if once.n != tries {
		t.Errorf("opened %d times, want %d", once.n, tries)
	}
}

// onceThen answers the first hundred thousand bytes, then nothing.
type onceThen struct {
	h *torBoxes
	n int
}

func (o *onceThen) RoundTrip(r *http.Request) (*http.Response, error) {
	o.n++
	if o.n > 1 {
		return nil, errors.New("Get " + r.URL.String() + ": refused")
	}
	return &http.Response{StatusCode: 206, Request: r, Header: http.Header{"Content-Range": {fmt.Sprintf("bytes 0-%d/%d", len(o.h.data)-1, len(o.h.data))}}, Body: io.NopCloser(bytes.NewReader(o.h.data[:100_000]))}, nil
}

// With TorBox out of reach a film is never "not found", which a player or the weekly check could take as gone.
func TestWhatIsWrongWithTorBox(t *testing.T) {
	for _, c := range []struct {
		what   string
		set    func(*house)
		status int
		log    string
	}{
		{"away", func(h *house) { h.status = 500 }, 502, "isn't answering"},
		{"slow down", func(h *house) { h.status = 429 }, 503, "asks to wait"},
		{"the key turned down", func(h *house) { h.status = 401 }, 502, "turned down the key"},
		{"no key", func(h *house) { h.keys.TorBox = "" }, 502, "turned down the key"},
		{"pointed elsewhere, with the key", func(h *house) { h.status = 302 }, 502, "isn't answering"},
		{"an empty list", func(h *house) { h.list = `{"success":true,"data":[]}` }, 502, "isn't answering"},
		{"not a list", func(h *house) { h.list = `<html>` }, 502, "isn't answering"},
		{"it said no", func(h *house) { h.list = `{"success":false,"data":null}` }, 502, "isn't answering"},
		{"dropped", func(h *house) { h.list = `{"success":true,"data":[{"id":1,"hash":"ff"}]}` }, 503, "may no longer have it"},
		{"the files' server away", func(h *house) { h.files = 500 }, 502, "isn't answering"},
		{"the files' server slow", func(h *house) { h.files = 429 }, 503, "asks to wait"},
		{"an address that isn't the web's", func(h *house) { h.to = "file:///etc/passwd" }, 502, "isn't one of the internet's"},
		{"an address with a sign-in", func(h *house) { h.to = "http://a:b@127.0.0.1/" }, 502, "isn't one of the internet's"},
	} {
		t.Run(c.what, func(t *testing.T) {
			h := home(t)
			c.set(h)
			resp := h.want(t, c.what, c.status, nil)
			if (c.status == 503) != (resp.Header.Get("Retry-After") != "") || resp.Header.Get("Content-Range")+resp.Header.Get("ETag") != "" {
				t.Errorf("%v", resp.Header)
			}
			if len(h.logs) != 1 || !strings.HasPrefix(h.logs[0], hash[:8]+": ") || !strings.HasSuffix(h.logs[0], c.log) {
				t.Errorf("log: %q", h.logs)
			}
			if h.s.Playing() != 0 || len(h.s.places) != 0 {
				t.Error("its place isn't free")
			}
		})
	}
}

// What failed isn't asked again for ten seconds, however often a player tries.
func TestTorBoxIsLeftAloneAfterItFailed(t *testing.T) {
	h := home(t)
	at := time.Now()
	h.set(at)
	h.status = 500
	for range 5 {
		h.want(t, "away", 502, nil)
	}
	if n := h.count("/api/torrents/mylist"); n != 1 {
		t.Errorf("asked %d times", n)
	}
	h.status = 0
	h.pass(missFor)
	h.want(t, "back", 200, h.data)
}

// A key or a secret changed in Sign-in details counts from the next request.
func TestAChangedKeyCountsAtOnce(t *testing.T) {
	h := home(t)
	h.keys.TorBox = "old"
	h.want(t, "with the old key", 502, nil)
	h.keys.TorBox = key
	h.want(t, "with the new one", 200, h.data)
	h.keys.Secret = "changed"
	h.want(t, "signed with the old secret", 404, nil)
	h.url = Address(h.base, hash, film, "changed")
	h.want(t, "signed with the new one", 200, h.data)
}

// A release deleted at TorBox and added again has another number there.
func TestAReleaseAddedAgainIsFound(t *testing.T) {
	h := home(t)
	h.s.box.use(key)
	h.s.box.ids, h.s.box.listed = map[string]int64{hash: 3}, time.Now().Add(-listFor)
	h.want(t, "added again", 200, h.data)
	if n := h.count("/api/torrents/mylist"); n != 4 { // the old number, the list's two pages, the new one
		t.Errorf("asked %d times", n)
	}
}

func TestSixteenAtOnceAndAPlaceIsFreedWhenAPlayerLeaves(t *testing.T) {
	h := home(t)
	h.data = bytes.Repeat([]byte("film"), 8<<20) // more than the connections in between can hold
	var stop []context.CancelFunc
	for range AtOnce {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stop = append(stop, cancel)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, h.url, nil)
		resp, err := (&http.Transport{}).RoundTrip(req)
		if err != nil || resp.StatusCode != 200 {
			t.Fatal(resp, err)
		}
		defer resp.Body.Close()
	}
	if h.s.Playing() != AtOnce {
		t.Errorf("%d play", h.s.Playing())
	}
	if r := h.want(t, "one more", 503, nil); r.Header.Get("Retry-After") == "" {
		t.Error("it isn't told when to come back")
	}
	if r, _, _ := h.get(t, http.MethodHead, h.url); r.StatusCode != 200 {
		t.Errorf("HEAD takes a place: %s", r.Status)
	}
	stop[0]()
	for end := time.Now().Add(5 * time.Second); h.s.Playing() == AtOnce && time.Now().Before(end); {
		time.Sleep(5 * time.Millisecond)
	}
	h.want(t, "after one left", 206, h.data[:4], "Range", "bytes=0-3")
}

// A player that takes nothing for a while loses its connection, not its film: it opens another where it was.
func TestAPlayerThatStandsStillGivesUpItsPlace(t *testing.T) {
	h := home(t)
	h.data = bytes.Repeat([]byte("film"), 8<<20)
	h.s.still = 200 * time.Millisecond
	c, err := net.Dial("tcp", strings.TrimPrefix(h.base, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	u, _ := url.Parse(h.url)
	fmt.Fprintf(c, "GET %s HTTP/1.1\r\nHost: x\r\n\r\n", u.RequestURI())
	saw := 0
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if n := h.s.Playing(); n > 0 {
			saw = n
		} else if saw > 0 {
			break
		}
	}
	if saw != 1 || h.s.Playing() != 0 {
		t.Errorf("saw %d, and %d still play", saw, h.s.Playing())
	}
}

// The limit on one write doesn't stay on a connection that is used again later.
func TestAConnectionIsUsedAgainAfterAWhile(t *testing.T) {
	h := home(t)
	h.s.still = 100 * time.Millisecond
	h.want(t, "first", 206, h.data[:4], "Range", "bytes=0-3")
	time.Sleep(250 * time.Millisecond)
	h.want(t, "later", 200, h.data)
}

// Only the internet's addresses are opened, whatever name stood for them, and a file's address goes to nobody else.
func TestNothingAtHomeCanBeReadThroughIt(t *testing.T) {
	for a, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700::1111": true, "64:ff9b::101:101": true,
		"127.0.0.1": false, "10.0.0.1": false, "192.168.1.1": false, "172.16.0.1": false, "169.254.169.254": false, "100.100.1.1": false, "0.0.0.0": false,
		"0.1.2.3": false, "255.255.255.255": false, "240.0.0.1": false, "224.0.0.1": false, "::1": false, "::": false, "fe80::1": false, "fd7a:115c::1": false,
		"::ffff:127.0.0.1": false, "::ffff:192.168.1.1": false, "64:ff9b::c0a8:101": false, "2002:c0a8:101::1": false, "::7f00:1": false,
	} {
		if public(netip.MustParseAddr(a)) != want {
			t.Errorf("%s: %v", a, !want)
		}
	}
	h := home(t)
	h.s.files = filesClient(public)
	h.want(t, "TorBox points home", 502, nil)
	if len(h.ranges) != 0 {
		t.Error("it was opened")
	}
	on := filesClient(public).CheckRedirect
	next := func(to string, before int) error {
		r, _ := http.NewRequest(http.MethodGet, to, nil)
		r.Header.Set("Referer", "https://cdn/?pass=CDN-SECRET")
		err := on(r, make([]*http.Request, before))
		if err == nil && r.Header.Get("Referer") != "" {
			t.Error("the address before is told to the next")
		}
		return err
	}
	if next("https://b.example/x", 1) != nil || next("http://b.example/x", 1) == nil || next("https://b.example/x", 4) == nil {
		t.Error("where it follows to is wrong")
	}
	if New("https://api", nil, nil).scheme != "https" {
		t.Error("a file's address may be without https")
	}
	// What is judged is the address dialled, after a name was looked up, and again for each place it is pointed on to.
	far := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("another address was opened") }))
	defer far.Close()
	near := httptest.NewServer(http.RedirectHandler(far.URL, http.StatusFound))
	defer near.Close()
	dialled := 0
	c := filesClient(func(netip.Addr) bool { dialled++; return dialled == 1 })
	c.CheckRedirect = nil // both are http here
	if _, err := c.Get(near.URL); !errors.Is(err, errAddress) || dialled != 2 {
		t.Errorf("pointed on to another address: %v", err)
	}
	if _, err := filesClient(public).Get(strings.Replace(near.URL, "127.0.0.1", "localhost", 1)); !errors.Is(err, errAddress) {
		t.Errorf("a name for this machine: %v", err)
	}

	// Followed as it should be, neither the key nor the address before goes along.
	h2 := home(t)
	h2.redirect = "/cdn/9?on=1"
	h2.want(t, "pointed on", 200, h2.data)
	if strings.Join(h2.refs, "") != "" {
		t.Errorf("sent along: %q", h2.refs)
	}
}

// However many ask at once, TorBox gets a question for each release, and none sooner than a quarter second after another.
func TestTorBoxIsAskedOneThingAtATime(t *testing.T) {
	h := home(t)
	h.s.box.gap = 20 * time.Millisecond
	began := time.Now()
	var all sync.WaitGroup
	for range 12 {
		all.Go(func() {
			resp, err := http.Get(h.url)
			if err != nil {
				t.Error(err)
				return
			}
			defer resp.Body.Close()
			if n, err := io.Copy(io.Discard, resp.Body); err != nil || n != int64(len(h.data)) {
				t.Errorf("%d bytes, %v", n, err)
			}
		})
	}
	all.Wait()
	if h.count("/api/torrents/mylist") != 3 || h.count("/api/torrents/requestdl") != 1 {
		t.Errorf("asked: %v", h.asked)
	}
	if took := time.Since(began); took < 60*time.Millisecond {
		t.Errorf("four questions in %s", took)
	}
}

// What TorBox says of a release that is still coming, or that it has let go, isn't the same.
func TestAReleaseThatIsNotReady(t *testing.T) {
	for state, want := range map[string]int{`"download_present":false,"download_finished":false`: 503, `"download_present":false,"download_finished":true`: 410, `"download_present":true,"files":[]`: 502} {
		h := home(t)
		one := `{"id":9,"hash":"` + hash + `",` + state + `}`
		h.s.box.use(key)
		h.s.box.ids, h.s.box.listed = map[string]int64{hash: 9}, time.Now()
		h.list = `{"success":true,"data":` + one + `}`
		h.wantSure(t, state, want)
		h = home(t) // the same, given as a list of one
		h.s.box.use(key)
		h.s.box.ids, h.s.box.listed = map[string]int64{hash: 9}, time.Now()
		h.list = `{"success":true,"data":[` + one + `]}`
		h.wantSure(t, state+", listed", want)
	}
}

// wantSure is want, where a film that is gone is said to be so only a minute after it was first found so.
func (h *house) wantSure(t *testing.T, what string, status int) {
	t.Helper()
	at := time.Now()
	h.set(at)
	if status == http.StatusGone {
		h.want(t, what+", at first", 503, nil)
		h.pass(sureFor)
		h.s.box.listed = h.now() // its number is known: only the release itself is asked of
	}
	h.want(t, what, status, nil)
}

// A film the list lacks is called gone only when another list, a minute later, lacks it too: TorBox may leave out a
// page while something is wrong there.
func TestGoneOnlyWhenItIsStillGoneLater(t *testing.T) {
	h := home(t)
	at := time.Now()
	h.set(at)
	lacks := `{"success":true,"data":[{"id":1,"hash":"ff"}]}`
	h.list = lacks
	h.want(t, "not in the list", 503, nil)
	h.pass(sureFor - missFor)
	h.want(t, "still that list", 503, nil)
	if n := h.count("/api/torrents/mylist"); n != 2 {
		t.Errorf("asked %d times", n)
	}
	h.list = ""
	h.pass(missFor)
	h.want(t, "in the next", 200, h.data)

	h.pass(filesFor)
	h.s.box.ids = nil
	h.list = lacks
	h.want(t, "away again: it starts over", 503, nil)
	h.status = 500
	h.pass(sureFor)
	h.want(t, "an outage says nothing of it", 502, nil)
	h.status = 0
	h.pass(missFor)
	h.want(t, "still gone", 410, nil)
	h.pass(doubtFor)
	h.want(t, "a day later it starts over", 503, nil)
}

// A player that leaves while TorBox is slow to answer another doesn't wait for its turn.
func TestAPlayerThatLeftGivesUpItsTurn(t *testing.T) {
	h := home(t)
	h.s.box.use(key)
	h.s.box.turn <- struct{}{} // another's question
	ctx, leave := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := h.s.box.known(ctx, hash); done <- err }()
	select {
	case err := <-done:
		t.Fatalf("it didn't wait: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	leave()
	select {
	case err := <-done:
		if !errors.Is(err, errAway) || h.count("/api/torrents/mylist") != 0 || len(h.s.box.missed) != 0 {
			t.Errorf("%v, asked %v, missed %v", err, h.asked, h.s.box.missed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("it waits on")
	}
	<-h.s.box.turn
	h.want(t, "the next one", 200, h.data)
}

// What it remembers stays small, however many films are looked at.
func TestItRemembersOnlySoMuch(t *testing.T) {
	h := home(t)
	h.s.box.use(key)
	for i := range keepFiles + 5 {
		h.s.box.releases[fmt.Sprint(i)] = release{at: time.Now().Add(-time.Duration(i) * time.Minute)}
	}
	h.want(t, "one more", 200, h.data)
	if n := len(h.s.box.releases); n != keepFiles {
		t.Errorf("%d releases remembered", n)
	}
	if _, ok := h.s.box.releases["0"]; !ok {
		t.Error("the newest was forgotten, not the oldest")
	}
}

func TestKindOf(t *testing.T) {
	for name, want := range map[string]string{"a.MKV": "video/x-matroska", "a.srt": "application/x-subrip", "a.html": "application/octet-stream", "a.svg": "application/octet-stream", "a": "application/octet-stream"} {
		if got := kindOf(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestLocal(t *testing.T) {
	for host, want := range map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true, "100.101.102.103": true, "0.0.0.0": false, "::": false, "8.8.8.8": false, "::ffff:192.168.1.2": false, "fd00::1": false, "192.168.1.2": false, "": false, "example.com": false} {
		if Local(host) != want {
			t.Errorf("%q: %v", host, !want)
		}
	}
}
