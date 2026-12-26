package duplicati

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

// SmartRetention is the retention Duplicati's UI calls smart: one version
// a day for a week, one a week for four weeks, one a month for a year.
const SmartRetention = "1W:1D,4W:1W,12M:1M"

// NewJob is a backup job to create: AES-encrypted, zip-compressed, with
// smart retention, on a schedule.
type NewJob struct {
	Name        string
	Description string
	Sources     []string // folders as Duplicati sees them, ending in /
	Exclude     []string // folders to leave out, ending in /
	Target      string   // e.g. file:///destination/secrets
	Passphrase  string
	Every       string    // how often: 1D or 1W
	First       time.Time // the first scheduled run; later runs keep its time of day
	// Guard is a script Duplicati runs before each backup, which stops it
	// on failing (GuardPath); "" for none.
	Guard string
}

// Create adds the job and returns its ID. Duplicati refuses a name that
// is already taken.
func (c *Client) Create(ctx context.Context, j NewJob) (string, error) {
	if j.Passphrase == "" {
		return "", errors.New("a backup job needs an encryption passphrase")
	}
	type setting struct{ Name, Value string }
	type filter struct {
		Order      int
		Include    bool
		Expression string
	}
	filters := make([]filter, 0, len(j.Exclude))
	for i, x := range j.Exclude {
		filters = append(filters, filter{Order: i, Include: false, Expression: x})
	}
	settings := []setting{
		{"encryption-module", "aes"},
		{"compression-module", "zip"},
		{"dblock-size", "50mb"},
		{"passphrase", j.Passphrase},
		{"retention-policy", SmartRetention},
	}
	if j.Guard != "" {
		settings = append(settings, setting{GuardOption, j.Guard})
	}
	body, _ := json.Marshal(map[string]any{
		"Backup": map[string]any{
			"Name":        j.Name,
			"Description": j.Description,
			"Tags":        []string{"homelab"},
			"TargetURL":   j.Target,
			"Sources":     j.Sources,
			"Filters":     filters,
			"Settings":    settings,
		},
		"Schedule": map[string]any{
			"Repeat": j.Every,
			"Time":   j.First.UTC().Format(time.RFC3339),
		},
	})
	var created struct{ ID string }
	if err := c.call(ctx, http.MethodPost, "/api/v1/backups", body, &created); err != nil {
		return "", err
	}
	if created.ID == "" {
		return "", errors.New("Duplicati did not return the new job's ID")
	}
	return created.ID, nil
}

// Run queues a job's backup now.
func (c *Client) Run(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/api/v1/backup/"+id+"/run", nil, nil)
}

// RunNow runs a job's backup and waits for its end, up to wait: failed is Duplicati's own error when it failed. ended is
// false while it goes on by itself. say hears how far it is, and which backup (name turns an ID into its name) it waits
// behind; err is ErrStuck when nothing moves any more.
func (c *Client) RunNow(ctx context.Context, id string, wait time.Duration, name func(string) string, say func(string)) (failed string, ended bool, err error) {
	var started struct{ ID int64 }
	if err := c.call(ctx, http.MethodPost, "/api/v1/backup/"+id+"/run", nil, &started); err != nil {
		return "", false, err
	}
	if say != nil {
		watching, stop := context.WithCancelCause(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			c.watch(watching, id, name, say, func() { stop(ErrStuck) })
		}()
		defer func() { stop(nil); <-done }()
		ctx = watching
	}
	failed, err = c.waitTask(ctx, started.ID, "backup", wait)
	if err != nil && errors.Is(context.Cause(ctx), ErrStuck) {
		return "", false, ErrStuck
	}
	if errors.Is(err, errStillGoing) {
		return "", false, nil
	}
	return failed, err == nil, err
}

// Repair queues a rebuild of a job's local database from the backup at its
// destination: what a job made on a new machine needs before it can back
// up into a folder that already holds that job's backup.
func (c *Client) Repair(ctx context.Context, id string) error {
	return c.call(ctx, http.MethodPost, "/api/v1/backup/"+id+"/repair", []byte("{}"), nil)
}

// HasBackup says whether folder (on this machine) already holds Duplicati
// backup files.
func HasBackup(folder string) bool {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "duplicati-") {
			return true
		}
	}
	return false
}

// CloudOptions keep a backup from opening the files it made before. On a Mac a
// cloud drive's app (Proton Drive) keeps older files online only, and Duplicati,
// inside Docker, gets an input/output error for them: every backup went in, and
// then failed as it opened an old file to check a sample (the owner, Dec 26: 531
// of 612 files online only). Tried on 2.4.1.1 with files that can't be opened:
// no sample is taken, and old versions' files are deleted once all in them has
// expired, rather than read and packed again. What the check found, the restore
// test does: it has the Mac fetch the files first.
var CloudOptions = map[string]string{
	"backup-test-samples":  "0",
	"threshold":            "100",
	"small-file-size":      "1B",
	"small-file-max-count": "1000000",
}

// SetOptions sets server-wide options that every job uses (Settings ›
// Default options in the UI), such as send-http-url. Keys are given
// without the leading dashes.
func (c *Client) SetOptions(ctx context.Context, opts map[string]string) error {
	values := map[string]string{}
	for k, v := range opts {
		values["--"+strings.TrimLeft(k, "-")] = v
	}
	body, _ := json.Marshal(values)
	return c.call(ctx, http.MethodPatch, "/api/v1/serversettings", body, nil)
}

// List names what is in a folder as Duplicati sees it (e.g. /destination),
// to check a mount from its side.
func (c *Client) List(ctx context.Context, folder string) ([]string, error) {
	body, _ := json.Marshal(map[string]string{"path": strings.TrimRight(folder, "/") + "/"})
	var nodes []struct{ Text string }
	if err := c.call(ctx, http.MethodPost, "/api/v1/filesystem?showHidden=true", body, &nodes); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(nodes))
	for _, n := range nodes {
		names = append(names, strings.TrimRight(n.Text, "/"))
	}
	return names, nil
}

// Pause holds every scheduled backup until Resume (Duplicati's own Pause in
// its menu): Tidy Up pauses it while it moves files in the libraries.
func (c *Client) Pause(ctx context.Context) error {
	return c.call(ctx, http.MethodPost, "/api/v1/serverstate/pause", nil, nil)
}

// Resume lets the scheduled backups run again.
func (c *Client) Resume(ctx context.Context) error {
	return c.call(ctx, http.MethodPost, "/api/v1/serverstate/resume", nil, nil)
}
