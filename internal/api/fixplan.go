package api

// FixPlan is homelab fix --json (versioned; add fields only): what Fix it would do, one item per kind, each with
// the apps it touches, so a page can show a row per app and, read again after, which were fixed. It changes nothing.
type FixPlan struct {
	// Runtime is false when the container runtime isn't running: Fix it starts it first, and can see nothing else yet.
	Runtime bool      `json:"runtime"`
	Items   []FixItem `json:"items"`
}

// FixItem is one kind of fix: down (start), unwell (restart, then recreate), changed (recreate on new settings),
// bouncer (reconnect the proxy to CrowdSec), space (remove unused images), jobs (install missing scheduled jobs).
type FixItem struct {
	Kind string   `json:"kind"`
	Apps []FixApp `json:"apps,omitempty"`
	Jobs []string `json:"jobs,omitempty"`
}

// FixApp is an app a fix touches.
type FixApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
