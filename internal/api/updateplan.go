package api

// UpdatePlan is homelab update --all --json (versioned; add fields only): the apps Update apps would update, each
// with what its update brings as far as its project's releases say, and the apps held back. A page shows a row per
// app with a newer release; it changes nothing.
type UpdatePlan struct {
	Apps []UpdateApp `json:"apps"`
	// Held are the apps whose nightly updates are off: update --all leaves them alone.
	Held []HeldApp `json:"held"`
}

// HeldApp is an app whose nightly updates are off.
type HeldApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// ByUpdate: an update that failed turned them off, not a person. Not that its own was at fault: nothing kept says.
	ByUpdate bool `json:"byUpdate,omitempty"`
}

// UpdateApp is one app update --all would update.
type UpdateApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// News is what its releases say: "new" (a release newer than the one it runs), "current" (it runs the newest),
	// "newer" (a newest release is known, but the version it runs is not labelled or not among them), or "" (nothing
	// known: no releases page, or GitHub didn't answer in time).
	News string `json:"news"`
	// Running is the version it runs, when its image says.
	Running string `json:"running,omitempty"`
	// Newest is the newest release's tag, when one is known.
	Newest string `json:"newest,omitempty"`
	// Releases counts the releases newer than Running (News "new").
	Releases int `json:"releases,omitempty"`
	// Page is its project's releases page.
	Page string `json:"page,omitempty"`
	// Image is what its registry says, whatever its releases do: ImageReady (a pull brings another image than the one it
	// runs), ImageCurrent (the same one), or "" (the registry didn't answer, or the image is built here).
	Image string `json:"image,omitempty"`
	// Fixes are the critical security holes (CVE-…) in the image it runs that the newest one closes, with Image
	// "ready" and the daily image check in hand. None is not a promise that it has none.
	Fixes []string `json:"fixes,omitempty"`
}

// What UpdateApp.Image says.
const (
	ImageReady   = "ready"
	ImageCurrent = "current"
)
