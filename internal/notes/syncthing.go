package notes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Syncthing is Syncthing's REST API, reached from this Mac.
type Syncthing struct {
	URL    string // e.g. http://localhost:8384
	APIKey string
	HTTP   *http.Client
	// Retry is how long to wait between tries while a new folder starts.
	Retry time.Duration
}

var guiAPIKeyRe = regexp.MustCompile(`(?s)<gui\b.*?<apikey>([^<]+)</apikey>`)

// SyncthingAPIKey is the API key in Syncthing's config.xml (in its /config
// folder). Syncthing writes it in lowercase, unlike the *arr apps' <ApiKey>.
func SyncthingAPIKey(configDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(configDir, "config.xml"))
	if err != nil {
		return "", fmt.Errorf("Syncthing's settings: %w", err)
	}
	m := guiAPIKeyRe.FindSubmatch(data)
	if m == nil {
		return "", errors.New("Syncthing's settings have no API key yet")
	}
	return strings.TrimSpace(string(m[1])), nil
}

// FolderID is a vault's Syncthing folder ID.
func FolderID(name string) string { return Prefix + Slug(name) }

// FolderPath is where a vault lives inside the Syncthing container
// (SYNC_ROOT is /data there).
func FolderPath(name string) string { return "/data/Obsidian/" + name }

// VaultPath is where the container sees the one vault kept outside
// SYNC_ROOT (NOTES_FOLDER in .env), such as a vault in Proton Drive.
const VaultPath = "/vault"

// HostPath is where a vault lives on this Mac.
func HostPath(syncRoot, name string) string { return filepath.Join(syncRoot, "Obsidian", name) }

// Ignored are what each device keeps to itself: Obsidian's open tabs, the
// trash, and the Mac's folder settings.
var Ignored = []string{".obsidian/workspace*.json", ".obsidian/workspace", ".trash/", ".DS_Store"}

// do sends one request with the API key, decoding a JSON answer into out.
func (s *Syncthing) do(ctx context.Context, method, path string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(s.URL, "/")+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", s.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Syncthing is not answering: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("Syncthing: %s %s: %s %s", method, strings.SplitN(path, "?", 2)[0], resp.Status, strings.TrimSpace(string(msg)))
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// MyID is this Mac's Syncthing device ID.
func (s *Syncthing) MyID(ctx context.Context) (string, error) {
	var st struct {
		MyID string `json:"myID"`
	}
	if err := s.do(ctx, http.MethodGet, "/rest/system/status", nil, &st); err != nil {
		return "", err
	}
	return st.MyID, nil
}

type stFolder struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Path    string `json:"path"`
	Devices []struct {
		DeviceID string `json:"deviceID"`
	} `json:"devices"`
}

// folders are the vaults' folders (their ID starts obsidian-).
func (s *Syncthing) folders(ctx context.Context) ([]stFolder, error) {
	var all []stFolder
	if err := s.do(ctx, http.MethodGet, "/rest/config/folders", nil, &all); err != nil {
		return nil, err
	}
	var out []stFolder
	for _, f := range all {
		if strings.HasPrefix(f.ID, Prefix) {
			out = append(out, f)
		}
	}
	return out, nil
}

// Has reports whether the vault has its folder.
func (s *Syncthing) Has(ctx context.Context, name string) bool {
	folders, _ := s.folders(ctx)
	for _, f := range folders {
		if f.ID == FolderID(name) {
			return true
		}
	}
	return false
}

// AddFolder makes the vault's folder at path in the container (FolderPath,
// or VaultPath for the vault outside SYNC_ROOT), shared with this Mac only
// (a device is added when it is accepted), with a year of old versions
// kept, and what each device keeps to itself ignored. It reports false
// when the folder was there already; its ignores are set either way.
func (s *Syncthing) AddFolder(ctx context.Context, name, path string) (added bool, err error) {
	id := FolderID(name)
	folders, err := s.folders(ctx)
	if err != nil {
		return false, err
	}
	exists := false
	for _, f := range folders {
		if f.ID == id {
			exists = true
		}
	}
	if !exists {
		me, err := s.MyID(ctx)
		if err != nil {
			return false, err
		}
		folder := map[string]any{
			"id":               id,
			"label":            name,
			"path":             path,
			"type":             "sendreceive",
			"fsWatcherEnabled": true,
			"devices":          []map[string]string{{"deviceID": me}},
			"versioning": map[string]any{
				"type":   "staggered",
				"params": map[string]string{"maxAge": "31536000"},
			},
		}
		if err := s.do(ctx, http.MethodPut, "/rest/config/folders/"+url.PathEscape(id), folder, nil); err != nil {
			return false, err
		}
	}
	// A new folder takes a moment to start; its ignores are refused until then.
	wait := s.Retry
	if wait == 0 {
		wait = time.Second
	}
	for try := 1; ; try++ {
		err = s.do(ctx, http.MethodPost, "/rest/db/ignores?folder="+url.QueryEscape(id), map[string]any{"ignore": Ignored}, nil)
		if err == nil || try == 5 {
			return !exists, err
		}
		select {
		case <-ctx.Done():
			return !exists, ctx.Err()
		case <-time.After(wait):
		}
	}
}

// EnsureGUIPassword gives Syncthing's web page a login when it has none;
// Syncthing keeps only the password's hash. It reports whether it set one.
func (s *Syncthing) EnsureGUIPassword(ctx context.Context, user, password string) (bool, error) {
	var gui struct {
		User     string `json:"user"`
		Password string `json:"password"`
	}
	if err := s.do(ctx, http.MethodGet, "/rest/config/gui", nil, &gui); err != nil {
		return false, err
	}
	if gui.Password != "" {
		return false, nil
	}
	if err := s.do(ctx, http.MethodPatch, "/rest/config/gui", map[string]string{"user": user, "password": password}, nil); err != nil {
		return false, err
	}
	return true, nil
}

// devices are Syncthing's devices other than this Mac, by ID, with their
// names, whether each is connected, and when each was last seen.
func (s *Syncthing) devices(ctx context.Context, me string) (map[string]Device, error) {
	var config []struct {
		DeviceID string `json:"deviceID"`
		Name     string `json:"name"`
	}
	if err := s.do(ctx, http.MethodGet, "/rest/config/devices", nil, &config); err != nil {
		return nil, err
	}
	var conns struct {
		Connections map[string]struct {
			Connected bool `json:"connected"`
		} `json:"connections"`
	}
	if err := s.do(ctx, http.MethodGet, "/rest/system/connections", nil, &conns); err != nil {
		return nil, err
	}
	var stats map[string]struct {
		LastSeen time.Time `json:"lastSeen"`
	}
	if err := s.do(ctx, http.MethodGet, "/rest/stats/device", nil, &stats); err != nil {
		return nil, err
	}
	out := map[string]Device{}
	for _, d := range config {
		if d.DeviceID == me {
			continue
		}
		dev := Device{ID: d.DeviceID, Name: d.Name, Connected: conns.Connections[d.DeviceID].Connected}
		// Syncthing says 1970 for a device never seen.
		if seen := stats[d.DeviceID].LastSeen; seen.Year() > 1970 {
			seen := seen.UTC()
			dev.LastSeen = &seen
		}
		out[d.DeviceID] = dev
	}
	return out, nil
}

// Pending are the devices that asked to connect and wait to be accepted.
func (s *Syncthing) Pending(ctx context.Context) ([]PendingDevice, error) {
	var pending map[string]struct {
		Name    string    `json:"name"`
		Address string    `json:"address"`
		Time    time.Time `json:"time"`
	}
	if err := s.do(ctx, http.MethodGet, "/rest/cluster/pending/devices", nil, &pending); err != nil {
		return nil, err
	}
	out := []PendingDevice{}
	for id, p := range pending {
		out = append(out, PendingDevice{ID: id, Name: p.Name, Address: p.Address, Time: p.Time.UTC()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// syncing reports whether a connected device still needs some of the folder.
func (s *Syncthing) syncing(ctx context.Context, folder string, devices []Device) (bool, error) {
	for _, d := range devices {
		if !d.Connected {
			continue
		}
		var c struct {
			Completion float64 `json:"completion"`
			NeedItems  int     `json:"needItems"`
		}
		q := url.Values{"folder": {folder}, "device": {d.ID}}
		if err := s.do(ctx, http.MethodGet, "/rest/db/completion?"+q.Encode(), nil, &c); err != nil {
			return false, err
		}
		if c.Completion < 100 || c.NeedItems > 0 {
			return true, nil
		}
	}
	return false, nil
}

// Vaults are Syncthing's vaults with their devices and state; conflicts
// and the LiveSync plugin are looked for in each vault's folder on this
// Mac: under syncRoot, or outside (NOTES_FOLDER) for the one at VaultPath.
func (s *Syncthing) Vaults(ctx context.Context, syncRoot, outside string) (me string, vaults []Vault, pending []PendingDevice, err error) {
	if me, err = s.MyID(ctx); err != nil {
		return "", nil, nil, err
	}
	folders, err := s.folders(ctx)
	if err != nil {
		return me, nil, nil, err
	}
	all, err := s.devices(ctx, me)
	if err != nil {
		return me, nil, nil, err
	}
	if pending, err = s.Pending(ctx); err != nil {
		return me, nil, nil, err
	}
	for _, f := range folders {
		name := f.Label
		if name == "" {
			name = strings.TrimPrefix(f.Path, "/data/Obsidian/")
		}
		v := Vault{Name: name, Via: ViaSyncthing, Devices: []Device{}}
		for _, d := range f.Devices {
			if dev, ok := all[d.DeviceID]; ok {
				v.Devices = append(v.Devices, dev)
			}
		}
		sort.Slice(v.Devices, func(i, j int) bool { return v.Devices[i].Name < v.Devices[j].Name })
		dir := HostPath(syncRoot, name)
		if f.Path == VaultPath && outside != "" {
			dir = outside
		}
		v.Conflicts = ConflictFiles(dir)
		v.TwoSyncs = HasLiveSync(dir)
		busy, err := s.syncing(ctx, f.ID, v.Devices)
		if err != nil {
			return me, nil, nil, err
		}
		v.State = state(v.Conflicts, busy, v.Devices)
		vaults = append(vaults, v)
	}
	return me, vaults, pending, nil
}

// ConflictFiles counts the notes Syncthing kept two versions of
// (name.sync-conflict-<date>-<time>-<device>.md) under dir, leaving out
// its old versions (.stversions).
func ConflictFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".stversions" {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.Contains(d.Name(), ".sync-conflict-") {
			n++
		}
		return nil
	})
	return n
}

// HasLiveSync reports whether the LiveSync plugin is in the vault at dir.
func HasLiveSync(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, ".obsidian", "plugins", "obsidian-livesync"))
	return err == nil && st.IsDir()
}

// ErrNotPending: Accept is only for a device that asked to connect.
var ErrNotPending = errors.New("that device hasn't asked to connect: it shows under Waiting to join once it has")

// AcceptDevice adds a device that asked to connect and shares every vault's
// folder with it, as Syncthing's own Add Device and Share would: the device
// by PUT, each folder by PATCH of its device list alone, so the folder's
// other settings stay as they are. It returns the device's name and the
// vaults now shared with it.
func (s *Syncthing) AcceptDevice(ctx context.Context, id string) (name string, shared []string, err error) {
	pending, err := s.Pending(ctx)
	if err != nil {
		return "", nil, err
	}
	var asked *PendingDevice
	for i := range pending {
		if pending[i].ID == id {
			asked = &pending[i]
		}
	}
	if asked == nil {
		return "", nil, ErrNotPending
	}
	if err := s.do(ctx, http.MethodPut, "/rest/config/devices/"+url.PathEscape(id), map[string]any{"deviceID": id, "name": asked.Name}, nil); err != nil {
		return "", nil, err
	}
	var all []map[string]any
	if err := s.do(ctx, http.MethodGet, "/rest/config/folders", nil, &all); err != nil {
		return asked.Name, nil, err
	}
	for _, f := range all {
		fid, _ := f["id"].(string)
		if !strings.HasPrefix(fid, Prefix) {
			continue
		}
		devices, _ := f["devices"].([]any)
		has := false
		for _, d := range devices {
			if m, _ := d.(map[string]any); m["deviceID"] == id {
				has = true
			}
		}
		label, _ := f["label"].(string)
		if label == "" {
			label = fid
		}
		if !has {
			devices = append(devices, map[string]any{"deviceID": id})
			if err := s.do(ctx, http.MethodPatch, "/rest/config/folders/"+url.PathEscape(fid), map[string]any{"devices": devices}, nil); err != nil {
				return asked.Name, shared, err
			}
		}
		shared = append(shared, label)
	}
	return asked.Name, shared, nil
}
