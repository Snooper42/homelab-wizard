package notescmd

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/notes"
)

// status is homelab notes status [--json]: each vault, how it syncs, and
// whether it is up to date.
func (h *Cmd) status(ctx context.Context, args []string) error {
	fs := cli.NewFlags("notes status")
	asJSON := fs.Bool("json", false, "")
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	st, problems, err := h.gather(ctx)
	if err != nil {
		return err
	}
	if *asJSON || h.UI.JSON {
		cli.Emit(h.UI, "notes", st)
		return nil
	}
	for _, p := range problems {
		h.UI.Warn("%s", p)
	}
	if len(st.Vaults) == 0 {
		h.UI.Println("No vaults yet: homelab notes add <Vault> --via syncthing|livesync")
	} else {
		rows := [][]string{}
		for _, v := range st.Vaults {
			rows = append(rows, []string{v.Name, viaName(v.Via), StateWords(v), deviceNames(v.Devices)})
		}
		h.UI.Table([]string{"Vault", "Sync", "Status", "Devices"}, rows)
		for _, v := range st.Vaults {
			if v.TwoSyncs {
				h.UI.Warn("Two syncs: %s syncs through both Syncthing and LiveSync. Keep one, or edits can be lost.", v.Name)
			}
		}
	}
	for _, p := range st.PendingDevices {
		h.UI.Info("Waiting to join: %s (%s)", orUnnamed(p.Name), shortID(p.ID))
	}
	return nil
}

// gather is the notes' status; problems are why an app could not be asked.
func (h *Cmd) gather(ctx context.Context) (notes.Status, []string, error) {
	st := notes.Status{PendingDevices: []notes.PendingDevice{}, Vaults: []notes.Vault{}}
	env := h.EnvMap()
	apps, err := h.running(ctx)
	if err != nil {
		return st, nil, err
	}
	var problems []string
	root := h.syncRoot(env)
	if s, err := h.syncthing(apps); err == nil {
		me, vaults, pending, err := s.Vaults(ctx, root, h.outsideFolder(env))
		if err != nil {
			problems = append(problems, err.Error())
			st.Vaults = append(st.Vaults, stopped(folderVaults(root), notes.ViaSyncthing)...)
		} else {
			st.DeviceID, st.PendingDevices = me, pending
			st.Vaults = append(st.Vaults, vaults...)
		}
	} else {
		st.Vaults = append(st.Vaults, stopped(folderVaults(root), notes.ViaSyncthing)...)
	}
	address := h.couchAddress(env)
	if db, err := h.couchdb(apps, env); err == nil {
		vaults, err := db.Vaults(ctx, address)
		if err != nil {
			problems = append(problems, err.Error())
			st.Vaults = append(st.Vaults, stopped(envVaults(env), notes.ViaLiveSync)...)
		} else {
			st.Vaults = append(st.Vaults, vaults...)
		}
	} else {
		v := stopped(envVaults(env), notes.ViaLiveSync)
		for i := range v {
			v[i].Address = address
		}
		st.Vaults = append(st.Vaults, v...)
	}
	// A vault in both is synced twice.
	seen := map[string]int{}
	for _, v := range st.Vaults {
		seen[notes.Slug(v.Name)]++
	}
	for i, v := range st.Vaults {
		if seen[notes.Slug(v.Name)] > 1 {
			st.Vaults[i].TwoSyncs = true
		}
	}
	sort.SliceStable(st.Vaults, func(i, j int) bool {
		return strings.ToLower(st.Vaults[i].Name) < strings.ToLower(st.Vaults[j].Name)
	})
	return st, problems, nil
}

// stopped are vaults whose app is not running, by name.
func stopped(names []string, via string) []notes.Vault {
	out := []notes.Vault{}
	for _, n := range names {
		out = append(out, notes.Vault{Name: n, Via: via, State: notes.NotRunning, Devices: []notes.Device{}})
	}
	return out
}

// folderVaults are the vaults' folders on this Mac (SYNC_ROOT/Obsidian),
// for when Syncthing cannot be asked.
func folderVaults(syncRoot string) []string {
	entries, _ := os.ReadDir(notes.HostPath(syncRoot, ""))
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

// envVaults are the LiveSync vaults with a passphrase in .env, by slug, for
// when CouchDB cannot be asked.
func envVaults(env map[string]string) []string {
	var out []string
	for k := range env {
		if rest, ok := strings.CutPrefix(k, "LIVESYNC_"); ok {
			if slug, ok := strings.CutSuffix(rest, "_PASSPHRASE"); ok && slug != "" {
				out = append(out, strings.ToLower(strings.ReplaceAll(slug, "_", "-")))
			}
		}
	}
	sort.Strings(out)
	return out
}

func viaName(via string) string {
	if via == notes.ViaLiveSync {
		return "LiveSync"
	}
	return "Syncthing"
}

// StateWords is a vault's state in a few words: Up to date, Syncing,
// iPad offline, 2 conflicts, Not running.
func StateWords(v notes.Vault) string {
	switch v.State {
	case notes.NotRunning:
		return "Not running"
	case notes.Conflicts:
		if v.Conflicts == 1 {
			return "1 conflict"
		}
		return fmt.Sprintf("%d conflicts", v.Conflicts)
	case notes.Syncing:
		return "Syncing"
	case notes.DeviceOffline:
		var off []string
		for _, d := range v.Devices {
			if !d.Connected {
				off = append(off, orUnnamed(d.Name))
			}
		}
		if len(off) == 1 {
			return off[0] + " offline"
		}
		return fmt.Sprintf("%d devices offline", len(off))
	}
	return "Up to date"
}

func deviceNames(list []notes.Device) string {
	var out []string
	for _, d := range list {
		out = append(out, orUnnamed(d.Name))
	}
	if len(out) == 0 {
		return "–"
	}
	return strings.Join(out, ", ")
}

func orUnnamed(name string) string {
	if name == "" {
		return "A device"
	}
	return name
}

// shortID is a device ID's first group, as Syncthing shows it.
func shortID(id string) string {
	first, _, _ := strings.Cut(id, "-")
	return first
}
