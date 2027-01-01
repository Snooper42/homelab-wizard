package outside

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Address is one the household has watched: a site ("https://example.com"),
// a port ("nas.local:445"), or a device by its name or number alone, which
// is pinged. It is only asked whether it answers.
type Address struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Quiet: a link to open and no more. It is never asked, so nothing is
	// said when it stops; only a site can be one.
	Quiet bool `json:"quiet,omitempty"`
	// Everyone: a site the household's members have on their own Home too.
	Everyone bool `json:"everyone,omitempty"`
}

// Site says an address opens in a browser.
func (a Address) Site() bool { return strings.Contains(a.Address, "://") }

// check is what is wrong with it as typed. A link that is only opened may
// have what comes after ?, as many pages are found by it; one that is
// checked is named in alerts, so it may not (kind).
func (a Address) check() error {
	if !a.Quiet && !a.Everyone {
		_, err := kind(a.Address)
		return err
	}
	if !a.Site() {
		return errors.New("only a site can be opened: https://example.com")
	}
	if !a.Quiet {
		_, err := kind(a.Address)
		return err
	}
	u, err := url.Parse(a.Address)
	if err != nil {
		return errors.New("type a site: https://example.com")
	}
	u.RawQuery, u.Fragment, u.RawFragment, u.ForceQuery = "", "", "", false
	_, err = kind(u.String())
	return err
}

// Seen is how an address was at its last check.
type Seen struct {
	// Address it is of: one changed since has no last check.
	Address string    `json:"address"`
	Checked time.Time `json:"checked"`
	// Since is when it began to answer, or stopped.
	Since time.Time `json:"since"`
	// Ms is how long the answer took.
	Ms int `json:"ms,omitempty"`
	// Wrong is why it doesn't answer, "" when it does.
	Wrong string `json:"wrong,omitempty"`
}

const (
	maxAddresses = 50
	maxName      = 60
	// asked is how long an address has to answer, each of two times.
	asked = 8 * time.Second
)

// again is the pause before an address that gave no answer is asked once more.
var again = 2 * time.Second

func addressesFile(root string) string { return filepath.Join(root, "data", "addresses.json") }
func seenFile(root string) string      { return filepath.Join(root, "data", "addresses-seen.json") }

type addressRecord struct {
	Addresses []Address `json:"addresses"`
}

// Addresses are those watched, in the order added.
func Addresses(root string) ([]Address, error) {
	data, err := lockedfile.Read(addressesFile(root))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var r addressRecord
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("%s can't be read (%w): fix or remove it first", addressesFile(root), err)
	}
	return r.Addresses, nil
}

func lastSeen(root string) map[string]Seen {
	out := map[string]Seen{}
	if data, err := lockedfile.Read(seenFile(root)); err == nil {
		_ = json.Unmarshal(data, &out)
	}
	return out
}

// CheckName is the watchdog's name for an address's check: never an app's.
func CheckName(name string) string { return "address (" + name + ")" }

// Called is a check's name in an alert: an address's own, any other as it is.
func Called(check string) string {
	if name, ok := strings.CutPrefix(check, "address ("); ok {
		return strings.TrimSuffix(name, ")")
	}
	return check
}

var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)

func hostOK(h string) bool {
	if _, err := netip.ParseAddr(h); err == nil {
		return true
	}
	return len(h) <= 253 && hostName.MatchString(h)
}

// kind is how an address is asked: "http", "tcp" or "ping"; an error says
// what is wrong with what was typed.
func kind(address string) (string, error) {
	bad := errors.New("type a site (https://example.com), a device and port (nas.local:445), or a device alone (192.168.1.1)")
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !hostOK(u.Hostname()) {
			return "", bad
		}
		// It is shown on every device and said in alerts: no place for a password.
		if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "", errors.New("leave out any name, password, and everything from ? on: the address is shown on your devices")
		}
		return "http", nil
	}
	if hostOK(address) {
		return "ping", nil
	}
	host, port, err := net.SplitHostPort(address)
	if n, perr := strconv.Atoi(port); err != nil || perr != nil || n < 1 || n > 65535 || !hostOK(host) {
		return "", bad
	}
	return "tcp", nil
}

// AddAddress has an address watched, or gives the one of that name a new
// address.
func AddAddress(root, name, address string) error {
	a := Address{Name: name, Address: address}
	list, err := Addresses(root)
	if err != nil {
		return err
	}
	// Who sees it stays as it was, while it is still a site.
	was := slices.IndexFunc(list, func(b Address) bool { return strings.EqualFold(b.Name, strings.Join(strings.Fields(name), " ")) })
	a.Everyone = was >= 0 && list[was].Everyone && a.Site()
	return AddAddresses(root, []Address{a})
}

// AddAddresses is AddAddress for several: all of them, or none.
func AddAddresses(root string, more []Address) error {
	more = slices.Clone(more)
	for i, a := range more {
		a.Name, a.Address = strings.Join(strings.Fields(a.Name), " "), strings.TrimSpace(a.Address)
		if a.Name == "" {
			return errors.New("give it a name")
		}
		if len([]rune(a.Name)) > maxName {
			return fmt.Errorf("its name can have %d letters at most", maxName)
		}
		if err := a.check(); err != nil {
			return err
		}
		more[i] = a
	}
	var hushed []string
	err := changeAddresses(root, func(list []Address) ([]Address, error) {
		for _, a := range more {
			if i := slices.IndexFunc(list, func(b Address) bool { return strings.EqualFold(b.Name, a.Name) }); i >= 0 {
				a.Name = list[i].Name
				if a.Quiet && !list[i].Quiet {
					hushed = append(hushed, a.Name)
				}
				list[i] = a
				continue
			}
			list = append(list, a)
		}
		if len(list) > maxAddresses {
			return nil, fmt.Errorf("it watches %d addresses at most", maxAddresses)
		}
		return list, nil
	})
	// No longer checked: an alert it had open is over.
	for _, name := range hushed {
		if err == nil {
			err = forget(root, name)
		}
	}
	return err
}

// RemoveAddress stops watching one; whether it was watched.
func RemoveAddress(root, name string) (bool, error) {
	had := false
	err := changeAddresses(root, func(list []Address) ([]Address, error) {
		return slices.DeleteFunc(list, func(a Address) bool {
			is := a.Name == name
			had = had || is
			return is
		}), nil
	})
	if err != nil || !had {
		return had, err
	}
	return true, forget(root, name)
}

// forget lets go of an address's last check, and what the watchdog kept of it.
func forget(root, name string) error {
	if err := saveSeen(root, func(all map[string]Seen) { delete(all, name) }); err != nil {
		return err
	}
	return health.UpdateState(health.StatePath(root), func(s *health.State) { s.Forget(CheckName(name)) })
}

// Links are the sites the household's members have on their Home.
func Links(root string) ([]Address, error) {
	list, err := Addresses(root)
	return slices.DeleteFunc(list, func(a Address) bool { return !a.Everyone || !a.Site() }), err
}

func changeAddresses(root string, change func([]Address) ([]Address, error)) error {
	var bad error
	err := lockedfile.Update(addressesFile(root), 0o600, func(old []byte) ([]byte, bool) {
		var r addressRecord
		if len(old) > 0 {
			if err := json.Unmarshal(old, &r); err != nil {
				bad = fmt.Errorf("%s can't be read (%w): fix or remove it first", addressesFile(root), err)
				return nil, false
			}
		}
		if r.Addresses, bad = change(r.Addresses); bad != nil {
			return nil, false
		}
		if r.Addresses == nil {
			r.Addresses = []Address{}
		}
		data, err := json.MarshalIndent(r, "", "  ")
		return append(data, '\n'), err == nil
	})
	return errors.Join(err, bad)
}

func saveSeen(root string, change func(map[string]Seen)) error {
	return lockedfile.Update(seenFile(root), 0o600, func(old []byte) ([]byte, bool) {
		all := map[string]Seen{}
		_ = json.Unmarshal(old, &all)
		change(all)
		data, err := json.MarshalIndent(all, "", "  ")
		return append(data, '\n'), err == nil
	})
}

// CheckAddresses asks every watched address (or only the one named) and
// keeps how each was. A list that can't be read is a failing check of its
// own: silence would read as all well.
func CheckAddresses(ctx context.Context, root, only string, now time.Time) []health.Result {
	list, err := Addresses(root)
	if err != nil {
		return []health.Result{failed("watched addresses", err.Error())}
	}
	if only != "" {
		list = slices.DeleteFunc(list, func(a Address) bool { return !strings.EqualFold(a.Name, only) })
	}
	list = slices.DeleteFunc(list, func(a Address) bool { return a.Quiet })
	if len(list) == 0 {
		return nil
	}
	seen := make([]Seen, len(list))
	var wg sync.WaitGroup
	turn := make(chan struct{}, 8)
	for i, a := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			turn <- struct{}{}
			defer func() { <-turn }()
			seen[i] = ask(ctx, a, now)
		}()
	}
	wg.Wait()
	// Stopped halfway: what was cut short says nothing of the address.
	if ctx.Err() != nil {
		return nil
	}
	out := make([]health.Result, len(list))
	for i, a := range list {
		out[i] = result(CheckName(a.Name), seen[i].Wrong)
		out[i].Shown = a.Name
	}
	if err := saveSeen(root, func(all map[string]Seen) {
		for i, a := range list {
			if was, ok := all[a.Name]; ok && was.Address == a.Address && (was.Wrong == "") == (seen[i].Wrong == "") {
				seen[i].Since = was.Since
			}
			all[a.Name] = seen[i]
		}
	}); err != nil {
		out = append(out, failed("watched addresses", "how they were can't be kept: "+err.Error()))
	}
	return out
}

// ask asks an address, twice before it is said not to answer.
func ask(ctx context.Context, a Address, now time.Time) Seen {
	s := Seen{Address: a.Address, Checked: now, Since: now}
	for try := 0; ; try++ {
		began := time.Now()
		if s.Wrong = askOnce(ctx, a.Address); s.Wrong == "" {
			s.Ms = max(1, int(time.Since(began).Milliseconds()))
			return s
		}
		if try == 1 {
			return s
		}
		select {
		case <-ctx.Done():
			return s
		case <-time.After(again):
		}
	}
}

func askOnce(ctx context.Context, address string) string {
	ctx, cancel := context.WithTimeout(ctx, asked)
	defer cancel()
	how, err := kind(address)
	if err != nil {
		return "its address isn't one: " + err.Error()
	}
	switch how {
	case "http":
		r := health.Check(ctx, http.DefaultClient, "", address)
		var cert *tls.CertificateVerificationError
		if errors.As(r.Err, &cert) {
			// A router or NAS signs its own: it answered. A site's is its visitors' trouble too.
			if u, _ := url.Parse(address); atHome(u.Hostname()) {
				return ""
			}
			return "its certificate isn't valid"
		}
		if r.Err == nil && !r.OK() {
			return fmt.Sprintf("it answers with an error (HTTP %d)", r.Status)
		}
		return why(r.Err)
	case "tcp":
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
		if err == nil {
			_ = c.Close()
		}
		return why(err)
	}
	return ping(ctx, address)
}

// why is a failure in a few words, never the system's own.
func why(err error) string {
	var dns *net.DNSError
	var slow net.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &dns) && dns.IsNotFound:
		return "no device or site has that name"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &slow) && slow.Timeout():
		return "no answer in time"
	case strings.Contains(err.Error(), "refused"), strings.Contains(err.Error(), "nothing answers on its port"):
		return "nothing answers on its port"
	}
	return "no answer"
}

// ping asks a device by the system's own ping: a program needs an
// administrator to send one itself. A test stands in for it.
var ping = func(ctx context.Context, host string) string {
	program, err := exec.LookPath("ping")
	if err != nil {
		// The agent's PATH leaves out macOS' own place for it.
		program = "/sbin/ping"
	}
	count := "-c"
	if runtime.GOOS == "windows" {
		count = "-n"
	}
	// host starts with a letter or number (hostOK), so it is never read as an option.
	if exec.CommandContext(ctx, program, count, "1", host).Run() != nil {
		return "no answer"
	}
	return ""
}

// atHome is whether a host is on the home network (or the tailnet) by its
// name or number.
func atHome(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
	}
	if !strings.Contains(host, ".") {
		return true
	}
	return slices.ContainsFunc([]string{".local", ".lan", ".home", ".internal", ".home.arpa"}, func(end string) bool {
		return strings.HasSuffix(strings.ToLower(host), end)
	})
}

// addressRows are the watched addresses as Home lists them, beside the containers.
func addressRows(root string) []Other {
	list, _ := Addresses(root)
	if len(list) == 0 {
		return nil
	}
	seen := lastSeen(root)
	out := make([]Other, 0, len(list))
	for _, a := range list {
		o := Other{Name: a.Name, Address: a.Address, State: "running", Watched: !a.Quiet, Everyone: a.Everyone}
		if s, ok := seen[a.Name]; ok && !a.Quiet && s.Address == a.Address {
			since, checked := s.Since, s.Checked
			o.Since, o.Checked, o.Ms, o.Wrong = &since, &checked, s.Ms, s.Wrong
			if s.Wrong != "" {
				o.State = "silent"
			}
		}
		out = append(out, o)
	}
	return out
}
