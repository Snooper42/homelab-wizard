package linkscmd

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/compose"
	"github.com/Snooper42/homelab-wizard/internal/decypharrconf"
	"github.com/Snooper42/homelab-wizard/internal/domain"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/links"
	"github.com/Snooper42/homelab-wizard/internal/stream"
)

// How long the player has to start, and then to answer at the household's address: the proxy takes a new one in within
// seconds, and Tailscale gets a certificate for it first.
var streamUp, streamThere = 20 * time.Second, 90 * time.Second

// streamSwitch is homelab links stream [--on | --off | --move <title> | --back <title> | --find <words> | --move-all |
// --stop | --back-all] [--apply]: whether the homelab plays TorBox's files itself. Turned on, nothing uses it until a
// link is moved to it. It stays on only when it answers
// at the address the household's players use; turned off, no link may still point at it.
func (h *Cmd) streamSwitch(ctx context.Context, args []string) error {
	fs := cli.NewFlags("links stream")
	on, off := fs.Bool("on", false, ""), fs.Bool("off", false, "")
	to, back := fs.String("move", "", ""), fs.String("back", "", "")
	find := fs.String("find", "", "")
	all, allBack, stop := fs.Bool("move-all", false, ""), fs.Bool("back-all", false, ""), fs.Bool("stop", false, "")
	apply := cli.ApplyFlag(fs)
	if _, err := cli.ParseFlags(fs, args); err != nil {
		return err
	}
	finds := false // an empty --find lists the ones moved
	fs.Visit(func(f *flag.Flag) { finds = finds || f.Name == "find" })
	n := 0
	for _, asked := range []bool{*on, *off, *to != "", *back != "", *all, *allBack, *stop, finds} {
		if asked {
			n++
		}
	}
	switch {
	case n > 1:
		return errors.New("one of --on, --off, --move, --back, --find, --move-all, --back-all and --stop at a time")
	case finds:
		return h.findFilms(ctx, *find)
	case *to != "":
		return h.moveOne(ctx, *to, *apply)
	case *back != "":
		return h.backOne(ctx, *back, *apply)
	case *all:
		return h.moveAll(ctx, *apply)
	case *allBack:
		return h.backAll(ctx, *apply)
	case *stop:
		return h.stopMoving()
	case *on:
		return h.streamOn(ctx, *apply)
	case *off:
		return h.streamOff(ctx, *apply)
	}
	d, err := h.streamData(ctx)
	if err != nil {
		return err
	}
	if h.UI.JSON {
		cli.Emit(h.UI, "links-stream", d)
		return nil
	}
	word := "Off"
	switch {
	case d.On && d.Running:
		word = "On"
	case d.On:
		word = "On, and not answering"
	}
	rows := [][]string{{"Its links", strconv.Itoa(d.Links)}, {"Of those, that don't play", strconv.Itoa(d.Lost)}}
	if d.On {
		rows = append(rows, []string{"Still with Decypharr", strconv.Itoa(d.With)}, []string{"Of those, that can't move", strconv.Itoa(d.Stays)})
	}
	h.UI.Table([]string{"Play without Decypharr", word}, rows)
	switch {
	case d.Moving:
		h.UI.Info("The rest are on their way, a few at a time")
	case d.Why != "":
		h.UI.Warn("%s", stoppedWords(d.Why))
	}
	return nil
}

func (h *Cmd) streamData(ctx context.Context) (links.Player, error) {
	env := h.EnvMap()
	d := links.Player{On: StreamOn(env)}
	if !d.On {
		_, here, err := h.decypharr(ctx)
		d.Able = here && env["TORBOX_API_KEY"] != ""
		return d, err
	}
	d.Able = true
	p, err := h.player(env)
	if err != nil {
		return d, err
	}
	d.Address, d.Running = p.address, answers(ctx, p.here, 3*time.Second) == nil
	d.Links, d.Lost, d.With, err = h.streamed(ctx, env)
	rec := loadMoving(h.Root)
	d.Moving, d.Stays, d.Why = rec.On && !rec.Done, len(rec.Stays), rec.Why
	return d, err
}

// streamed is how many of the library's links are the player's: signed by it, or at its address; and how many of those
// it can't play, their signature being another's; with is how many are Decypharr's still. A drive that is away reads as a library without links: far fewer than
// the last check found is no answer.
func (h *Cmd) streamed(ctx context.Context, env map[string]string) (n, lost, with int, err error) {
	own := h.ownLinks(env)
	out, err := h.readLibrary(ctx)
	if err != nil {
		return 0, 0, 0, err
	}
	if last := links.LoadReport(links.CheckPath(h.Root)); last != nil && len(links.ParseLibrary(out)) < last.Links-last.Links/10 {
		return 0, 0, 0, errors.New("the library can't be read, or not all of it")
	}
	for line := range strings.Lines(string(out)) {
		if _, link, ok := strings.Cut(line, "\t"); ok && own.Has(link) {
			n++
			if !own.Signed(link) {
				lost++
			}
		}
	}
	return n, lost, len(links.ParseLibrary(out)) - n, nil
}

// ownLinks is which links the homelab plays itself, and where they open.
func (h *Cmd) ownLinks(env map[string]string) links.Own {
	secret := env["STREAM_SECRET"]
	own := links.Own{Signed: func(line string) bool { return stream.Signed(line, secret) }}
	if StreamOn(env) {
		if p, err := h.player(env); err == nil {
			own.Address = p.address
		}
	}
	return own
}

// playerAt is where the homelab's own player answers: here, on this machine, and at the household's address.
type playerAt struct{ here, address string }

func (h *Cmd) player(env map[string]string) (playerAt, error) {
	lookup := compose.MapLookup(env)
	app, ok := h.Catalog.Helper(domain.PlayerID, lookup)
	if !ok {
		return playerAt{}, errors.New("the homelab's files don't know the player yet: update the homelab")
	}
	p := playerAt{here: "http://" + net.JoinHostPort(ProxyReach(), strconv.Itoa(app.Native().Port)), address: decypharrconf.Address(app, lookup)}
	if strings.HasPrefix(p.address, "http://localhost:") {
		p.address = p.here // no domain and no tailnet: this machine alone
	}
	return p, nil
}

func (h *Cmd) streamOn(ctx context.Context, apply bool) error {
	env := h.EnvMap()
	if StreamOn(env) {
		h.UI.Info("Already on")
		return nil
	}
	if _, ok, err := h.decypharr(ctx); err != nil {
		return err
	} else if !ok {
		return errors.New("Decypharr isn't running in the homelab")
	}
	if env["TORBOX_API_KEY"] == "" {
		return errors.New("Sign-in details has no TorBox key")
	}
	// v0.81.9 gave it Kiwix's port, which that update wrote into .env. Never on yet, it takes its own.
	kiwixs := env["STREAM_PORT"] == "8098" && env["STREAM_SECRET"] == ""
	if kiwixs {
		env["STREAM_PORT"] = strconv.Itoa(StreamPort)
	}
	p, err := h.player(env)
	if err != nil {
		return err
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", strings.TrimPrefix(p.here, "http://"))
	if err != nil {
		return fmt.Errorf("another program has port %s: STREAM_PORT in Settings takes another", p.here[strings.LastIndex(p.here, ":")+1:])
	}
	_ = l.Close()
	h.UI.Info("The homelab's own player starts, at %s. No link changes: Decypharr goes on playing them all.", p.address)
	h.UI.Info("macOS may say that a background item was added.")
	if err := h.GoAhead(apply, "\nTurn it on?"); err != nil {
		return err
	}
	if kiwixs {
		if err := h.SetEnv("STREAM_PORT", env["STREAM_PORT"]); err != nil {
			return err
		}
	}
	if env["STREAM_SECRET"] == "" {
		secret, err := envfile.NewSecret("STREAM_SECRET_KEY")
		if err != nil {
			return err
		}
		if err := h.SetEnv("STREAM_SECRET", secret); err != nil {
			return err
		}
	}
	if err := h.SetEnv("STREAM", "on"); err != nil {
		return err
	}
	if err := h.streamStart(ctx, p); err != nil {
		// Never left half on, nor opened wider to make it work.
		if uerr := h.streamStop(context.WithoutCancel(ctx)); uerr != nil {
			return errors.Join(err, uerr)
		}
		return fmt.Errorf("%w. It is off again, and nothing else changed", err)
	}
	h.UI.OK("On")
	return nil
}

func (h *Cmd) streamStart(ctx context.Context, p playerAt) error {
	if err := h.Jobs(); err != nil {
		return fmt.Errorf("the player couldn't be started: %w", err)
	}
	if err := answers(ctx, p.here, streamUp); err != nil {
		return errors.New("the player didn't start")
	}
	if p.address == p.here {
		return nil
	}
	if err := h.Addresses(ctx); err != nil {
		return fmt.Errorf("the player got no address: %w", err)
	}
	if err := answers(ctx, p.address, streamThere); err != nil {
		return errors.New("the player runs, and can't be reached at the household's address")
	}
	return nil
}

func (h *Cmd) streamOff(ctx context.Context, apply bool) error {
	env := h.EnvMap()
	if !StreamOn(env) {
		h.UI.Info("Already off")
		return nil
	}
	if env["STREAM_SECRET"] == "" {
		// A link from before a move to another address is known by its signature alone.
		return errors.New("it stays on: .env has lost STREAM_SECRET, so which links need it can't be told. Put that line back from a backup of .env")
	}
	if err := h.unused(ctx, env); err != nil {
		return err
	}
	h.UI.Info("No link uses the homelab's own player. It stops, and its address goes.")
	if err := h.GoAhead(apply, "\nTurn it off?"); err != nil {
		return err
	}
	// Links on the move may have gone to it since that count.
	if err := errors.Join(h.noMore(), h.settled(ctx)); err != nil {
		return err
	}
	if err := h.unused(ctx, env); err != nil {
		return err
	}
	if err := errors.Join(h.streamStop(ctx), h.forgetMoving()); err != nil {
		return err
	}
	h.UI.OK("Off")
	return nil
}

// unused is an error that says why the player can't be turned off, while a link needs it.
func (h *Cmd) unused(ctx context.Context, env map[string]string) error {
	n, lost, _, err := h.streamed(ctx, env)
	switch {
	case err != nil:
		return fmt.Errorf("it stays on, as the links it plays can't be counted: %w", err)
	case lost > 0:
		return fmt.Errorf("it stays on: %d of your links lead to it, and %d of them are signed with another STREAM_SECRET than .env has now. Put the earlier one back from a backup of .env", n, lost)
	case n > 0:
		return fmt.Errorf("it stays on: %d of your links play only through it. homelab links stream --back-all returns them to Decypharr", n)
	}
	return nil
}

// streamStop turns it off whatever fails on the way: the setting first, so that the job ends itself if it must.
func (h *Cmd) streamStop(ctx context.Context) error {
	if err := h.SetEnv("STREAM", "off"); err != nil {
		return err
	}
	return errors.Join(h.Jobs(), h.Addresses(ctx))
}

// PlayerCheckName is the watchdog's check of the homelab's own player.
const PlayerCheckName = "films without Decypharr"

// PlayerCheck is whether the homelab's own player answers on this machine: every link moved to it stops with it. None
// while it is off.
func (h *Cmd) PlayerCheck(ctx context.Context, env map[string]string) []health.Result {
	if !StreamOn(env) {
		return nil
	}
	r := health.Result{Name: PlayerCheckName, Status: 200}
	if p, err := h.player(env); err != nil {
		r.Err = err
	} else if answers(ctx, p.here, 3*time.Second) != nil {
		r.Err = errors.New("not running")
	}
	return []health.Result{r}
}

// answers is nil once the player answers at base, asked again until wait is over. The name and the certificate are
// taken as any player on this machine takes them.
func answers(ctx context.Context, base string, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		err := answer(ctx, client, base)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func answer(ctx context.Context, client *http.Client, base string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || string(body) != "ok\n" {
		return errors.New("something else answers there")
	}
	return nil
}
