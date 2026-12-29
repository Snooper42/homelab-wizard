package appscmd

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/asleep"
	"github.com/Snooper42/homelab-wizard/internal/catalog"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/ports"
	"github.com/Snooper42/homelab-wizard/internal/stopped"
)

// Sleep lets an app sleep while nobody uses it, or keeps it running (homelab sleep on|off <app>); one asleep as it is
// turned off is woken. With no app it lists them.
func (h *Cmd) Sleep(ctx context.Context, args []string) error {
	if len(args) == 0 {
		on, err := asleep.Sleeping(h.Root, h.EnvMap())
		if err != nil {
			return err
		}
		for _, a := range asleep.Apps {
			said := "always running"
			for _, id := range on {
				if id == a.ID {
					said = "sleeps while nobody uses it"
				}
			}
			h.UI.Printf("%-22s %s\n", a.ID, said)
		}
		return nil
	}
	if len(args) != 2 || args[0] != "on" && args[0] != "off" {
		return fmt.Errorf("usage: homelab sleep on|off <app>")
	}
	a, ok := h.Catalog.Get(args[1])
	if !ok {
		return fmt.Errorf("unknown app %q", args[1])
	}
	if _, ok := asleep.Get(a.ID); !ok {
		return fmt.Errorf("%s can't sleep: it may be needed while nobody has it open", a.Name())
	}
	if err := asleep.Set(h.Root, a.ID, args[0] == "on"); err != nil {
		return err
	}
	if args[0] == "on" {
		h.UI.OK("%s sleeps while nobody uses it; opening it wakes it (homelab sleep off %s)", a.Name(), a.ID)
		return nil
	}
	if stopped.Load(stopped.Path(h.Root))[a.ID].Why == asleep.Why {
		if err := h.Lifecycle("start")(ctx, []string{a.ID}); err != nil {
			return err
		}
	}
	h.UI.OK("%s keeps running", a.Name())
	return nil
}

// readyWait is how long start --ready waits for an app's page.
var readyWait = 3 * time.Minute

// waitReady waits until the apps with a page answer: one just woken is opened next.
func (h *Cmd) waitReady(ctx context.Context, apps []*catalog.App) error {
	ctx, cancel := context.WithTimeout(ctx, readyWait)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, a := range apps {
		url := ports.AppWebURL(h.Catalog, a, compose.MapLookup(h.EnvMap()))
		if url == "" {
			continue
		}
		for !answers(ctx, client, url) {
			select {
			case <-ctx.Done():
				return fmt.Errorf("%s started, but its page doesn't answer yet: open it in a minute", a.Name())
			case <-time.After(time.Second):
			}
		}
	}
	return nil
}

// answers: the page is there; a gateway's error says the app behind it isn't.
func answers(ctx context.Context, client *http.Client, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(url), nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode < 500
}
