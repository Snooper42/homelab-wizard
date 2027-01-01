package appscmd

import (
	"slices"
	"strings"
)

// A command that changes the homelab waits its turn (internal/turn) behind
// any other that is changing it, from the app, a phone, the agent's
// nightly jobs, or a terminal, and says what it waits for. A preview never
// waits. Tidy Up keeps its own lock (media.Acquire); the agent and homelab
// serve run all the time and are not jobs, their jobs are.

// Changes reports whether the command line changes the homelab: Start,
// Stop, and Restart always; one app's update (Update all only applied);
// an automatic restore test, and a night's check; and anything else once applied. A plan a
// person answers yes to in a terminal takes its turn then (cli.GoAhead).
func Changes(cmd string, args []string) bool {
	switch cmd {
	case "media", "agent", "serve", "awake", "watchdog", "quit", "menu", "ollama":
		return false
	case "drives":
		// It refuses while another job runs rather than stop every app hours later, and takes its turn itself.
		return false
	case "start", "stop", "restart":
		return true
	case "update":
		return !hasArg(args, "--all") || applied(args)
	case "restore-test":
		return hasArg(args, "--auto") || applied(args)
	case "restore":
		return len(args) > 0 && args[0] == "check" || applied(args)
	case "up":
		// The startup's up waits for the drive first, then takes its turn
		// (RunInstall): waiting for a drive changes nothing.
		if waitsForMedia(args) {
			return false
		}
	}
	return applied(args)
}

func applied(args []string) bool {
	return hasArg(args, "--apply") || hasArg(args, "--yes") || hasArg(args, "-y") || hasArg(args, "--apply=true")
}

func waitsForMedia(args []string) bool {
	for _, x := range args {
		if x == "--wait-media" || strings.HasPrefix(x, "--wait-media=") {
			return true
		}
	}
	return false
}

func hasArg(args []string, a string) bool {
	for _, x := range args {
		if x == a {
			return true
		}
	}
	return false
}

// TurnWhat is what a command does, as another job waiting for it says it.
func (h *Cmd) TurnWhat(cmd string, args []string) string {
	var names []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if app, ok := h.Catalog.Get(a); ok {
			names = append(names, app.Name())
		}
	}
	apps := strings.Join(names, ", ")
	verb := map[string]string{"start": "Starting", "stop": "Stopping", "restart": "Restarting", "update": "Updating", "remove": "Removing", "rollback": "Rolling back"}[cmd]
	switch {
	case cmd == "update" && hasArg(args, "--nightly"):
		return "the nightly update"
	case cmd == "update" && hasArg(args, "--all"):
		return "Update all apps now"
	case cmd == "rollback" && slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--delete") }):
		return "deleting what a roll back set aside"
	case verb != "" && apps != "":
		return verb + " " + apps
	case cmd == "backup":
		return "a backup"
	case cmd == "restore-test":
		return "a restore test"
	case cmd == "restore" && hasArg(args, "app"):
		return "taking " + apps + " back to an earlier night"
	case cmd == "restore":
		return "the check of a backup"
	case cmd == "install" || cmd == "up":
		return "installing apps"
	case cmd == "fix":
		return "Fix it"
	case cmd == "cleanup":
		return "removing old containers"
	case cmd == "adopt":
		return "moving an app into the homelab"
	case cmd == "move":
		return "moving the homelab"
	case cmd == "upgrade":
		return "updating the homelab's files"
	case cmd == "uninstall":
		return "taking the homelab off this machine"
	case cmd == "person":
		return "a change to the household's people"
	}
	return "homelab " + cmd
}
