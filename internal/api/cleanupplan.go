package api

// CleanupPlan is homelab cleanup --json (versioned; add fields only): the stopped containers an older setup left behind
// whose apps the homelab now runs itself. A page shows a row per container; it changes nothing. Volumes and folders are
// never in it: they go only from the CLI (--volumes), or by hand.
type CleanupPlan struct {
	Containers []CleanupContainer `json:"containers"`
}

// CleanupContainer is one old container cleanup would remove.
type CleanupContainer struct {
	// Name is the container's name; Image what it ran.
	Name  string `json:"name"`
	Image string `json:"image"`
	// App is the catalog app the homelab now runs in its place, AppName as people know it.
	App     string `json:"app"`
	AppName string `json:"appName"`
}
