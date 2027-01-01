package stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	// AtOnce is how many connections play at once. A player opens a few for one film.
	AtOnce = 16
	// stillFor is how long a connection may take nothing, or TorBox send nothing. A player paused for longer opens
	// another when it goes on.
	stillFor = time.Minute
	// A file is opened so often in a row with nothing more of it read: halfway through a film for longer than TorBox isn't
	// asked again (missFor), but a player that has nothing yet is told soon.
	tries, triesFirst = 7, 3
)

// Keys is what it plays with, read anew for each request: changed in Sign-in details, a film that plays goes on.
type Keys struct {
	TorBox string // the API key
	Secret string // what signs an address
}

// Server answers GET and HEAD on /stream/{release}/{file}/{name}?s={signature}, and /health.
type Server struct {
	Keys func() Keys
	// Log takes a line for each thing that went wrong: a release's first characters and why, nothing else.
	Log func(string)

	box    *torBox
	files  *http.Client
	still  time.Duration
	rest   time.Duration // before opening a file again, longer each time
	scheme string        // https; a test's own is http
	places chan struct{}
	open   atomic.Int64
	most   atomic.Int64
	films  films
}

// New is a Server that asks TorBox's API at api.
func New(api string, keys func() Keys, log func(string)) *Server {
	return &Server{
		Keys: keys, Log: log, box: newTorBox(api, time.Now), files: filesClient(public),
		still: stillFor, rest: 250 * time.Millisecond, scheme: "https", places: make(chan struct{}, AtOnce),
	}
}

// Playing is how many connections a file is going out on.
func (s *Server) Playing() int { return int(s.open.Load()) }

// Most is how many it has been at once.
func (s *Server) Most() int { return int(s.most.Load()) }

// Files is what TorBox has in a release: each file's path there, and its size.
func (s *Server) Files(ctx context.Context, hash string) (map[string]int64, error) {
	s.box.use(s.Keys().TorBox)
	r, err := s.box.known(ctx, strings.ToLower(hash))
	files := map[string]int64{}
	for _, f := range r.files {
		files[f.path] = f.size
	}
	if err != nil {
		err = plain(err)
	}
	return files, err
}

// Missing is whether Files failed for want of that release alone, and not because TorBox can't be asked.
func Missing(err error) bool {
	return errors.Is(err, errGone) || errors.Is(err, errLost) || errors.Is(err, errSoon)
}

// HTTP is the server to listen with. A film takes hours, so there is no limit on the whole of an answer; each write has
// its own (stillFor).
func (s *Server) HTTP() *http.Server {
	return &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
}

// Serve answers on l until ctx ends; what still plays ends with it.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	srv := s.HTTP()
	done := make(chan error, 1)
	go func() { done <- srv.Serve(l) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	_ = srv.Close()
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	for range AtOnce { // each place is free again only when its film has ended
		s.places <- struct{}{}
	}
	return nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Accel-Buffering", "no") // the household's proxy (nginx) would write a film to its own disk on the way
	read := r.Method == http.MethodGet || r.Method == http.MethodHead
	if read && r.URL.Path == "/health" {
		_, _ = io.WriteString(w, "ok\n")
		return
	}
	keys := s.Keys()
	hash, id, ok := proved(r.URL, keys.Secret, s.box.now())
	if !read || !ok {
		say(w, http.StatusNotFound, "Not found")
		return
	}
	s.box.use(keys.TorBox)
	f, err := s.box.find(r.Context(), hash, id)
	if err != nil {
		s.refuse(w, r, hash, err)
		return
	}

	// The name is TorBox's, so the kind is taken only where it is a film's, a song's or subtitles.
	kind := kindOf(f.path)
	tag := `"` + hash[:16] + "-" + id + `"`
	h.Set("Content-Type", kind)
	h.Set("Accept-Ranges", "bytes")
	h.Set("ETag", tag)
	asked := r.Header.Get("Range")
	if on := r.Header.Get("If-Range"); on != "" && on != tag {
		asked = ""
	}
	want, part, err := parseRange(asked, f.size)
	if err != nil {
		h.Set("Content-Range", fmt.Sprintf("bytes */%d", f.size))
		say(w, http.StatusRequestedRangeNotSatisfiable, "No such part")
		return
	}
	status := http.StatusOK
	if part {
		status = http.StatusPartialContent
		h.Set("Content-Range", want.of(f.size))
	}
	h.Set("Content-Length", strconv.FormatInt(want.length(), 10))
	if r.Method == http.MethodHead {
		w.WriteHeader(status)
		return
	}
	select {
	case s.places <- struct{}{}:
	default:
		s.refuse(w, r, hash, errFull)
		return
	}
	if n := s.open.Add(1); n > s.most.Load() {
		s.most.Store(n) // near enough: it is only told
	}
	defer func() { s.open.Add(-1); <-s.places }()
	if name := hash + "/" + id; s.films.begin(name, s.box.now()) {
		defer func() { s.films.end(name, s.box.now()) }()
	} else {
		s.refuse(w, r, hash, errEnding)
		return
	}
	s.play(w, r, hash, f, want, status)
}

var (
	errFull   = errors.New("too many play at once")
	errEnding = errors.New("it starts again as a new version once what plays has ended")
)

// play sends a part of a file. What TorBox breaks off is opened again from there; with nothing more to be had, the
// connection is cut, so that the player knows it doesn't have it all.
func (s *Server) play(w http.ResponseWriter, r *http.Request, hash string, f file, want span, status int) {
	out := http.NewResponseController(w)
	buf := make([]byte, 128<<10)
	begun, failed := false, 0
	defer func() { _ = out.SetWriteDeadline(time.Time{}) }() // the connection may be used again
	for {
		ctx, cancel := context.WithCancel(r.Context())
		body, err := s.from(ctx, f, want)
		if err == nil {
			var n int64
			var gone bool
			n, gone, err = s.pass(w, out, body, cancel, buf, want.length(), func() {
				if !begun { // with its first bytes in hand: until then it can still say what is wrong
					w.WriteHeader(status)
					begun = true
				}
			})
			body.Close()
			want.first += n
			if n > 0 {
				failed = 0
			}
			if gone || want.length() == 0 {
				cancel()
				_ = out.Flush()
				return
			}
		}
		cancel()
		if r.Context().Err() != nil {
			return
		}
		failed++
		wait := s.rest << (failed - 1)
		most := tries
		if !begun {
			most = triesFirst
		}
		if failed >= most || errors.Is(err, errGone) || errors.Is(err, errLost) || errors.Is(err, errKey) || errors.Is(err, errSoon) || errors.Is(err, errAddress) {
			if !begun {
				s.refuse(w, r, hash, err)
				return
			}
			s.log(hash, "stopped halfway: "+plain(err).Error())
			panic(http.ErrAbortHandler)
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(wait):
		}
	}
}

// from opens a file at a part of it.
func (s *Server) from(ctx context.Context, f file, want span) (io.ReadCloser, error) {
	at, err := s.box.at(ctx, f)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(at)
	if err != nil || u.Scheme != s.scheme || u.Host == "" || u.User != nil {
		s.box.lapsed(f, at)
		return nil, errAddress
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil) // #nosec G704 -- TorBox's answer: https, and never opened at home (filesClient)
	if err != nil {
		return nil, errAddress
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", want.first, want.last))
	resp, err := s.files.Do(req) // #nosec G704 -- as above
	if err != nil {
		if errors.Is(err, errAddress) {
			s.box.lapsed(f, at)
		}
		return nil, plain(err)
	}
	got, size, ok := parseContentRange(resp.Header.Get("Content-Range"))
	switch {
	case resp.StatusCode == http.StatusPartialContent && ok && got == want && size == f.size:
		return resp.Body, nil
	case resp.StatusCode == http.StatusOK && want == span{0, f.size - 1} && resp.ContentLength == f.size:
		return resp.Body, nil
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errSlow
	}
	// Lapsed, or not the file it was: TorBox is asked where it is now.
	s.box.lapsed(f, at)
	return nil, errAway
}

// pass hands on up to n bytes of body, and says how many went, and whether it was the player that left.
func (s *Server) pass(w io.Writer, out *http.ResponseController, body io.Reader, stop func(), buf []byte, n int64, begin func()) (sent int64, gone bool, err error) {
	late := time.AfterFunc(s.still, stop)
	defer late.Stop()
	for sent < n {
		late.Reset(s.still)
		got, err := body.Read(buf[:min(int64(len(buf)), n-sent)])
		late.Stop() // the time a player takes isn't TorBox's
		if got > 0 {
			begin()
			_ = out.SetWriteDeadline(time.Now().Add(s.still))
			if _, err := w.Write(buf[:got]); err != nil {
				return sent, true, nil
			}
			sent += int64(got)
		}
		if err != nil && sent < n {
			return sent, false, errAway
		}
	}
	return sent, false, nil
}

// refuse says why nothing plays. Never "not found" for a file that may only be out of reach.
func (s *Server) refuse(w http.ResponseWriter, r *http.Request, hash string, err error) {
	if r.Context().Err() != nil {
		return
	}
	for _, k := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Content-Type"} {
		w.Header().Del(k)
	}
	err = plain(err)
	s.log(hash, err.Error())
	switch {
	case errors.Is(err, errGone):
		say(w, http.StatusGone, "Gone")
	case errors.Is(err, errFull), errors.Is(err, errSlow), errors.Is(err, errSoon), errors.Is(err, errLost), errors.Is(err, errEnding):
		w.Header().Set("Retry-After", "30")
		say(w, http.StatusServiceUnavailable, "Try again soon")
	default:
		say(w, http.StatusBadGateway, "TorBox can't be reached")
	}
}

// plain is one of our own errors, which name no address; anything else is TorBox away.
func plain(err error) error {
	for _, e := range []error{errGone, errLost, errSoon, errSlow, errKey, errFull, errEnding, errAddress} {
		if errors.Is(err, e) {
			return e
		}
	}
	return errAway
}

func (s *Server) log(hash, why string) {
	if s.Log != nil {
		s.Log(hash[:8] + ": " + why)
	}
}

func say(w http.ResponseWriter, status int, words string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, words+"\n")
}

// kinds are those a system's own table may lack.
var kinds = map[string]string{
	".mkv": "video/x-matroska", ".mp4": "video/mp4", ".m4v": "video/mp4", ".avi": "video/x-msvideo", ".mov": "video/quicktime",
	".ts": "video/mp2t", ".m2ts": "video/mp2t", ".webm": "video/webm", ".wmv": "video/x-ms-wmv", ".mpg": "video/mpeg",
	".flac": "audio/flac", ".mp3": "audio/mpeg", ".m4a": "audio/mp4", ".srt": "application/x-subrip",
}

func kindOf(name string) string {
	ext := strings.ToLower(path.Ext(name))
	if k := kinds[ext]; k != "" {
		return k
	}
	if k := mime.TypeByExtension(ext); strings.HasPrefix(k, "video/") || strings.HasPrefix(k, "audio/") {
		return k
	}
	return "application/octet-stream"
}

// Local is whether an address to listen on is this machine's alone, or one of a tailnet's (another machine's can't be
// listened on).
func Local(host string) bool {
	if host == "localhost" {
		return true
	}
	a, err := netip.ParseAddr(host)
	return err == nil && (a.IsLoopback() || shared.Contains(a))
}
