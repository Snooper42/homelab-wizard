package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// What can be wrong with TorBox. None says more: Go's own errors repeat the address asked, and the key is in one of them.
var (
	errGone = errors.New("TorBox no longer has it")
	errLost = errors.New("TorBox may no longer have it") // said once: asked again before it is believed
	errSoon = errors.New("TorBox is still getting it")
	errSlow = errors.New("TorBox asks to wait")
	errKey  = errors.New("TorBox turned down the key")
	errAway = errors.New("TorBox isn't answering")
)

const (
	addressFor = 2 * time.Hour          // a file's address opens for three
	gapFor     = 250 * time.Millisecond // between two questions: TorBox takes 300 a minute
	listFor    = time.Minute            // a release the list lacks is looked for in a new one after this
	missFor    = 10 * time.Second       // a question that failed isn't asked again before
	sureFor    = listFor                // what is gone is still gone this much later, or it isn't
	doubtFor   = 24 * time.Hour         // and not asked for again in this time, it starts over
	filesFor   = 6 * time.Hour
	keepFiles  = 64 // releases whose files are remembered
)

// file is one file of a release, as TorBox lists it.
type file struct {
	torrent, id int64
	path        string
	size        int64
}

// torBox knows which file an address is of, and where TorBox has it now.
type torBox struct {
	api  string
	http *http.Client
	now  func() time.Time

	gap  time.Duration
	turn chan struct{} // one question at a time, gapFor apart: many players asking for one film ask once
	last time.Time

	mu       sync.Mutex
	key      string
	ids      map[string]int64 // the list: a release's number by its hash
	listed   time.Time
	releases map[string]release
	where    map[file]place
	missed   map[string]miss
	lost     map[string]time.Time // when what is gone was first found so
}

type release struct {
	files map[string]file // by ID
	at    time.Time
}
type place struct {
	url string
	at  time.Time
}
type miss struct {
	err error
	at  time.Time
}

func newTorBox(api string, now func() time.Time) *torBox {
	return &torBox{
		api: strings.TrimRight(api, "/"), now: now, gap: gapFor, turn: make(chan struct{}, 1),
		http: &http.Client{
			Timeout: time.Minute,
			// The key is in one question's address: it goes nowhere TorBox points to.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		releases: map[string]release{}, where: map[file]place{}, missed: map[string]miss{}, lost: map[string]time.Time{},
	}
}

// use has it ask with this key from now on; what another account had is forgotten.
func (t *torBox) use(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.key != key {
		t.key, t.ids, t.listed = key, nil, time.Time{}
		clear(t.releases)
		clear(t.where)
		clear(t.missed)
		clear(t.lost)
	}
}

// once is known, or what ask finds out, one asker at a time; what failed isn't asked again at once.
func once[T any](ctx context.Context, t *torBox, name string, known func() (T, bool), ask func(ctx context.Context, key string) (T, error)) (T, error) {
	look := func() (v T, err error, ok bool) {
		t.mu.Lock()
		defer t.mu.Unlock()
		if v, ok := known(); ok {
			return v, nil, true
		}
		if m, ok := t.missed[name]; ok && t.now().Sub(m.at) < missFor {
			return v, m.err, true
		}
		return v, nil, false
	}
	if v, err, ok := look(); ok {
		return v, err
	}
	select {
	case t.turn <- struct{}{}:
		defer func() { <-t.turn }()
	case <-ctx.Done(): // the player left: its place in the line is free
		var none T
		return none, errAway
	}
	if v, err, ok := look(); ok { // another asked meanwhile
		return v, err
	}
	t.mu.Lock()
	key := t.key
	t.mu.Unlock()
	v, err := ask(ctx, key)
	err = t.sure(name, err)
	if err != nil && ctx.Err() == nil {
		t.mu.Lock()
		for n, m := range t.missed {
			if t.now().Sub(m.at) >= missFor {
				delete(t.missed, n)
			}
		}
		t.missed[name] = miss{err, t.now()}
		t.mu.Unlock()
	}
	return v, err
}

// sure is err, but for something gone, which is believed only when it is so again sureFor later: TorBox has answered
// with less than it has while something was wrong there, and a list read in pages can end early.
func (t *torBox) sure(name string, err error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for n, at := range t.lost {
		if now.Sub(at) >= doubtFor {
			delete(t.lost, n)
		}
	}
	if err == nil {
		delete(t.lost, name)
	}
	if !errors.Is(err, errGone) {
		return err
	}
	first, before := t.lost[name]
	if !before {
		t.lost[name] = now
	}
	if !before || now.Sub(first) < sureFor {
		return errLost
	}
	return err
}

// find is the file an address is of.
func (t *torBox) find(ctx context.Context, hash, id string) (file, error) {
	r, err := t.known(ctx, hash)
	if err != nil {
		return file{}, err
	}
	f, ok := r.files[id]
	if !ok {
		return file{}, errGone
	}
	return f, nil
}

// known is a release's files, asked for when they aren't remembered.
func (t *torBox) known(ctx context.Context, hash string) (release, error) {
	return once(ctx, t, "release "+hash, func() (release, bool) {
		r, ok := t.releases[hash]
		return r, ok && t.now().Sub(r.at) < filesFor
	}, func(ctx context.Context, key string) (release, error) { return t.release(ctx, key, hash) })
}

type listing struct {
	ID       int64  `json:"id"`
	Hash     string `json:"hash"`
	Present  bool   `json:"download_present"`
	Finished bool   `json:"download_finished"`
	Files    []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Size int64  `json:"size"`
	} `json:"files"`
}

// release asks for a release's files, by its number in the list.
func (t *torBox) release(ctx context.Context, key, hash string) (release, error) {
	t.mu.Lock()
	id, known := t.ids[hash]
	fresh := !t.listed.IsZero() && t.now().Sub(t.listed) < listFor
	t.mu.Unlock()
	if known {
		// The number may be of one deleted and added again since the list was read, which TorBox may answer in any way:
		// then the list is read anew.
		if r, err := t.files(ctx, key, hash, id); fresh || !errors.Is(err, errGone) && !errors.Is(err, errAway) {
			return r, err
		}
	} else if fresh {
		return release{}, errGone
	}
	if err := t.list(ctx, key); err != nil {
		return release{}, err
	}
	t.mu.Lock()
	id, known = t.ids[hash]
	t.mu.Unlock()
	if !known {
		return release{}, errGone
	}
	return t.files(ctx, key, hash, id)
}

func (t *torBox) files(ctx context.Context, key, hash string, id int64) (release, error) {
	var data json.RawMessage
	if err := t.ask(ctx, key, "/api/torrents/mylist", url.Values{"bypass_cache": {"true"}, "id": {strconv.FormatInt(id, 10)}}, &data); err != nil {
		return release{}, err
	}
	var one listing
	if data == nil {
		return release{}, errGone
	}
	if json.Unmarshal(data, &one) != nil {
		var many []listing
		if json.Unmarshal(data, &many) != nil {
			return release{}, errAway
		}
		if len(many) == 1 {
			one = many[0]
		}
	}
	switch {
	case !strings.EqualFold(one.Hash, hash):
		return release{}, errGone
	case !one.Present && !one.Finished:
		return release{}, errSoon
	case !one.Present:
		return release{}, errGone
	case len(one.Files) == 0: // there, and nothing in it
		return release{}, errAway
	}
	r := release{files: map[string]file{}, at: t.now()}
	for _, f := range one.Files {
		if f.Size > 0 {
			r.files[ID(hash, f.Name)] = file{id, f.ID, f.Name, f.Size}
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if key != t.key {
		return r, nil
	}
	for len(t.releases) >= keepFiles {
		oldest := ""
		for h, r := range t.releases {
			if oldest == "" || r.at.Before(t.releases[oldest].at) {
				oldest = h
			}
		}
		delete(t.releases, oldest)
	}
	t.releases[hash] = r
	return r, nil
}

// list reads every release's number; their files are left out, as there are thousands.
func (t *torBox) list(ctx context.Context, key string) error {
	ids := map[string]int64{}
	for offset := 0; offset < 100_000; {
		var page []struct {
			ID   int64  `json:"id"`
			Hash string `json:"hash"`
		}
		if err := t.ask(ctx, key, "/api/torrents/mylist", url.Values{"bypass_cache": {"true"}, "offset": {strconv.Itoa(offset)}}, &page); err != nil {
			return err
		}
		if len(page) == 0 {
			break
		}
		had := len(ids)
		for _, p := range page {
			ids[strings.ToLower(p.Hash)] = p.ID
		}
		if len(ids) == had { // the same again
			break
		}
		offset += len(page)
	}
	if len(ids) == 0 { // an outage has answered so: nothing is called gone by it
		return errAway
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if key == t.key {
		t.ids, t.listed = ids, t.now()
	}
	return nil
}

// at is the address f opens at now.
func (t *torBox) at(ctx context.Context, f file) (string, error) {
	p, err := once(ctx, t, "file "+strconv.FormatInt(f.torrent, 10)+"/"+strconv.FormatInt(f.id, 10), func() (place, bool) {
		p, ok := t.where[f]
		return p, ok && t.now().Sub(p.at) < addressFor
	}, func(ctx context.Context, key string) (place, error) {
		var to string
		if err := t.ask(ctx, key, "/api/torrents/requestdl", url.Values{"token": {key}, "torrent_id": {strconv.FormatInt(f.torrent, 10)}, "file_id": {strconv.FormatInt(f.id, 10)}}, &to); err != nil {
			return place{}, err
		}
		p := place{to, t.now()}
		t.mu.Lock()
		defer t.mu.Unlock()
		for k, old := range t.where {
			if t.now().Sub(old.at) >= addressFor {
				delete(t.where, k)
			}
		}
		if key == t.key {
			t.where[f] = p
		}
		return p, nil
	})
	return p.url, err
}

// lapsed forgets an address that no longer opens; one asked for since stays.
func (t *torBox) lapsed(f file, was string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.where[f].url == was {
		delete(t.where, f)
	}
}

// ask puts one question to TorBox, when its turn comes. The caller holds t.turn.
func (t *torBox) ask(ctx context.Context, key, at string, q url.Values, out any) error {
	if key == "" {
		return errKey
	}
	select {
	case <-ctx.Done():
		return errAway
	case <-time.After(t.gap - time.Since(t.last)):
	}
	t.last = time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.api+at+"?"+q.Encode(), nil)
	if err != nil {
		return errAway
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := t.http.Do(req) // #nosec G704 -- TorBox's API, never an address a request brought
	if err != nil {
		return errAway
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errKey
	case resp.StatusCode == http.StatusNotFound:
		return errGone
	case resp.StatusCode == http.StatusTooManyRequests:
		return errSlow
	case resp.StatusCode != http.StatusOK:
		return errAway
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	var res struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err != nil || json.Unmarshal(body, &res) != nil || !res.Success {
		return errAway
	}
	if bytes.Equal(res.Data, []byte("null")) {
		return nil
	}
	if json.Unmarshal(res.Data, out) != nil {
		return errAway
	}
	return nil
}

// public is whether an address is the internet's: TorBox's files are, and nothing at home or on this machine may be
// read through here, whatever an address says.
func public(a netip.Addr) bool {
	a = a.Unmap()
	if nat64.Contains(a) { // a network without IPv4 gives the IPv4 address inside one of its own
		b := a.As16()
		a = netip.AddrFrom4([4]byte(b[12:]))
	}
	if a.Is6() && !internet6.Contains(a) {
		return false
	}
	for _, p := range special {
		if p.Contains(a) {
			return false
		}
	}
	return a.IsGlobalUnicast() && !a.IsPrivate()
}

var (
	nat64     = netip.MustParsePrefix("64:ff9b::/96")
	internet6 = netip.MustParsePrefix("2000::/3")
	shared    = netip.MustParsePrefix("100.64.0.0/10") // Tailscale's
	special   = []netip.Prefix{
		shared, netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2002::/16"), // the last two hold IPv4 ones
	}
)

var errAddress = errors.New("TorBox gave an address that isn't one of the internet's")

// filesClient opens the addresses TorBox gives for its files.
func filesClient(allow func(netip.Addr) bool) *http.Client {
	dial := &net.Dialer{Timeout: 15 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		// After the name was looked up, so that a name can't stand for an address at home.
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !allow(ap.Addr()) {
			return errAddress
		}
		return nil
	}}
	return &http.Client{
		Transport: &http.Transport{
			DialContext: dial.DialContext, ForceAttemptHTTP2: true, DisableCompression: true,
			TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Scheme != "https" {
				return errAddress
			}
			req.Header.Del("Referer") // the address before is as good as a key to the file
			return nil
		},
	}
}
