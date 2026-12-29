package main

import (
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/progress"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
)

// How far Update now has come is told twice: to this window, as events, and
// in found.json, for the web page on a phone, which can't hear them.

// noteStep leaves the step for the web page: "failed" and "done" end it.
func noteStep(step string, percent int, why string) {
	f := selfupdate.LoadFound()
	f.Step, f.Percent, f.StepAt, f.Error = step, percent, time.Now(), why
	switch step {
	case "done":
		f = selfupdate.Found{Looked: f.Looked}
	case "failed":
		f.Step, f.Percent, f.StepAt = "", 0, time.Time{}
	}
	_ = selfupdate.SaveFound(f)
}

// updateIsIn takes the update this app was opened by off the list, so a phone
// that waits for it hears so now, not at the first look a minute later. Opened on the old build, it says why.
func updateIsIn() {
	f := selfupdate.LoadFound()
	if f.Step == "app" && !versionAtLeast(version, f.Version) {
		if why := selfupdate.Failure(); why != "" {
			noteStep("failed", 0, why)
		}
		return
	}
	if f.Step != "" && versionAtLeast(version, f.Version) {
		noteStep("done", 100, "")
	}
}

// updateShare is the running update's share done, between its steps.
type updateShare struct {
	mu    sync.Mutex
	step  string // files or app while it runs
	build bool   // a new build follows the files
	apps  map[string]float64
	last  int
}

func (u *updateShare) at(step string, build bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if step == "files" && u.step != "files" {
		u.apps = map[string]float64{}
	}
	u.step, u.build, u.last = step, build, 0
}

// app is one app's row while the files' part starts it.
func (u *updateShare) app(p progress.Update) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.step != "files" {
		return
	}
	switch {
	case p.Done:
		u.apps[p.App] = 1
	case p.Percent >= 0:
		u.apps[p.App] = max(u.apps[p.App], float64(p.Percent)/100*0.8)
	default:
		u.apps[p.App] = max(u.apps[p.App], 0)
	}
	sum := 0.0
	for _, s := range u.apps {
		sum += s
	}
	room := 90.0
	if u.build {
		room = 55
	}
	u.note("files", 5+int(min(0.9, sum/float64(len(u.apps)))*room))
}

func (u *updateShare) download(percent int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.step == "app" && percent >= 0 {
		u.note("app", 60+percent*35/100)
	}
}

// note writes a step that moved on; never back.
func (u *updateShare) note(step string, percent int) {
	if percent > u.last {
		u.last = percent
		noteStep(step, percent, "")
	}
}
