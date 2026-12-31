// Package domainend reads when the household's domain runs out, from the registry that keeps its name (RDAP, RFC 9083),
// so the watchdog can say so while it can still be renewed.
//
// What leaves the computer is the name that was bought (example.co.uk) and nothing before it, over https, to the
// registry IANA's list names for its ending; the list itself is fetched whole, so IANA hears no name. A name nobody
// bought from a registry (a free DuckDNS one, home.lan) is never asked about.
package domainend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
	"github.com/Snooper42/homelab-wizard/internal/sitelogo"
)

const (
	day  = 24 * time.Hour
	week = 7 * day
	// Near is how long before the end the watchdog says so.
	Near = 30 * day
	// maxAnswer is far over what a registry says of one name, and over IANA's whole list (70 KB).
	maxAnswer = 1 << 20
)

// bootstrap is IANA's list of each ending's registry (RFC 9224).
var bootstrap = "https://data.iana.org/rdap/dns.json"

// errNoRegistry is an ending whose registry answers nobody, or only over plain http.
var errNoRegistry = errors.New("this ending's registry has no RDAP over https")

// Bought is the name the household bought in host: example.co.uk in apps.example.co.uk. ok is false for one it didn't
// buy from a registry.
func Bought(host string) (name string, ok bool) {
	host, err := idna.Lookup.ToASCII(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if err != nil || net.ParseIP(host) != nil {
		return "", false
	}
	// Not an ending of the public list's official part: a company's own (duckdns.org), or no ending at all (lan).
	ending, official := publicsuffix.PublicSuffix(host)
	if !official || ending == "arpa" || strings.HasSuffix(ending, ".arpa") {
		return "", false
	}
	name, err = publicsuffix.EffectiveTLDPlusOne(host)
	return name, err == nil
}

// client asks only over https, and never this computer or the home network, wherever a name or a redirect leads.
var client = func() *http.Client {
	public := sitelogo.Public
	dialer := &net.Dialer{Timeout: 8 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil || !public(net.ParseIP(host)) {
			return errors.New("that address is on this machine or the home network, not a registry's")
		}
		return nil
	}}
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 8 * time.Second},
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" {
				return errors.New("the registry sends it somewhere that is not https")
			}
			if len(via) > 3 {
				return errors.New("the registry sends it round too many times")
			}
			return nil
		},
	}
}

func get(ctx context.Context, c *http.Client, address string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", req.URL.Host, res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, maxAnswer)).Decode(out)
}

// registryOf is the https address IANA's list gives for name's ending, the longest that fits.
func registryOf(ctx context.Context, c *http.Client, name string) (string, error) {
	var list struct {
		// Each is two lists: endings, and their registry's addresses.
		Services [][][]string `json:"services"`
	}
	if err := get(ctx, c, bootstrap, &list); err != nil {
		return "", err
	}
	_, ending, _ := strings.Cut(name, ".")
	for ending != "" {
		for _, s := range list.Services {
			if len(s) != 2 || !slices.ContainsFunc(s[0], func(e string) bool { return strings.EqualFold(e, ending) }) {
				continue
			}
			for _, address := range s[1] {
				if u, err := url.Parse(address); err == nil && u.Scheme == "https" && u.Host != "" {
					return strings.TrimSuffix(address, "/") + "/", nil
				}
			}
			return "", errNoRegistry
		}
		_, ending, _ = strings.Cut(ending, ".")
	}
	return "", errNoRegistry
}

// Ask is when host's domain runs out, from its registry. Tests stand in for it.
var Ask = ask

func ask(ctx context.Context, host string) (time.Time, error) {
	name, ok := Bought(host)
	if !ok {
		return time.Time{}, errNoRegistry
	}
	c := client()
	defer c.CloseIdleConnections()
	registry, err := registryOf(ctx, c, name)
	if err != nil {
		return time.Time{}, err
	}
	var d struct {
		Name   string `json:"ldhName"`
		Events []struct {
			Action string `json:"eventAction"`
			Date   string `json:"eventDate"`
		} `json:"events"`
	}
	if err := get(ctx, c, registry+"domain/"+url.PathEscape(name), &d); err != nil {
		return time.Time{}, err
	}
	if !strings.EqualFold(strings.TrimSuffix(d.Name, "."), name) {
		return time.Time{}, errors.New("the registry answered about another name")
	}
	for _, e := range d.Events {
		if !strings.EqualFold(e.Action, "expiration") {
			continue
		}
		for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", time.DateOnly} {
			if t, err := time.Parse(layout, e.Date); err == nil {
				return t, nil
			}
		}
	}
	return time.Time{}, errors.New("the registry doesn't say when it runs out")
}

// record is data/domain-end.json.
type record struct {
	Domain string    `json:"domain"`
	Ends   time.Time `json:"ends,omitzero"`
	// Asked is when it was last asked, answered or not, and Next when to ask again.
	Asked time.Time `json:"asked"`
	Next  time.Time `json:"next"`
}

func path(root string) string { return filepath.Join(root, "data", "domain-end.json") }

func load(root, name string) record {
	var r record
	if data, err := lockedfile.Read(path(root)); err != nil || json.Unmarshal(data, &r) != nil || r.Domain != name {
		return record{Domain: name}
	}
	return r
}

func (r record) save(root string) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path(root)), 0o755); err != nil {
		return err
	}
	return lockedfile.Write(path(root), append(data, '\n'), 0o600)
}

// Kept is when host's domain runs out, as last heard; zero when that isn't known. It asks nobody.
func Kept(root, host string) time.Time {
	name, ok := Bought(host)
	if !ok {
		return time.Time{}
	}
	return load(root, name).Ends
}

// Keep is Kept, asking the registry first when it is time: once a week, and once a day near the end (so a renewal is
// seen the next day) or after no answer, which leaves what was heard before.
func Keep(ctx context.Context, root, host string, now time.Time) time.Time {
	name, ok := Bought(host)
	if !ok {
		return time.Time{}
	}
	r := load(root, name)
	if !r.Asked.IsZero() && now.Before(r.Next) && !now.Before(r.Asked) {
		return r.Ends
	}
	// Kept before it asks: with nowhere to keep it, every run would ask again.
	r.Asked, r.Next = now, now.Add(day)
	if r.save(root) != nil {
		return r.Ends
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	end, err := Ask(ctx, name)
	switch {
	case errors.Is(err, errNoRegistry):
		r.Next = now.Add(week)
	case err != nil:
		return r.Ends
	default:
		r.Ends = end
		if end.Sub(now) > Near+week {
			r.Next = now.Add(week)
		}
	}
	_ = r.save(root)
	return r.Ends
}
