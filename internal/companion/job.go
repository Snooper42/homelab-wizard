package companion

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A call that takes a while (Back up now, an update). A browser gives a request up after a minute without a byte
// (Safari's own limit), and a proxy in front of the homelab does the same, so the page was told that a backup failed
// while it was being made, and the backup was cut off with the request (ISSUE-0137). So a page that says it can follow
// (JobHeader, or Accept: application/x-ndjson) gets an answer that is still coming in lines, with an empty one now and
// then to keep the line open; a change runs to its end on the computer whoever is listening; and the page that lost the
// line picks the answer up where it was, at /api/job/<id>.

// JobHeader is the ID, of its own making, a page sends with a call, to pick its answer up again under. The answer to a
// change that can be picked up says so with it.
const JobHeader = "X-Homelab-Job"

const (
	// jobKept is how long the answer to a change is kept after its end.
	jobKept = 15 * time.Minute
	// jobMax is the longest a change runs with nobody listening: update-all's own limit (3 hours), and some.
	jobMax = 4 * time.Hour
	// jobWeight is how much of a change's lines is kept: past it the oldest go.
	jobWeight = 8 << 20
)

// Changed by tests.
var (
	// jobBeat is how often a line is sent when there is nothing to say.
	jobBeat = 15 * time.Second
	// changeWait and readWait are how long a call may take before its answer comes in lines instead of at once. A change's
	// is short: from its first line on, the page knows it began.
	changeWait = time.Second
	readWait   = 10 * time.Second
)

// job is a call being answered, or answered.
type job struct {
	device string
	method string
	m      Method

	mu     sync.Mutex
	lines  [][]byte
	gone   int // how many of the first lines are no longer kept
	weight int
	spoke  bool // something came before the end: a step, a line a command printed
	done   bool
	ended  time.Time
	result any
	log    []string
	err    error
	news   chan struct{} // closed at each change, and replaced
}

func (j *job) changed() {
	close(j.news)
	j.news = make(chan struct{})
}

// add keeps one line of the answer.
func (j *job) add(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		b, _ = json.Marshal(map[string]any{"error": err.Error()})
	}
	j.lines = append(j.lines, append(b, '\n'))
	j.weight += len(b) + 1
	for j.weight > jobWeight && len(j.lines) > 1 {
		j.weight -= len(j.lines[0])
		j.lines[0] = nil
		j.lines = j.lines[1:]
		j.gone++
	}
}

func (j *job) event(name string, data any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.done {
		return
	}
	j.add(map[string]any{"event": name, "data": data})
	j.spoke = true
	j.changed()
}

func (j *job) answer(result any, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if err != nil {
		j.add(map[string]any{"error": err.Error()})
	} else {
		j.add(map[string]any{"result": result})
	}
	j.spoke = true
	j.changed()
}

// end is a Call's result: its lines as cli:log events, as they are when they come while it runs, and the answer.
func (j *job) end(result any, lines []string, err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.result, j.log, j.err = result, lines, err
	for _, l := range lines {
		j.add(map[string]any{"event": "cli:log", "data": l})
	}
	if err != nil {
		j.add(map[string]any{"error": err.Error()})
	} else {
		j.add(map[string]any{"result": result})
	}
	j.finish()
}

func (j *job) finish() {
	j.done, j.ended = true, time.Now()
	j.changed()
}

type liveKey struct{}

// Live is where a Call may say how far it is while it runs, as the desktop app's events (cli:step, job:app, cli:log);
// nil when whoever asked hears only its end.
func Live(ctx context.Context) func(name string, data any) {
	event, _ := ctx.Value(liveKey{}).(func(string, any))
	return event
}

// run does the call, and keeps its answer.
func (j *job) run(ctx context.Context, args []json.RawMessage) {
	defer func() {
		// Outside the server's own handler nothing else catches it, and the whole companion would go down with it.
		if p := recover(); p != nil {
			log.Printf("companion: %s: %v\n%s", j.method, p, debug.Stack())
			j.end(nil, nil, errors.New("it stopped by itself: homelab report says why"))
		}
	}()
	if j.m.Stream != nil {
		j.m.Stream(ctx, args, j.answer, j.event)
		j.mu.Lock()
		j.finish()
		j.mu.Unlock()
		return
	}
	j.end(j.m.Call(ctx, args))
}

// follows is whether whoever asks can read an answer in lines.
func follows(r *http.Request) bool {
	return jobID(r.Header.Get(JobHeader)) || strings.Contains(r.Header.Get("Accept"), "application/x-ndjson")
}

// jobID is whether id is one a page makes: 32 hex digits.
func jobID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// begin starts the call name for d. A change is kept under the page's ID and runs on when the page goes; asked for
// again under the same ID, it is the one already running, never a second one.
func (s *Server) begin(r *http.Request, d Device, name string, m Method, args []json.RawMessage) (j *job, kept bool) {
	j = &job{device: d.ID, method: name, m: m, news: make(chan struct{})}
	ctx, stop := r.Context(), context.CancelFunc(func() {})
	if m.Change {
		id := r.Header.Get(JobHeader)
		if kept = jobID(id); kept {
			if was := s.keep(d.ID+"/"+id, j); was != nil {
				return was, true
			}
		}
		ctx, stop = context.WithTimeout(context.WithoutCancel(ctx), jobMax)
	}
	if follows(r) && m.Stream == nil {
		ctx = context.WithValue(ctx, liveKey{}, j.event)
	}
	go func() {
		defer stop()
		j.run(ctx, args)
	}()
	return j, kept
}

// keep puts j under key, or gives the one already there; those that ended a while ago go.
func (s *Server) keep(key string, j *job) *job {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, old := range s.jobs {
		old.mu.Lock()
		if old.done && time.Since(old.ended) > jobKept {
			delete(s.jobs, k)
		}
		old.mu.Unlock()
	}
	if was := s.jobs[key]; was != nil {
		return was
	}
	if s.jobs == nil {
		s.jobs = map[string]*job{}
	}
	s.jobs[key] = j
	return nil
}

// reply answers with the call: at once as it always did when it ends soon and said nothing on the way, else in lines.
func (s *Server) reply(j *job, w http.ResponseWriter, r *http.Request, kept bool) {
	lines := j.m.Stream != nil
	if !lines {
		wait := readWait
		if j.m.Change {
			wait = changeWait
		}
		var late <-chan time.Time
		if follows(r) {
			t := time.NewTimer(wait)
			defer t.Stop()
			late = t.C
		}
		for !lines {
			j.mu.Lock()
			done, spoke, news := j.done, j.spoke, j.news
			j.mu.Unlock()
			if spoke && follows(r) {
				break
			}
			if done {
				if j.err != nil {
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": j.err.Error(), "log": j.log})
					return
				}
				writeJSON(w, http.StatusOK, map[string]any{"result": j.result, "log": j.log})
				return
			}
			select {
			case <-news:
			case <-late:
				lines = true
			case <-r.Context().Done():
				return
			}
		}
	}
	if kept {
		w.Header().Set(JobHeader, "kept")
	}
	j.stream(w, r, 0, func() bool { _, ok := s.device(r); return ok })
}

// stream sends the answer's lines from the from-th on, and each new one as it comes, until its end. A device removed on
// the computer meanwhile (paired) hears no more of it, as with the changes it follows (N23).
func (j *job) stream(w http.ResponseWriter, r *http.Request, from int, paired func() bool) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	// nginx (Nginx Proxy Manager) would keep the lines until there are enough of them.
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out := json.NewEncoder(w) // each line on its own, whatever an app said in it escaped
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	flush()
	beat := time.NewTicker(jobBeat)
	defer beat.Stop()
	for {
		j.mu.Lock()
		at := min(max(from-j.gone, 0), len(j.lines))
		send := j.lines[at:len(j.lines):len(j.lines)]
		from = j.gone + len(j.lines)
		done, news := j.done, j.news
		j.mu.Unlock()
		for _, l := range send {
			if out.Encode(json.RawMessage(l)) != nil {
				return
			}
		}
		if len(send) > 0 {
			flush()
		}
		if done {
			return
		}
		select {
		case <-news:
		case <-beat.C:
			if !paired() {
				return
			}
			if _, err := w.Write([]byte("\n")); err != nil {
				return
			}
			flush()
		case <-r.Context().Done():
			return
		}
	}
}

// job picks a change's answer up again, from the line the page has reached (?from=): only for the device that asked for
// it, as long as that device may still ask.
func (s *Server) job(w http.ResponseWriter, r *http.Request) {
	d, ok := s.device(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "this phone is not paired")
		return
	}
	if open, _ := s.opened(d, r); !open {
		failLocked(w, "locked")
		return
	}
	s.mu.Lock()
	j := s.jobs[d.ID+"/"+r.PathValue("id")]
	s.mu.Unlock()
	if j == nil {
		fail(w, http.StatusNotFound, "the homelab knows of no such job")
		return
	}
	if code, msg := allowed(d, j.m, s.encrypted(r)); code != 0 {
		fail(w, code, msg)
		return
	}
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	w.Header().Set(JobHeader, "kept")
	j.stream(w, r, max(from, 0), func() bool { _, ok := s.device(r); return ok })
}
