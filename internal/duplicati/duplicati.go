// Package duplicati talks to Duplicati's web API (version 2.1 and later),
// signing in with the web UI password: each backup job's last run, creating
// and running jobs, server-wide options, and test restores.
package duplicati

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// StaleAfter is how old a job's last good run may be: the weekly jobs plus
// a day of slack.
const StaleAfter = 8 * 24 * time.Hour

// ErrNoPassword means DUPLICATI_PASSWORD is empty.
var ErrNoPassword = errors.New("DUPLICATI_PASSWORD is empty")

// Job is one backup job's last run.
type Job struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	LastFinished time.Time `json:"lastFinished"` // the last run that completed
	LastError    time.Time `json:"lastError,omitempty"`
	ErrorMessage string    `json:"errorMessage,omitempty"`
	// Why it failed in a few words, and what to do (why.go); ErrorMessage is Duplicati's own.
	Why     string    `json:"why,omitempty"`
	Fix     string    `json:"fix,omitempty"`
	Size    string    `json:"size,omitempty"` // what it holds at the destination, e.g. "12.3 GB"
	State   string    `json:"state"`          // ok, failed, stale, or never
	NextRun time.Time `json:"nextRun"`        // when Duplicati will run it next; zero when not scheduled
	// What its last run was, for a hover on Backups: how long it took
	// (seconds; 0 when Duplicati did not say), what it holds of yours (its
	// sources' size, e.g. "48.2 GB", and how many files), how many
	// versions it keeps, and the folders it copies.
	Took     int      `json:"took,omitempty"`
	Holds    string   `json:"holds,omitempty"`
	Files    int      `json:"files,omitempty"`
	Versions int      `json:"versions,omitempty"`
	Sources  []string `json:"sources,omitempty"`
	// Its last weekly check (homelab backup-check): when, and what
	// Duplicati found wrong (empty: its files matched).
	Checked      time.Time `json:"checked,omitzero"`
	CheckProblem string    `json:"checkProblem,omitempty"`
}

// Client is a signed-in session with one Duplicati.
type Client struct {
	base string
	http *http.Client
	// password signs in again when the token runs out, which it does after
	// 15 minutes: a long backup is watched for hours.
	password string
	mu       sync.Mutex
	token    string
}

// Login signs in at baseURL (http://127.0.0.1:8200) with the web UI password.
func Login(ctx context.Context, baseURL, password string) (*Client, error) {
	if password == "" {
		return nil, ErrNoPassword
	}
	c := &Client{base: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 15 * time.Second}}
	c.password = password
	if _, err := c.signIn(ctx, ""); err != nil {
		return nil, err
	}
	return c, nil
}

// errRefused is an answer to a token, or a password, Duplicati doesn't take.
var errRefused = errors.New("Duplicati refused DUPLICATI_PASSWORD")

// signIn gets a token in place of old, unless another call already has.
func (c *Client) signIn(ctx context.Context, old string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != old {
		return c.token, nil
	}
	body, _ := json.Marshal(map[string]any{"Password": c.password, "RememberMe": false})
	var login struct{ AccessToken string }
	if err := c.send(ctx, http.MethodPost, "/api/v1/auth/login", "", body, &login); err != nil {
		return "", err
	}
	if login.AccessToken == "" {
		return "", errors.New("Duplicati did not return an access token")
	}
	c.token = login.AccessToken
	return c.token, nil
}

// Jobs signs in at baseURL and lists the jobs by name, judging each
// against now.
func Jobs(ctx context.Context, baseURL, password string, now time.Time) ([]Job, error) {
	c, err := Login(ctx, baseURL, password)
	if err != nil {
		return nil, err
	}
	return c.Jobs(ctx, now)
}

// Jobs lists the jobs by name, judging each against now.
func (c *Client) Jobs(ctx context.Context, now time.Time) ([]Job, error) {
	var list []struct {
		Backup struct {
			ID       string
			Name     string
			Sources  []string
			Metadata map[string]string
		}
	}
	if err := c.call(ctx, http.MethodGet, "/api/v1/backups", nil, &list); err != nil {
		return nil, err
	}
	jobs := make([]Job, 0, len(list))
	for _, item := range list {
		m := item.Backup.Metadata
		j := Job{ID: item.Backup.ID, Name: item.Backup.Name, LastFinished: parse(m["LastBackupFinished"]), LastError: parse(m["LastErrorDate"]), Size: m["TargetSizeString"],
			Holds: m["SourceSizeString"], Files: count(m["SourceFilesCount"]), Versions: count(m["BackupListCount"]), Sources: item.Backup.Sources}
		if started := parse(m["LastBackupStarted"]); !started.IsZero() && j.LastFinished.After(started) {
			j.Took = int(j.LastFinished.Sub(started).Round(time.Second) / time.Second)
		}
		switch {
		case !j.LastError.IsZero() && j.LastError.After(j.LastFinished):
			j.State, j.ErrorMessage = "failed", m["LastErrorMessage"]
			j.Why, j.Fix = Why(j.ErrorMessage)
		case j.LastFinished.IsZero():
			j.State = "never"
		case now.Sub(j.LastFinished) > StaleAfter:
			j.State = "stale"
		default:
			j.State = "ok"
		}
		jobs = append(jobs, j)
	}
	// Best effort: an older server without the proposed schedule still lists the jobs.
	if next, err := c.nextRuns(ctx); err == nil {
		for i := range jobs {
			jobs[i].NextRun = next[jobs[i].ID]
		}
	}
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].Name < jobs[b].Name })
	return jobs, nil
}

// nextRuns is when each job (by ID) runs next: the proposed schedule in
// Duplicati's server state, which its own "Next scheduled task" shows.
func (c *Client) nextRuns(ctx context.Context) (map[string]time.Time, error) {
	var st struct {
		ProposedSchedule []struct {
			Item1 string // the job's ID
			Item2 string // when
		}
	}
	if err := c.call(ctx, http.MethodGet, "/api/v1/serverstate", nil, &st); err != nil {
		return nil, err
	}
	next := map[string]time.Time{}
	for _, p := range st.ProposedSchedule {
		for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05"} {
			if t, err := time.Parse(layout, p.Item2); err == nil {
				next[p.Item1] = t
				break
			}
		}
	}
	return next, nil
}

// parse reads Duplicati's serialized dates (yyyyMMddTHHmmssZ, in UTC).
// count reads a number Duplicati keeps as text ("4210"); 0 when it is not one.
func count(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func parse(s string) time.Time {
	t, err := time.Parse("20060102T150405Z07:00", s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Restore restores paths (as Duplicati sees them, e.g. /source/appdata/...)
// from the newest version of the job named job into restorePath (e.g.
// /staging/restore-test), and waits up to wait for it to finish.
func (c *Client) Restore(ctx context.Context, job string, paths []string, restorePath string, wait time.Duration) error {
	id, err := c.jobID(ctx, job)
	if err != nil {
		return err
	}
	return c.restore(ctx, id, "now", paths, restorePath, false, wait)
}

// jobID is the ID of the job named job, in any case.
func (c *Client) jobID(ctx context.Context, job string) (string, error) {
	jobs, err := c.Jobs(ctx, time.Now())
	if err != nil {
		return "", err
	}
	id := ""
	for _, j := range jobs {
		if strings.EqualFold(j.Name, job) {
			id = j.ID
		}
	}
	if id == "" {
		return "", fmt.Errorf("Duplicati has no job named %q (docs/Automation.md lists the jobs)", job)
	}
	return id, nil
}

// restore is Restore from the version at when, in Duplicati's own words;
// with modes, each file gets the mode it had, else any account may read it.
func (c *Client) restore(ctx context.Context, id, when string, paths []string, restorePath string, modes bool, wait time.Duration) error {
	body, _ := json.Marshal(map[string]any{"paths": paths, "time": when, "restore_path": restorePath, "overwrite": true, "permissions": modes, "skip_metadata": false})
	var started struct {
		ID     int64
		Status string
	}
	if err := c.call(ctx, http.MethodPost, "/api/v1/backup/"+id+"/restore", body, &started); err != nil {
		return err
	}
	failed, err := c.waitTask(ctx, started.ID, "restore", wait)
	if err != nil {
		return err
	}
	if failed != "" {
		return fmt.Errorf("Duplicati's restore failed: %s", failed)
	}
	return nil
}

// Verify runs Duplicati's own check of job id's backup (its test, as
// Verify files on its page does): it downloads a sample of the backup's
// files and compares each with the hash it recorded. problem is what
// Duplicati said when the check failed (a damaged file is "Hash mismatch
// on file …"), empty when it passed; err is the check not running at all.
// It waits up to wait: Duplicati retries a bad file a few times first.
func (c *Client) Verify(ctx context.Context, id string, wait time.Duration) (problem string, err error) {
	var started struct{ ID int64 }
	if err := c.call(ctx, http.MethodPost, "/api/v1/backup/"+id+"/verify", []byte("{}"), &started); err != nil {
		return "", err
	}
	return c.waitTask(ctx, started.ID, "check", wait)
}

// errStillGoing is a task that hasn't ended yet.
var errStillGoing = errors.New("still going")

// waitTask waits for one of Duplicati's tasks to end: failed is its error
// when it failed, empty when it completed.
func (c *Client) waitTask(ctx context.Context, task int64, what string, wait time.Duration) (failed string, err error) {
	deadline := time.Now().Add(wait)
	for {
		var st struct {
			Status       string
			ErrorMessage string
		}
		if err := c.call(ctx, http.MethodGet, fmt.Sprintf("/api/v1/task/%d", task), nil, &st); err != nil {
			return "", err
		}
		switch st.Status {
		case "Completed":
			return "", nil
		case "Failed":
			if st.ErrorMessage == "" {
				st.ErrorMessage = "no reason given; see Duplicati's log"
			}
			return st.ErrorMessage, nil
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("the %s was %w after %s; see Duplicati's log", what, errStillGoing, wait)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(pollEvery):
		}
	}
}

// pollEvery is how often Restore and Verify ask whether the task finished.
var pollEvery = 2 * time.Second

// call asks Duplicati, signing in again once when the token has run out.
func (c *Client) call(ctx context.Context, method, path string, body []byte, out any) error {
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	err := c.send(ctx, method, path, token, body, out)
	if !errors.Is(err, errRefused) {
		return err
	}
	if token, err = c.signIn(ctx, token); err != nil {
		return err
	}
	return c.send(ctx, method, path, token, body, out)
}

func (c *Client) send(ctx context.Context, method, path, token string, body []byte, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Duplicati is not reachable: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errRefused
	case resp.StatusCode == http.StatusNotFound:
		return errors.New("this Duplicati has no /api/v1 (it needs version 2.1 or later)")
	case resp.StatusCode >= 300:
		return fmt.Errorf("Duplicati: %d %s", resp.StatusCode, strings.TrimSpace(string(data[:min(len(data), 200)])))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}
