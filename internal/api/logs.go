package api

import "github.com/Snooper42/homelab-wizard/internal/logwatch"

// LogReport is homelab problems <app> --json (versioned; add fields only): what goes wrong in an app's log over the last
// day, and the same as a text to hand to someone who helps.
type LogReport struct {
	App      string             `json:"app"`
	Name     string             `json:"name"`
	Problems []logwatch.Problem `json:"problems"`
	// Help is the app, its state and version, its problems, and its last lines, with passwords, tokens, the domain and
	// whose homelab it is taken out.
	Help string `json:"help"`
}
