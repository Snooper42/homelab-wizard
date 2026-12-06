package main

import (
	"context"
	"errors"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/history"
)

// lifecycleWords are how each action reads in the record.
var lifecycleWords = map[string]string{
	"start": "Started %s", "stop": "Stopped %s", "restart": "Restarted %s",
	"update": "Updated %s", "remove": "Removed %s (its data is kept)",
}

// recordLifecycle keeps what lifecycle did to each app.
func (h *homelab) recordLifecycle(action string, nightly bool, ids []string) {
	words, ok := lifecycleWords[action]
	if !ok {
		return
	}
	who := h.Who()
	if nightly {
		who = history.Nightly
	}
	for _, id := range ids {
		h.Record(action, id, who, strings.Replace(words, "%s", h.AppName(id), 1))
	}
}

// recordFinances keeps a Finances change, in words only (never an amount),
// and only for the household's own Finances: a member's are theirs.
func (h *homelab) recordFinances(froot, who, text string) {
	if froot == h.Root {
		h.Record("finances", "", who, text)
	}
}

// history is homelab history: what was done, newest first.
func (h *homelab) history(_ context.Context, args []string) error {
	fs := cli.NewFlags("history")
	var app, search string
	var limit int
	fs.StringVar(&app, "app", "", "")
	fs.StringVar(&search, "search", "", "")
	fs.IntVar(&limit, "limit", 50, "")
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New("homelab history [--app <id>] [--search <words>] [--limit <n>]")
	}
	entries, err := history.List(h.Root, history.Filter{App: app, Search: search, Limit: limit})
	if err != nil {
		return err
	}
	u := h.UI
	if u.JSON {
		cli.Emit(u, "history", entries)
		return nil
	}
	if len(entries) == 0 {
		u.Println("Nothing done yet that's kept here (starts, stops, updates, the watchdog's restarts, settings, Finances).")
		return nil
	}
	for _, e := range entries {
		u.Printf("%s  %s  (%s)\n", e.At.Local().Format("Mon 2 Jan 15:04"), e.Text, e.Who)
	}
	return nil
}
