package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/procattr"
)

// Runner executes commands. Swapped out in tests.
type Runner interface {
	// Output runs a command and returns stdout.
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
	// Stream runs a command connected to the terminal.
	Stream(ctx context.Context, dir, name string, args ...string) error
	// Pipe runs a command with stdout written to w.
	Pipe(ctx context.Context, w io.Writer, name string, args ...string) error
}

// ExecRunner runs real processes.
type ExecRunner struct {
	Stdout, Stderr io.Writer
}

// Output implements Runner.
func (r ExecRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := procattr.Hide(exec.CommandContext(ctx, name, args...))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Stopped at a time limit, a child of its own that still holds the
	// output is not waited for.
	cmd.WaitDelay = 5 * time.Second
	out, err := cmd.Output()
	if err != nil {
		return out, failed(name, args, stderr.String(), err)
	}
	return out, nil
}

// failed is a command's failure, with what it printed; a registry asking
// to wait a moment is ErrRegistryBusy too, so the caller can wait and try
// again.
func failed(name string, args []string, stderr string, err error) error {
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = err.Error()
	}
	if _, ok := briefLimit(msg); ok {
		return fmt.Errorf("%s %s: %s (%w)", filepath.Base(name), strings.Join(args, " "), msg, ErrRegistryBusy)
	}
	if askedToSignIn(msg) {
		return fmt.Errorf("%s %s: %s (%w)", filepath.Base(name), strings.Join(args, " "), msg, ErrRegistryRefused)
	}
	if tookTooLong(msg) {
		return fmt.Errorf("%s %s: %s (%w)", filepath.Base(name), strings.Join(args, " "), msg, ErrRegistrySlow)
	}
	return fmt.Errorf("%s %s: %s", filepath.Base(name), strings.Join(args, " "), msg)
}

// Stream implements Runner.
func (r ExecRunner) Stream(ctx context.Context, dir, name string, args ...string) error {
	cmd := procattr.Hide(exec.CommandContext(ctx, name, args...))
	cmd.Dir = dir
	cmd.Stdin = os.Stdin
	cmd.Stdout, cmd.Stderr = r.Stdout, r.Stderr
	if cmd.Stdout == nil {
		cmd.Stdout = os.Stdout
	}
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	// The end of what it printed, for why it failed: compose prints its
	// progress and its errors to stderr.
	tail := &tailBuffer{max: 8 << 10}
	cmd.Stderr = io.MultiWriter(cmd.Stderr, tail)
	err := cmd.Run()
	if err != nil {
		if _, ok := briefLimit(tail.String()); ok {
			return fmt.Errorf("%w (%w)", ErrRegistryBusy, err)
		}
		if askedToSignIn(tail.String()) {
			return fmt.Errorf("%w (%w)", ErrRegistryRefused, err)
		}
		if tookTooLong(tail.String()) {
			return fmt.Errorf("%s: %w (%w)", Why(tail.String()), ErrRegistrySlow, err)
		}
		if why := Why(tail.String()); why != "" {
			return fmt.Errorf("%s (%w)", why, err)
		}
	}
	return err
}

// ErrRegistryBusy is a registry asking to wait a moment between downloads
// (toomanyrequests, with a retry-after of seconds or less): not the hourly
// limit, so a download waits a little and tries again (whileBusy).
var ErrRegistryBusy = errors.New("the image registry is spacing out downloads; try again in a few minutes")

// retryAfter is a rate limit's wait in docker's output, as GitHub's and
// lscr.io's registries give it: "toomanyrequests: retry-after: 751.197µs".
var retryAfter = regexp.MustCompile(`(?i)toomanyrequests: retry-after: ([0-9.]+(?:ns|µs|us|ms|s|m))`)

// briefLimit reports a rate limit that asks to wait a minute or less.
func briefLimit(out string) (time.Duration, bool) {
	m := retryAfter.FindStringSubmatch(out)
	if m == nil {
		return 0, false
	}
	d, err := time.ParseDuration(strings.ReplaceAll(m[1], "µs", "us"))
	return d, err == nil && d <= time.Minute
}

// ErrRegistryRefused is a registry asking for a sign-in it doesn't need:
// Docker Hub does it now and then for a public image, and gives the image
// a moment later (the nightly run of Dec 26, 2026). An image that really
// needs one gets the same answer, so a download tries only twice more.
var ErrRegistryRefused = errors.New("the image registry refused the download; try again in a few minutes")

// askedToSignIn reports that answer. A wrong password is another one.
func askedToSignIn(out string) bool {
	return strings.Contains(strings.ToLower(out), "unauthorized: authentication required")
}

// ErrRegistrySlow is a registry that didn't answer in time: lscr.io's did it to single images of an install that
// was going well (the nightly runs of Dec 11 and 18, 2026). A connection turned down, or a name not found, is said at
// once: a firewall or being offline answers the same each time.
var ErrRegistrySlow = errors.New("the image registry didn't answer in time; try again in a few minutes")

// slowRegistry is that answer in docker's words, on a line that names a registry's address: a container's own
// time-out is something else.
var slowRegistry = regexp.MustCompile(`(?i)https://[^\n]*(tls handshake timeout|i/o timeout)`)

func tookTooLong(out string) bool { return slowRegistry.MatchString(out) }

// refusedTries are how many times more a download that was refused, or got no answer in time, is tried.
const refusedTries = 2

// RegistryBusyWaits are how long a download waits before each try again
// after ErrRegistryBusy, a little longer each time. The limit is a count
// per minute shared by every machine behind the same address (CI's
// runners; a household behind its provider's shared address), so the
// tries span several of its minutes: four tries within 50 seconds all
// met it (the nightly runs of Nov 4 and 5, 2026). Tests shorten them.
var RegistryBusyWaits = []time.Duration{10 * time.Second, 30 * time.Second, 60 * time.Second, 120 * time.Second}

// whileBusy runs try, and again after each of RegistryBusyWaits while the
// registry is busy, or after the first refusedTries of them when it refused or
// didn't answer in time;
// any other failure, or the last, is returned.
func whileBusy(ctx context.Context, try func() error) error {
	for i := 0; ; i++ {
		err := try()
		again := errors.Is(err, ErrRegistryBusy) || i < refusedTries && (errors.Is(err, ErrRegistryRefused) || errors.Is(err, ErrRegistrySlow))
		if !again || i == len(RegistryBusyWaits) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(RegistryBusyWaits[i]):
		}
	}
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	max int
	buf []byte
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string { return string(t.buf) }

var (
	errorLine = regexp.MustCompile(`(?i)\b(error|failed|denied|forbidden|unauthorized|toomanyrequests|too many requests|no such host|not found)\b`)
	queryPart = regexp.MustCompile(`\?[^\s"']*`)
	urlHost   = regexp.MustCompile(`https?://([^/\s"']+)`)
	// The host port in docker's "port taken" errors: "Bind for 0.0.0.0:4533
	// failed", "exposing port UDP 0.0.0.0:53", "host port for 0.0.0.0:53:…".
	takenPort = regexp.MustCompile(`(?i)(?:bind for|exposing port (?:tcp|udp)|host port for) [\d.]*:(\d+)`)
)

// goos is the system plainWhy advises for; tests replace it.
var goos = runtime.GOOS

// Why is the reason in docker's output, in a line: in plain words for the
// usual causes (a download rate limited or refused, a registry out of
// reach), wherever compose printed it, since a cancelled pull's "No such
// image" can follow it; else the last line that names an error, without the
// long signed query of a download address. "" when there is none.
func Why(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	last := ""
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if !errorLine.MatchString(l) {
			continue
		}
		if why := plainWhy(l); why != "" {
			return why
		}
		if last == "" {
			last = l
		}
	}
	if last == "" {
		return ""
	}
	last = queryPart.ReplaceAllString(last, "")
	if len(last) > 240 {
		last = last[:240] + "…"
	}
	return last
}

// plainWhy is a docker error line in plain words, for the usual causes; "" otherwise.
func plainWhy(line string) string {
	host := ""
	if m := urlHost.FindStringSubmatch(line); m != nil {
		host = m[1]
	}
	low := strings.ToLower(line)
	switch {
	case strings.Contains(low, "toomanyrequests") || strings.Contains(low, "too many requests"):
		if strings.Contains(low, "docker.io") || strings.Contains(low, "pull rate limit") {
			return "Docker Hub's download limit for this internet connection was reached; try again in an hour, or sign in with docker login (a free Docker account) for a higher limit"
		}
		return "the image registry's download limit was reached; try again in an hour"
	case host != "" && (strings.Contains(low, "forbidden") || strings.Contains(low, "denied") || strings.Contains(low, "unauthorized")):
		return "the image download from " + host + " was refused (a firewall, proxy, or the registry itself)"
	case host != "" && (strings.Contains(low, "no such host") || strings.Contains(low, "i/o timeout") || strings.Contains(low, "tls handshake timeout") || strings.Contains(low, "connection refused")):
		return "could not reach " + host + "; check the internet connection"
	case strings.Contains(low, "port is already allocated") || strings.Contains(low, "address already in use") || strings.Contains(low, "only one usage of each socket address") || strings.Contains(low, "ports are not available"):
		m := takenPort.FindStringSubmatch(line)
		if m == nil {
			return "a port the app needs is taken by another program on this machine"
		}
		if m[1] == "53" && goos == "windows" {
			return "port 53 (DNS), which AdGuard Home needs, is taken by Windows' Internet Connection Sharing (the Mobile hotspot service): in PowerShell as administrator run Set-Service SharedAccess -StartupType Disabled, then restart the PC"
		}
		if m[1] == "53" {
			return "port 53 (DNS), which AdGuard Home needs, is taken by another program on this machine (another DNS server or ad blocker); stop it, then try again"
		}
		return "port " + m[1] + " is taken by another program on this machine: stop that program, or give the app another port in Settings"
	}
	return ""
}

// Pipe implements Runner.
func (r ExecRunner) Pipe(ctx context.Context, w io.Writer, name string, args ...string) error {
	cmd := procattr.Hide(exec.CommandContext(ctx, name, args...))
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = w, &stderr
	if err := cmd.Run(); err != nil {
		return failed(name, args, stderr.String(), err)
	}
	return nil
}
