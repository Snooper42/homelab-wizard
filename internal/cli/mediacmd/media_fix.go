package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
	"github.com/Snooper42/homelab-wizard/internal/notify"
)

// fixWait is how long a part waits for another Library job to end, asking every fixAsk; tests shorten both.
var fixWait, fixAsk = 30 * time.Minute, 5 * time.Second

// fixEvent is where one part has got to.
type fixEvent struct {
	Type  string `json:"type"` // "fix"
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	State string `json:"state"` // looking, waiting, running, checking, done, failed
	Done  int    `json:"done"`
	Of    int    `json:"of,omitempty"`
	Why   string `json:"why,omitempty"`
	Doing string `json:"doing,omitempty"`
}

// fixer runs Fix all: each part by its own engine, one after another, only its progress said.
type fixer struct {
	h      *Cmd
	out    io.Writer
	events bool
	libs   []library.TidyLibrary
	going  library.FixGoing // how far it is, as other windows and devices see it
	kept   time.Time        // when that was last written
	at     library.FixPart  // the part it last said it was on: a look that covers several goes down them
}

// mediaFix is homelab media fix: a look at every library, changing nothing; with --apply, everything found set right;
// undo puts the last one back, or one part of it; try sets right one thing of a part, and untry puts that back; --new sets right only what arrived since the first look.
func (h *Cmd) mediaFix(ctx context.Context, args []string) error {
	f := parseMediaFlags(args)
	home := HomeDir()
	x := &fixer{h: h, out: h.UI.Out, events: f.events, libs: library.Folders(h.Root, h.EnvMap(), home)}
	if st := library.LoadFix(h.Root); st.Running() != "" {
		return errors.New("Library is being tidied already")
	}
	defer x.now("")
	switch {
	case len(f.rest) > 0 && f.rest[0] == "undo":
		x.going.Action = "undo"
		return x.undo(ctx, f.rest[1:])
	case slices.Equal(f.rest, []string{"--new"}):
		x.going.Action = "new"
		return x.arrived(ctx)
	case len(f.rest) == 2 && f.rest[0] == "try":
		x.going.Action = "try"
		return x.try(ctx, f.rest[1])
	case len(f.rest) == 2 && f.rest[0] == "untry":
		x.going.Action = "untry"
		return x.undoTry(ctx, f.rest[1])
	case slices.Equal(f.rest, []string{"--apply"}):
		x.going.Action = "all"
		return x.apply(ctx)
	case len(f.rest) == 0:
		x.going.Action = "look"
		return x.look(ctx, false)
	}
	return errors.New("homelab media fix [--apply | undo [<part>] | try <part> | untry <part>]")
}

// awake keeps a Mac from going to sleep by itself until this ends: it may be left to run overnight. A closed lid still
// sleeps.
var awake = func(ctx context.Context) {
	if runtime.GOOS == "darwin" {
		_ = exec.CommandContext(ctx, "/usr/bin/caffeinate", "-i", "-w", strconv.Itoa(os.Getpid())).Start() // it runs all the same
	}
}

// fixKeep is how often a part's count is written down for other windows.
const fixKeep = 2 * time.Second

// step keeps where a part has got to, for other windows and devices: each change of state, and its count now and then.
func (x *fixer) step(e fixEvent) {
	was, had := x.going.Parts[e.ID]
	parts := map[string]library.FixStep{}
	for id, s := range x.going.Parts {
		if id != e.ID && s.State == "looking" {
			s.State = "looked" // one part at a time: the one before has been looked at
		}
		parts[id] = s
	}
	parts[e.ID] = library.FixStep{State: e.State, Done: e.Done, Of: e.Of, Why: e.Why, Doing: e.Doing}
	x.going.Parts = parts
	// A count's end, and the step after it, are always written: what comes next may be long, and say nothing for minutes.
	turn := e.Doing != was.Doing || was.Of > 0 && e.Of != was.Of || e.Of > 0 && e.Done >= e.Of
	if had && was.State == e.State && !turn && time.Since(x.kept) < fixKeep {
		return
	}
	x.now(e.ID)
}

func (x *fixer) say(e fixEvent) {
	e.Type = "fix"
	x.at = library.FixPart{ID: e.ID, Kind: e.Kind}
	x.step(e)
	if x.events {
		line, _ := json.Marshal(e)
		fmt.Fprintln(x.out, string(line))
		return
	}
	switch e.State {
	case "done":
		x.h.UI.OK("%s: %d", e.ID, e.Done)
	case "failed":
		x.h.UI.Warn("%s: %s", e.ID, e.Why)
	}
}

func (x *fixer) result(ok bool, more map[string]any) {
	if !x.events {
		return
	}
	m := map[string]any{"type": "result", "action": "fix", "ok": ok}
	for k, v := range more {
		m[k] = v
	}
	line, _ := json.Marshal(m)
	fmt.Fprintln(x.out, string(line))
}

// now keeps the part it's on, for other windows and devices; "" when it's over.
func (x *fixer) now(id string) {
	st := library.LoadFix(x.h.Root)
	if id == "" && (st.Now == nil || st.Now.PID != os.Getpid()) {
		return
	}
	st.Now = nil
	if id != "" {
		st.Now = &library.FixNow{PID: os.Getpid(), Start: time.Now().UTC(), ID: id, FixGoing: x.going}
		x.kept = time.Now()
	}
	_ = st.Save(x.h.Root) // only what others see of it
}

// last is a library's newest runs, read again: each engine adds its own.
func (x *fixer) last(kind string) map[string]media.Run { return media.LoadRecord(x.h.Root).Last[kind] }

// progress keeps an engine's lines to itself but for how far it is.
type progress struct {
	buf  bytes.Buffer
	each func(label string, done, of int)
}

func (p *progress) Write(b []byte) (int, error) {
	p.buf.Write(b)
	for {
		line, err := p.buf.ReadString('\n')
		if err != nil {
			p.buf.WriteString(line) // the rest of it is still to come
			return len(b), nil
		}
		if ev, ok := media.ParseEvent(line); ok && ev.Type == "progress" && ev.Total > 0 {
			p.each(ev.Label, ev.Done, ev.Total)
		}
	}
}

// shelfParts are the parts one look at the audiobooks covers, by what its engine calls each one's progress.
var shelfParts = map[string]string{
	"Narrator names":   "narrators",
	"Author pictures":  "pictures",
	"Audiobook series": "series",
}

// counted is an engine's count as the part it's about. One look covers several audiobook parts, and each is said by its
// own name; while one is set right, another's count (the look after it) isn't taken for its own.
func counted(p library.FixPart, state, label string, done, of int) fixEvent {
	e := fixEvent{ID: p.ID, Kind: p.Kind, State: state, Done: done, Of: of}
	if p.ID == "books" {
		e.Doing = label // looked up, their files read, then their covers: each counts from 0
	}
	if about := shelfParts[label]; about != "" && about != p.ID {
		if state == "looking" {
			e.ID = about
		} else {
			e.Done, e.Of = 0, 0
		}
	}
	return e
}

// engine runs one job quietly, waiting its turn; its run as recorded.
func (x *fixer) engine(ctx context.Context, p library.FixPart, state, kind string, args ...string) (media.Run, error) {
	said := x.h.UI
	quiet := *said
	quiet.Out = &progress{each: func(label string, done, of int) { x.say(counted(p, state, label, done, of)) }}
	x.h.UI = &quiet
	defer func() { x.h.UI = said }()
	x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: state})
	began := time.Now()
	for {
		err := x.h.mediaEngine(ctx, kind, args[0], append(slices.Clone(args[1:]), "--yes", "--events", "json"))
		if errors.Is(err, media.ErrBusy) && time.Since(began) < fixWait {
			x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: "waiting"})
			select {
			case <-ctx.Done():
				return media.Run{}, ctx.Err()
			case <-time.After(fixAsk):
			}
			continue
		}
		run := media.LoadRecord(x.h.Root).Last[kind][args[0]]
		if run.At.Before(began.UTC().Truncate(time.Second)) {
			run = media.Run{} // it never started
		}
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		return run, err
	}
}

// look checks each library once, only those never looked at with once; one that can't be is said and passed over.
func (x *fixer) look(ctx context.Context, once bool) error {
	x.arrs(ctx)
	done := map[string]bool{}
	for _, p := range library.FixHere(x.libs) {
		key := p.Kind + " " + p.Look[0]
		if done[key] {
			continue
		}
		done[key] = true
		if _, looked := library.FixCount(x.h.Root, p, x.last(p.Kind)); once && looked {
			continue
		}
		if _, err := x.engine(ctx, p, "looking", p.Kind, p.Look...); err != nil {
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
			x.say(fixEvent{ID: x.at.ID, Kind: x.at.Kind, State: "failed", Why: err.Error()})
		}
	}
	n := 0
	for _, p := range library.FixHere(x.libs) {
		c, _ := library.FixCount(x.h.Root, p, x.last(p.Kind))
		n += c
		if !x.events && c > 0 {
			x.h.UI.Info("%s: %d", p.ID, c)
		}
	}
	st := library.LoadFix(x.h.Root)
	st.Looked = time.Now().UTC()
	if err := st.Save(x.h.Root); err != nil {
		return err
	}
	if !once {
		x.result(true, map[string]any{"found": n})
	}
	return nil
}

// arrs starts Radarr and Sonarr when Library rests them, and waits until they answer: a file is renamed only with
// them there to be told, and the film series are Radarr's. They stay up to the end (restArr).
func (x *fixer) arrs(ctx context.Context) {
	x.h.arrUp(ctx)
}

// fixPasses is how many times what's left is tried in one Fix all.
const fixPasses = 3

// FixAgain is how long after a pass that something got in the way of the next one waits; tests shorten it.
var FixAgain = 2 * time.Minute

// fixStale is how old a look may be for Fix all to go by it, fixSame how long after the last one a new press (or one
// that was cut off) adds to it, so what the night did keeps its Undo, and fixTell how long one took to be told of.
const (
	fixStale = time.Hour
	fixSame  = 24 * time.Hour
	fixTell  = 10 * time.Minute
)

// apply sets right everything found, a part at a time. A part that can't run doesn't stop the next, and what's left is
// tried again; what stays as it was after that is kept, with why.
func (x *fixer) apply(ctx context.Context) error {
	awake(ctx)
	st := library.LoadFix(x.h.Root)
	if err := x.look(ctx, time.Since(st.Looked) < fixStale); err != nil {
		return err
	}
	st = library.LoadFix(x.h.Root)
	run := &library.FixRun{At: time.Now().UTC(), Parts: []library.FixDone{}}
	if st.Last != nil && (st.Open || time.Since(st.Last.At) < fixSame) {
		run.Parts = slices.DeleteFunc(st.Last.Parts, func(d library.FixDone) bool { return d.Undone || d.Done == 0 })
	}
	// What was tried first is part of it: one Undo puts it all back.
	for _, d := range st.Tried {
		if d.Done > 0 && !d.Undone {
			d.Row = nil
			run.Add(d)
		}
	}
	st.Last, st.Tried = run, nil
	st.Open = true
	if err := st.Save(x.h.Root); err != nil {
		return err
	}
	killed := make(chan os.Signal, 1)
	signal.Notify(killed, syscall.SIGTERM)
	defer signal.Stop(killed)

	// What there is to do, as it began: the counts go down while it works.
	x.going.Found = nil
	for _, p := range library.FixHere(x.libs) {
		if n, _ := library.FixCount(x.h.Root, p, x.last(p.Kind)); n > 0 {
			x.going.Found = append(x.going.Found, library.FixFound{ID: p.ID, Kind: p.Kind, N: n})
		}
	}
	fixed, tried, stuck := 0, map[string][]string{}, map[string]library.FixStuck{}
	booked, read := false, map[string]bool{} // read: looked at again since the last thing done there
	for pass := 1; pass <= fixPasses; pass++ {
		did, hindered := 0, false
		// What a scan or a review counts isn't counted again by setting it right: looked at after.
		counted := map[string]library.FixPart{}
		for _, p := range library.FixHere(x.libs) {
			last := x.last(p.Kind)
			n, _ := library.FixCount(x.h.Root, p, last)
			ids, _ := library.FixIDs(x.h.Root, p, last)
			// The books' Undo goes back to before their last apply, so there's one apply in a Fix all.
			if n == 0 || p.ID == "books" && booked {
				continue
			}
			d, left := x.set(ctx, p, x.args(p, nil))
			booked = booked || p.ID == "books" && d.Done > 0
			if d.Done > 0 {
				delete(read, p.Kind+" "+p.Look[0])
			}
			tried[p.ID] = ids
			for _, k := range left {
				stuck[k.Part+" "+k.ID] = k
			}
			did += d.Done
			hindered = hindered || d.Why != "" || d.Failed > 0
			if p.Apply[0] != p.Look[0] {
				counted[p.Kind+" "+p.Look[0]] = p
			} else {
				delete(counted, p.Kind+" "+p.Look[0]) // it says what's left itself
			}
			// With an extra copy gone, the one kept may take the film's name now.
			if d.Done > 0 && p.Apply[0] == "dedupe" {
				i := slices.IndexFunc(library.FixParts, func(q library.FixPart) bool { return q.Kind == p.Kind && strings.HasSuffix(q.ID, "-names") })
				counted[p.Kind+" names"] = library.FixParts[i]
			}
			run.Add(d)
			run.Stopped = ctx.Err() != nil
			// Kept after each part: one cut off still has its Undo.
			st := library.LoadFix(x.h.Root)
			st.Last = run
			if run.Stopped {
				// Pressed Stop: it's over. Told to end by the system (a restart): it carries on after.
				st.Open = len(killed) > 0
			}
			if err := st.Save(x.h.Root); err != nil {
				return err
			}
			if run.Stopped {
				return errors.New("stopped")
			}
		}
		for _, p := range library.FixHere(x.libs) {
			if _, ok := counted[p.Kind+" "+p.Look[0]]; !ok {
				continue
			}
			delete(counted, p.Kind+" "+p.Look[0])
			if _, err := x.engine(ctx, p, "looking", p.Kind, p.Look...); err != nil {
				if ctx.Err() != nil {
					return x.cut(len(killed) > 0)
				}
				hindered = true
			} else {
				read[p.Kind+" "+p.Look[0]] = true
			}
		}
		if x.left() == 0 || did == 0 && !hindered || pass == fixPasses {
			break
		}
		if hindered {
			select {
			case <-ctx.Done():
				return x.cut(len(killed) > 0)
			case <-time.After(FixAgain):
			}
		}
	}
	if err := x.prove(ctx, run, read); err != nil {
		return x.cut(len(killed) > 0)
	}
	for _, d := range run.Parts {
		fixed += d.Done
	}
	st = library.LoadFix(x.h.Root)
	st.Last, st.Open = run, false
	st.Stuck = x.stuck(run, tried, stuck)
	x.settled(&st, tried)
	for i, d := range run.Parts {
		run.Parts[i].Checked = d.Checked && !slices.ContainsFunc(st.Stuck, func(k library.FixStuck) bool { return k.Part == d.ID && k.Why == cameBack })
	}
	if err := st.Save(x.h.Root); err != nil {
		return err
	}
	// Left to itself, so it says when it's over; one that was watched doesn't.
	if time.Since(run.At) > fixTell {
		said := fmt.Sprintf("%d fixed", fixed)
		if n := len(st.Stuck); n > 0 {
			said += fmt.Sprintf(", %d need a look", n)
		}
		x.h.Alert(ctx, cli.DigestTopic, notify.Message{Kind: notify.KindLibrary, Title: "Library is tidied", Body: said, Priority: 2, Tags: []string{"sparkles"}})
	}
	x.result(true, map[string]any{"fixed": fixed, "stuck": len(st.Stuck)})
	return nil
}

// cameBack is said of what an engine set right and the library still has as it was.
const cameBack = "Fixed, but it came back"

// ProveAgain is how long Jellyfin gets to file a new collection before it's looked for again; tests shorten it.
var ProveAgain = 10 * time.Second

// proof reads a part's library again, in a run of its own: whether what was set right is really there isn't taken from the
// engine that said so. A Jellyfin still filing a collection is asked twice more while still finds something.
func (x *fixer) proof(ctx context.Context, p library.FixPart, still func() bool) error {
	for n := 0; ; n++ {
		if _, err := x.engine(ctx, p, "checking", p.Kind, p.Look...); err != nil {
			return err
		}
		if p.ID != "film-series" || n == 2 || !still() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(ProveAgain):
		}
	}
}

// prove reads again every library this Fix all changed, once each, but for those read since. One that can't be read now isn't called checked.
func (x *fixer) prove(ctx context.Context, run *library.FixRun, read map[string]bool) error {
	for _, p := range library.FixHere(x.libs) {
		i := slices.IndexFunc(run.Parts, func(d library.FixDone) bool { return d.ID == p.ID && d.Done > 0 && !d.Undone && !d.Checked })
		if i < 0 {
			continue
		}
		key := p.Kind + " " + p.Look[0]
		ok, done := read[key]
		if !done {
			err := x.proof(ctx, p, func() bool { n, _ := library.FixCount(x.h.Root, p, x.last(p.Kind)); return n > 0 })
			if ctx.Err() != nil {
				return ctx.Err()
			}
			ok = err == nil
			read[key] = ok
			x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: "done", Done: run.Parts[i].Done})
		}
		run.Parts[i].Checked = ok
	}
	return nil
}

// try sets right one thing of a part, the first of its list, and reads the library again to see that it took. Its Undo
// is its own.
func (x *fixer) try(ctx context.Context, id string) error {
	i := slices.IndexFunc(library.FixHere(x.libs), func(p library.FixPart) bool { return p.ID == id })
	if i < 0 {
		return fmt.Errorf("there is no %s to try here", id)
	}
	p := library.FixHere(x.libs)[i]
	st := library.LoadFix(x.h.Root)
	row, ok := library.FixFirst(x.h.Root, p, st.Stuck)
	if n, _ := library.FixCount(x.h.Root, p, x.last(p.Kind)); !ok || n == 0 {
		return errors.New("there is nothing left to try")
	}
	x.arrs(ctx)
	d, left := x.set(ctx, p, x.args(p, []string{row.ID}))
	d.Row = &row
	if d.Why == "" && len(left) > 0 {
		d.Why = left[0].Why
	}
	// Kept before it's checked: one cut off still has its Undo.
	keep := func() error {
		st := library.LoadFix(x.h.Root)
		run := library.FixRun{Parts: slices.DeleteFunc(st.Tried, func(o library.FixDone) bool { return o.Undone || o.ID == d.ID && o.Done == 0 })}
		run.Add(d)
		st.Tried = run.Parts
		return st.Save(x.h.Root)
	}
	if err := keep(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return errors.New("stopped")
	}
	if d.Done > 0 {
		still := func() bool { return library.FixHas(x.h.Root, p, row.ID) }
		err := x.proof(ctx, p, still)
		if ctx.Err() != nil {
			return errors.New("stopped")
		}
		st := library.LoadFix(x.h.Root)
		for i := range st.Tried {
			if t := &st.Tried[i]; t.ID == p.ID {
				t.Checked = err == nil && !still()
				if err == nil && !t.Checked {
					t.Why = cameBack
				}
				d = *t
			}
		}
		if err := st.Save(x.h.Root); err != nil {
			return err
		}
	} else if d.Why == "" {
		d.Why = "It changed since it was checked"
		if err := keep(); err != nil {
			return err
		}
	}
	x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: map[bool]string{true: "done", false: "failed"}[d.Checked], Done: d.Done, Why: d.Why})
	x.result(true, map[string]any{"tried": row.Name, "checked": d.Checked, "why": d.Why})
	return nil
}

// settled makes this Fix all where the library starts from: all but what it tried is new from now on, so what arrives
// before the first night, and what one fix brought to light, isn't left for another press. What it tried and is found
// again couldn't be set right, or was put back by hand. A part that couldn't run keeps waiting for a press.
func (x *fixer) settled(st *library.FixState, tried map[string][]string) {
	for _, p := range library.FixHere(x.libs) {
		if _, looked := library.FixCount(x.h.Root, p, x.last(p.Kind)); !p.New || !looked ||
			slices.ContainsFunc(st.Last.Parts, func(d library.FixDone) bool { return d.ID == p.ID && d.Why != "" }) {
			continue
		}
		if st.Known == nil {
			st.Known = map[string][]string{}
		}
		st.Known[p.ID] = append([]string{}, tried[p.ID]...)
		for _, k := range st.Stuck {
			if k.Part == p.ID && !slices.Contains(st.Known[p.ID], k.ID) {
				st.Known[p.ID] = append(st.Known[p.ID], k.ID)
			}
		}
	}
}

// cut ends a Fix all between two parts, to be carried on when the system ended it.
func (x *fixer) cut(carryOn bool) error {
	st := library.LoadFix(x.h.Root)
	st.Open = carryOn
	if st.Last != nil {
		st.Last.Stopped = true
	}
	_ = st.Save(x.h.Root)
	return errors.New("stopped")
}

// left is how many things the last looks still count.
func (x *fixer) left() (n int) {
	for _, p := range library.FixHere(x.libs) {
		c, _ := library.FixCount(x.h.Root, p, x.last(p.Kind))
		n += c
	}
	return n
}

// stuck are those tried that are still there: with the engine's why, or, where it said they were set right, that they
// came back. Nothing of a part that couldn't run at all is stuck: it says why itself.
func (x *fixer) stuck(run *library.FixRun, tried map[string][]string, why map[string]library.FixStuck) []library.FixStuck {
	var out []library.FixStuck
	for _, p := range library.FixHere(x.libs) {
		if i := slices.IndexFunc(run.Parts, func(d library.FixDone) bool { return d.ID == p.ID }); i >= 0 && run.Parts[i].Why != "" {
			continue
		}
		last := x.last(p.Kind)
		if p.Apply[0] == "dedupe" {
			for _, k := range why {
				if n, _ := library.FixCount(x.h.Root, p, last); k.Part == p.ID && n > 0 {
					out = append(out, k)
				}
			}
			continue
		}
		ids, _ := library.FixIDs(x.h.Root, p, last)
		names := library.FixNames(x.h.Root, p, last)
		for _, id := range ids {
			k, said := why[p.ID+" "+id]
			if !said && !slices.Contains(tried[p.ID], id) {
				continue // it came to light since: the next one sets it right
			}
			if !said {
				k = library.FixStuck{Part: p.ID, Kind: p.Kind, ID: id, Name: names[id], Why: cameBack}
			}
			out = append(out, k)
		}
	}
	slices.SortStableFunc(out, func(a, b library.FixStuck) int { return strings.Compare(a.Part+a.Name, b.Part+b.Name) })
	return out
}

// args are a part's, for every one found or only some.
func (x *fixer) args(p library.FixPart, only []string) []string {
	args := slices.Clone(p.Apply)
	if p.ID != "books" {
		return append(args, only...)
	}
	skip := []string{}
	books, _ := library.Review(x.h.Root)
	for _, b := range books {
		id := fmt.Sprint(b.ID)
		if b.Held || only != nil && !slices.Contains(only, id) {
			skip = append(skip, id)
		}
	}
	if len(skip) > 0 {
		args = append(args, "--skip", strings.Join(skip, ","))
	}
	return args
}

// set runs one part and says what it came to, and which it couldn't set right.
func (x *fixer) set(ctx context.Context, p library.FixPart, args []string) (library.FixDone, []library.FixStuck) {
	run, err := x.engine(ctx, p, "running", p.Kind, args...)
	num := func(k string) int { f, _ := run.Result[k].(float64); return int(f) }
	d, rows := library.FixDone{ID: p.ID, Kind: p.Kind}, run.Result["stuck"]
	switch {
	case p.ID == "books":
		d.Done, rows = max(num("changed"), num("covers")), run.Result["failed"]
		failed, _ := rows.([]any)
		d.Failed = len(failed)
		if d.Done > 0 {
			d.Stamp = library.CalibreStamp(x.folder("books"))
		}
	case p.Apply[0] == "dedupe":
		kept, _ := run.Result["kept"].([]any)
		d.Done, d.Failed = num("removed"), len(kept)
	default:
		d.Done, d.Failed = num("done"), num("failed")
		d.Why, _ = run.Result["held"].(string)
	}
	if err != nil && ctx.Err() == nil && d.Done == 0 {
		d.Why = err.Error()
	}
	if d.Done > 0 && p.ID != "books" {
		d.Runs = []string{run.ID}
	}
	var left []library.FixStuck
	list, _ := rows.([]any)
	for _, r := range list {
		m, _ := r.(map[string]any)
		said := func(keys ...string) string {
			for _, k := range keys {
				if v := m[k]; v != nil && v != "" {
					return fmt.Sprint(v)
				}
			}
			return ""
		}
		left = append(left, library.FixStuck{Part: p.ID, Kind: p.Kind, ID: said("id"), Name: said("name", "title"), Why: said("why", "error")})
	}
	state := "done"
	if d.Why != "" {
		state = "failed"
	}
	x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: state, Done: d.Done, Why: d.Why})
	return d, left
}

func (x *fixer) folder(kind string) string {
	for _, l := range x.libs {
		if l.Kind == kind {
			return l.Folder
		}
	}
	return ""
}

// undo puts back what the last Fix all did, the newest run first; with a part, only that one's.
func (x *fixer) undo(ctx context.Context, only []string) error {
	last := library.LoadFix(x.h.Root).Last
	if last == nil {
		return errors.New("there is nothing to undo")
	}
	return x.putBack(ctx, last.Parts, only, func(st *library.FixState) { st.Last = last })
}

// undoTry puts back what Try one did to a part.
func (x *fixer) undoTry(ctx context.Context, id string) error {
	tried := library.LoadFix(x.h.Root).Tried
	return x.putBack(ctx, tried, []string{id}, func(st *library.FixState) { st.Tried = tried })
}

// putBack undoes the runs of parts, or of only some, the newest first; keep puts them in the state after each.
func (x *fixer) putBack(ctx context.Context, parts []library.FixDone, only []string, keep func(*library.FixState)) error {
	x.arrs(ctx)
	type step struct {
		part int
		run  string
	}
	var steps []step
	rec := media.LoadRecord(x.h.Root)
	for i, d := range parts {
		if len(only) > 0 && !slices.Contains(only, d.ID) || !d.CanUndo(x.libs, rec) {
			continue
		}
		if d.ID == "books" {
			steps = append(steps, step{i, ""})
		}
		for _, run := range d.Runs {
			if !library.PutBack(rec, d.Kind, run) {
				steps = append(steps, step{i, run})
			}
		}
	}
	slices.SortStableFunc(steps, func(a, b step) int { return library.RunAt(b.run).Compare(library.RunAt(a.run)) })
	back, why := map[int]bool{}, ""
	for _, u := range steps {
		d := &parts[u.part]
		p := library.FixPart{ID: d.ID, Kind: d.Kind}
		kind, args := "trash", []string{"restore", u.run}
		switch {
		case d.ID == "books":
			kind, args = "books", []string{"undo"}
		case d.Kind == "audiobooks":
			kind, args = "audiobooks", []string{"shelf-undo", u.run}
		case d.ID == "film-series":
			kind, args = "movies", []string{"series-undo", u.run}
		}
		if _, err := x.engine(ctx, p, "running", kind, args...); err != nil {
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
			why = err.Error()
			x.say(fixEvent{ID: d.ID, Kind: d.Kind, State: "failed", Why: why})
			continue
		}
		d.Runs = slices.DeleteFunc(slices.Clone(d.Runs), func(r string) bool { return r == u.run })
		if d.Undone = len(d.Runs) == 0; d.Undone {
			back[u.part] = true
		}
		st := library.LoadFix(x.h.Root)
		keep(&st)
		delete(st.Known, d.ID) // what's found again isn't new: it waits for a press, not for tonight
		if err := st.Save(x.h.Root); err != nil {
			return err
		}
		if d.Undone {
			x.say(fixEvent{ID: d.ID, Kind: d.Kind, State: "done"})
		}
	}
	if len(back) == 0 {
		if why == "" {
			why = "there is nothing left to undo"
		}
		return errors.New(why)
	}
	x.result(true, map[string]any{"back": len(back)})
	return nil
}

// fresh are the things a part's last look found, and those of them that came since the first look; not ok where new
// things wait too, or it was never looked at.
func (x *fixer) fresh(p library.FixPart) (ids, fresh []string, ok bool) {
	if !p.New {
		return nil, nil, false
	}
	ids, ok = library.FixIDs(x.h.Root, p, x.last(p.Kind))
	if !ok {
		return nil, nil, false
	}
	known, seen := library.LoadFix(x.h.Root).Known[p.ID]
	n, _ := library.FixCount(x.h.Root, p, x.last(p.Kind))
	// More than a look lists: which are new can't be told, so they wait too.
	if !seen || n > len(ids) {
		return ids, nil, true
	}
	return ids, slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(known, id) }), true
}

// arriving is what came since the first look, by part.
func (x *fixer) arriving() (found []library.FixFound) {
	for _, p := range library.FixHere(x.libs) {
		if _, fresh, ok := x.fresh(p); ok && len(fresh) > 0 {
			found = append(found, library.FixFound{ID: p.ID, Kind: p.Kind, N: len(fresh)})
		}
	}
	return found
}

// arrived sets right what came since each part was first looked at. What was there then waits for Fix all.
func (x *fixer) arrived(ctx context.Context) error {
	// A Fix all cut off (a restart, the power) carries on first: it was asked for.
	if library.LoadFix(x.h.Root).Open {
		x.going.Action = "all"
		if err := x.apply(ctx); err != nil {
			return err
		}
		x.going = library.FixGoing{Action: "new"}
	}
	awake(ctx)
	if err := x.look(ctx, false); err != nil {
		return err
	}
	// Only what it will do is said to be under way: what waits for Fix all isn't.
	x.going.Found = x.arriving()
	for _, p := range library.FixHere(x.libs) {
		ids, fresh, ok := x.fresh(p)
		if !ok {
			continue
		}
		st := library.LoadFix(x.h.Root)
		if len(fresh) > 0 {
			_, left := x.set(ctx, p, x.args(p, fresh))
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
			st = library.LoadFix(x.h.Root)
			st.Stuck = append(slices.DeleteFunc(st.Stuck, func(k library.FixStuck) bool { return k.Part == p.ID && slices.Contains(fresh, k.ID) }), left...)
		}
		if st.Known == nil {
			st.Known = map[string][]string{}
		}
		st.Known[p.ID] = ids // one that couldn't be set right isn't tried every day
		if err := st.Save(x.h.Root); err != nil {
			return err
		}
	}
	return nil
}
