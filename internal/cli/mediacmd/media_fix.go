package mediacmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/library"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// fixWait is how long a part waits for another Library job to end, asking every fixAsk; tests shorten both.
var fixWait, fixAsk = 30 * time.Minute, 5 * time.Second

// fixEvent is where one part has got to.
type fixEvent struct {
	Type  string `json:"type"` // "fix"
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	State string `json:"state"` // looking, waiting, running, done, failed
	Done  int    `json:"done"`
	Of    int    `json:"of,omitempty"`
	Why   string `json:"why,omitempty"`
}

// fixer runs Fix all: each part by its own engine, one after another, only its progress said.
type fixer struct {
	h      *Cmd
	out    io.Writer
	events bool
	libs   []library.TidyLibrary
}

// mediaFix is homelab media fix: a look at every library, changing nothing; with --apply, everything found set right;
// undo puts the last one back, or one part of it; --new sets right only what arrived since the first look.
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
		return x.undo(ctx, f.rest[1:])
	case slices.Equal(f.rest, []string{"--new"}):
		return x.arrived(ctx)
	case slices.Equal(f.rest, []string{"--apply"}):
		return x.apply(ctx)
	case len(f.rest) == 0:
		return x.look(ctx, false)
	}
	return errors.New("homelab media fix [--apply | undo [<part>]]")
}

func (x *fixer) say(e fixEvent) {
	e.Type = "fix"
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
		st.Now = &library.FixNow{PID: os.Getpid(), Start: time.Now().UTC(), ID: id}
	}
	_ = st.Save(x.h.Root) // only what others see of it
}

// last is a library's newest runs, read again: each engine adds its own.
func (x *fixer) last(kind string) map[string]media.Run { return media.LoadRecord(x.h.Root).Last[kind] }

// progress keeps an engine's lines to itself but for how far it is.
type progress struct {
	buf  bytes.Buffer
	each func(done, of int)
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
			p.each(ev.Done, ev.Total)
		}
	}
}

// engine runs one job quietly, waiting its turn; its run as recorded.
func (x *fixer) engine(ctx context.Context, p library.FixPart, state, kind string, args ...string) (media.Run, error) {
	said := x.h.UI
	quiet := *said
	quiet.Out = &progress{each: func(done, of int) {
		x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: state, Done: done, Of: of})
	}}
	x.h.UI = &quiet
	defer func() { x.h.UI = said }()
	x.now(p.ID)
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
			x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: "failed", Why: err.Error()})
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

// arrs starts Radarr and Sonarr when Library rests them: a file is renamed only with them there to be told.
func (x *fixer) arrs(ctx context.Context) {
	x.h.wakeArr(ctx, func(string) {}, false)
}

// apply sets right everything found, a part at a time. A part that can't run doesn't stop the next.
func (x *fixer) apply(ctx context.Context) error {
	if err := x.look(ctx, true); err != nil {
		return err
	}
	run := &library.FixRun{At: time.Now().UTC(), Parts: []library.FixDone{}}
	fixed, freed := 0, map[string]bool{}
	for _, p := range library.FixHere(x.libs) {
		n, _ := library.FixCount(x.h.Root, p, x.last(p.Kind))
		// With an extra copy gone, the one kept may take the film's name now.
		if n == 0 && !(freed[p.Kind] && strings.HasSuffix(p.ID, "-names")) {
			continue
		}
		d := x.set(ctx, p, x.args(p, nil))
		if d.Done > 0 && p.Apply[0] == "dedupe" {
			freed[p.Kind] = true
		}
		if n > 0 || d.Done > 0 {
			run.Parts = append(run.Parts, d)
		}
		fixed += d.Done
		run.Stopped = ctx.Err() != nil
		// Kept after each part: one cut off still has its Undo.
		st := library.LoadFix(x.h.Root)
		st.Last = run
		if err := st.Save(x.h.Root); err != nil {
			return err
		}
		if run.Stopped {
			return errors.New("stopped")
		}
	}
	x.result(true, map[string]any{"fixed": fixed})
	return nil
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

// set runs one part and says what it came to.
func (x *fixer) set(ctx context.Context, p library.FixPart, args []string) library.FixDone {
	run, err := x.engine(ctx, p, "running", p.Kind, args...)
	num := func(k string) int { f, _ := run.Result[k].(float64); return int(f) }
	d := library.FixDone{ID: p.ID, Kind: p.Kind, Run: run.ID}
	switch {
	case p.ID == "books":
		d.Done, d.Run = max(num("changed"), num("covers")), ""
		failed, _ := run.Result["failed"].([]any)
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
	state := "done"
	if d.Why != "" {
		state = "failed"
	}
	x.say(fixEvent{ID: p.ID, Kind: p.Kind, State: state, Done: d.Done, Why: d.Why})
	return d
}

func (x *fixer) folder(kind string) string {
	for _, l := range x.libs {
		if l.Kind == kind {
			return l.Folder
		}
	}
	return ""
}

// undo puts back what the last Fix all did, newest part first; with a part, only that one.
func (x *fixer) undo(ctx context.Context, only []string) error {
	last := library.LoadFix(x.h.Root).Last
	if last == nil {
		return errors.New("there is nothing to undo")
	}
	x.arrs(ctx)
	back, why := 0, ""
	for i := len(last.Parts) - 1; i >= 0; i-- {
		d := last.Parts[i]
		if len(only) > 0 && !slices.Contains(only, d.ID) || !d.CanUndo(x.libs, media.LoadRecord(x.h.Root)) {
			continue
		}
		p := library.FixPart{ID: d.ID, Kind: d.Kind}
		kind, args := "trash", []string{"restore", d.Run}
		switch d.Kind {
		case "books":
			kind, args = "books", []string{"undo"}
		case "audiobooks":
			kind, args = "audiobooks", []string{"shelf-undo", d.Run}
		}
		if _, err := x.engine(ctx, p, "running", kind, args...); err != nil {
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
			why = err.Error()
			x.say(fixEvent{ID: d.ID, Kind: d.Kind, State: "failed", Why: why})
			continue
		}
		last.Parts[i].Undone = true
		back++
		st := library.LoadFix(x.h.Root)
		st.Last = last
		if err := st.Save(x.h.Root); err != nil {
			return err
		}
		x.say(fixEvent{ID: d.ID, Kind: d.Kind, State: "done"})
	}
	if back == 0 {
		if why == "" {
			why = "there is nothing left to undo"
		}
		return errors.New(why)
	}
	x.result(true, map[string]any{"back": back})
	return nil
}

// arrived sets right what came since each part was first looked at. What was there then waits for Fix all.
func (x *fixer) arrived(ctx context.Context) error {
	if err := x.look(ctx, false); err != nil {
		return err
	}
	for _, p := range library.FixHere(x.libs) {
		if !p.New {
			continue
		}
		ids, looked := library.FixIDs(x.h.Root, p, x.last(p.Kind))
		if !looked {
			continue
		}
		st := library.LoadFix(x.h.Root)
		known, seen := st.Known[p.ID]
		fresh := slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(known, id) })
		n, _ := library.FixCount(x.h.Root, p, x.last(p.Kind))
		// More than a look lists: which are new can't be told, so they wait too.
		if seen && len(fresh) > 0 && n <= len(ids) {
			x.set(ctx, p, x.args(p, fresh))
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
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
