package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
)

// SignupsKey is the .env setting that lets anyone who reaches Vaultwarden
// make an account.
const SignupsKey = "VAULTWARDEN_SIGNUPS_ALLOWED"

// signupsPath is there from before sign-ups open until Vaultwarden runs
// with them closed. The setting alone can't say so: it is closed first, so
// a close whose restart failed read as closed while Vaultwarden still took
// new accounts, and a Mac that restarted within the 10 minutes left them
// open for good.
func signupsPath(root string) string { return filepath.Join(root, "data", "signups-open.json") }

type signupsNote struct {
	Until time.Time `json:"until"`
}

// SignupsUntil is until when the homelab opened sign-ups, and whether it
// has yet to close them. A note that does not read is one long over.
func SignupsUntil(root string) (time.Time, bool) {
	data, err := os.ReadFile(signupsPath(root))
	if err != nil {
		return time.Time{}, false
	}
	var n signupsNote
	_ = json.Unmarshal(data, &n)
	return n.Until, true
}

// SignupsOpen says whether Vaultwarden may take new accounts: the setting
// is on, or it was and Vaultwarden has not been closed since.
func SignupsOpen(root string, env map[string]string) bool {
	on, _ := strconv.ParseBool(env[SignupsKey])
	_, waiting := SignupsUntil(root)
	return on || waiting
}

// OpenSignups opens sign-ups until the time given, noting it first: without
// the note nothing would close them if this ended halfway.
func (h *Homelab) OpenSignups(ctx context.Context, until time.Time) error {
	path := signupsPath(h.Root)
	data, err := json.Marshal(signupsNote{Until: until})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil { // #nosec G306 -- a time, nothing private
		return err
	}
	return h.setSignups(ctx, true, "up", "--detach")
}

// CloseSignups closes sign-ups, and forgets they were open only once
// Vaultwarden has started again with them closed.
func (h *Homelab) CloseSignups(ctx context.Context) error {
	return h.closeSignups(ctx, "up", "--detach")
}

// CloseOverdueSignups closes them with no one asking: a Vaultwarden stopped
// on purpose is made again closed but stays stopped, and one removed stays
// removed.
func (h *Homelab) CloseOverdueSignups(ctx context.Context) error {
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	switch st, _ := detect.Analyze(h.Catalog, containers).State("vaultwarden"); st {
	case detect.Running:
		return h.closeSignups(ctx, "up", "--detach")
	case detect.Stopped:
		return h.closeSignups(ctx, "up", "--no-start")
	}
	return h.closeSignups(ctx)
}

// closeSignups records them closed, and has Compose make Vaultwarden again
// with that (up), unless it isn't here to.
func (h *Homelab) closeSignups(ctx context.Context, up ...string) error {
	if err := h.setSignups(ctx, false, up...); err != nil {
		return err
	}
	if err := os.Remove(signupsPath(h.Root)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// signupsGrace is how long the command that opened sign-ups has to close
// them itself, before a scheduled job does.
const signupsGrace = 2 * time.Minute

// SignupsOverdue says whether sign-ups are open past their time.
func SignupsOverdue(root string, now time.Time) bool {
	until, waiting := SignupsUntil(root)
	return waiting && now.After(until.Add(signupsGrace))
}

// setSignups records the setting in .env and recreates Vaultwarden with it.
func (h *Homelab) setSignups(ctx context.Context, open bool, up ...string) error {
	f, err := envfile.Load(h.EnvFile)
	if err != nil {
		return err
	}
	f.Set(SignupsKey, strconv.FormatBool(open))
	if err := f.Save(); err != nil {
		return err
	}
	if len(up) == 0 {
		return nil
	}
	a, ok := h.Catalog.Get("vaultwarden")
	if !ok {
		return fmt.Errorf("the catalog has no vaultwarden app")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	return client.Compose(ctx, h.Project(a.File), a.Profiles, append(up, a.ID)...)
}
