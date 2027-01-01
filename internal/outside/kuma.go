package outside

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver
)

// Kuma is what Uptime Kuma watches, sorted by what can come over to
// Addresses.
type Kuma struct {
	// Found can be added as they are.
	Found []Address `json:"found"`
	// Apps is how many are the homelab's own apps, which the watchdog
	// checks already.
	Apps int `json:"apps,omitempty"`
	// Already is how many are among Addresses.
	Already int `json:"already,omitempty"`
	// Left are the names of those watched in a way Addresses doesn't have.
	Left []string `json:"left,omitempty"`
}

// maxKuma is the largest database opened: a year of history for fifty
// monitors is a tenth of it.
const maxKuma = 4 << 30

// ErrNoKumaCopy is before the first night's backup.
var ErrNoKumaCopy = errors.New("tonight's backup copies Uptime Kuma's list: look again tomorrow")

// FromKuma reads the monitors in the newest of Uptime Kuma's nightly copies
// in dir. Only what is on is read, and of each only its name and where it
// looks: never a sign-in or a token. mine says whether a host and port (0
// when none is said) is an app of the homelab's own.
func FromKuma(ctx context.Context, dir string, have []Address, mine func(host string, port int) bool) (Kuma, error) {
	files, _ := filepath.Glob(filepath.Join(dir, "uptime-kuma-*.sqlite.gz"))
	if len(files) == 0 {
		return Kuma{}, ErrNoKumaCopy
	}
	// The copy holds sign-ins, so what is unpacked is this account's only, and is gone after.
	tmp, err := os.MkdirTemp("", "homelab-kuma-")
	if err != nil {
		return Kuma{}, err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "kuma.db")
	if err := unpack(slices.Max(files), file); err != nil {
		return Kuma{}, fmt.Errorf("Uptime Kuma's copy can't be read: %w", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file))
	if err != nil {
		return Kuma{}, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT name, type, COALESCE(url, ''), COALESCE(hostname, ''), COALESCE(port, 0), COALESCE(upside_down, 0) FROM monitor WHERE active = 1 ORDER BY id`)
	if err != nil {
		return Kuma{}, fmt.Errorf("Uptime Kuma's copy can't be read: %w", err)
	}
	defer rows.Close()
	out := Kuma{Found: []Address{}}
	names, places := map[string]bool{}, map[string]bool{}
	for _, a := range have {
		names[strings.ToLower(a.Name)], places[a.Address] = true, true
	}
	for rows.Next() {
		var name, how, site, host string
		var port int
		var upside bool
		if err := rows.Scan(&name, &how, &site, &host, &port, &upside); err != nil {
			return Kuma{}, fmt.Errorf("Uptime Kuma's copy can't be read: %w", err)
		}
		if how == "group" {
			continue // a heading over others
		}
		name = shorten(strings.Join(strings.Fields(name), " "), maxName)
		address, host, port := kumaAddress(how, strings.TrimSpace(site), strings.TrimSpace(host), port)
		_, bad := kind(address)
		switch {
		case address != "" && !upside && mine(host, port):
			out.Apps++
		case places[address]:
			out.Already++
		// A bare name is a container's, which only other containers can look up.
		case bad != nil || upside || name == "" || (!strings.Contains(host, ".") && !strings.Contains(host, ":") && host != "localhost"):
			out.Left = append(out.Left, name)
		default:
			name = free(name, names)
			names[strings.ToLower(name)], places[address] = true, true
			out.Found = append(out.Found, Address{Name: name, Address: address})
		}
	}
	return out, rows.Err()
}

// kumaAddress is where a monitor looks, as Addresses writes it, with its
// host and port; "" for a kind it doesn't have.
func kumaAddress(how, site, host string, port int) (address, at string, on int) {
	// This machine, from inside a container.
	here := func(h string) string {
		if strings.EqualFold(h, "host.docker.internal") {
			return "localhost"
		}
		return strings.ToLower(h)
	}
	switch how {
	case "http", "keyword", "json-query", "real-browser":
		u, err := url.Parse(site)
		if err != nil || u.Host == "" {
			return "", "", 0
		}
		at = here(u.Hostname())
		if at != strings.ToLower(u.Hostname()) {
			u.Host = strings.TrimSuffix(net.JoinHostPort(at, u.Port()), ":")
		}
		on, _ = strconv.Atoi(u.Port())
		return u.String(), at, on
	case "port":
		return net.JoinHostPort(here(host), strconv.Itoa(port)), here(host), port
	case "ping", "tailscale-ping":
		return here(host), here(host), 0
	}
	return "", "", 0
}

func shorten(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return strings.TrimSpace(string(r[:most]))
	}
	return s
}

// free is name, or with a number after it when that is taken.
func free(name string, taken map[string]bool) string {
	for n, try := 2, name; ; n++ {
		if !taken[strings.ToLower(try)] {
			return try
		}
		end := " " + strconv.Itoa(n)
		try = shorten(name, maxName-len(end)) + end
	}
}

func unpack(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(zr, maxKuma+1))
	if err == nil && n > maxKuma {
		err = errors.New("it is too large")
	}
	return errors.Join(err, out.Close())
}

// checkSoon is how long several just added may take to be asked together;
// the watchdog's next run asks the rest.
const checkSoon = 25 * time.Second

// AddFound watches several at once and asks them.
func AddFound(ctx context.Context, root string, more []Address) error {
	if len(more) == 0 {
		return errors.New("choose one first")
	}
	if err := AddAddresses(root, more); err != nil {
		return err
	}
	ctx, stop := context.WithTimeout(ctx, checkSoon)
	defer stop()
	CheckAddresses(ctx, root, "", time.Now())
	return nil
}
