package schedule

import (
	"os"
	"path/filepath"
	"strings"
)

// OptionalJob is a job only a homelab that turned it on has: installing puts it there while it is on and takes it away
// while it is off, and one that is off counts as missing nowhere.
type OptionalJob struct {
	Job
	On func(env map[string]string) bool
}

// StreamLabel is the job that plays TorBox's files without Decypharr (homelab links serve).
const StreamLabel = "com.homelab.stream"

// Optional are those there are.
var Optional = []OptionalJob{{
	Job: Job{Label: StreamLabel, Description: "play TorBox's films and shows without Decypharr", Args: []string{"links", "serve"}, RunAtLoad: true, KeepAlive: true},
	On:  func(env map[string]string) bool { return strings.EqualFold(strings.TrimSpace(env["STREAM"]), "on") },
}}

// Wanted are the jobs a homelab with these settings has.
func Wanted(env map[string]string) []Job {
	out := Jobs()
	for _, o := range Optional {
		if o.On(env) {
			out = append(out, o.Job)
		}
	}
	return out
}

// Unwanted are the optional ones that are off.
func Unwanted(env map[string]string) []Job {
	var out []Job
	for _, o := range Optional {
		if !o.On(env) {
			out = append(out, o.Job)
		}
	}
	return out
}

// Every is each job a homelab may have, on or off: what quit, resume and uninstall go through.
func Every() []Job {
	out := Jobs()
	for _, o := range Optional {
		out = append(out, o.Job)
	}
	return out
}

// helperBinary is the CLI inside the installed app's agent bundle; "" when there is none.
func helperBinary() string {
	p := filepath.Join(AppBundle, "Contents", "Library", "LoginItems", "Homelab Wizard Agent.app", "Contents", "MacOS", "homelab")
	if fi, err := os.Stat(p); goos != "darwin" || err != nil || fi.IsDir() {
		return ""
	}
	return p
}

// Binary is what j runs on this machine, given the homelab that asks. The agent is the app's own program on a Mac with
// the app; any other job is the CLI in the app's agent bundle, by its own path: an update stops what runs from
// Contents/Helpers.
func (j Job) Binary(bin string) string {
	own := helperBinary()
	if j.Label == agentLabel {
		own = AgentBinary()
	}
	if own != "" {
		return own
	}
	return bin
}
