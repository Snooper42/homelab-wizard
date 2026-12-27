package linkscmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/docker"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/wiring"
)

// space is homelab links space: which shows on the drive could be TorBox
// links, and with --start those shows are freed by links best's rounds
// (wiring/space.go). empty --apply empties Sonarr's recycle bin, for good.
func (h *Cmd) space(ctx context.Context, args []string) error {
	empty := len(args) > 0 && args[0] == "empty"
	if empty {
		args = args[1:]
	}
	fs := cli.NewFlags("links space")
	var start *string
	var stop, apply *bool
	if empty {
		apply = cli.ApplyFlag(fs)
	} else {
		start, stop = fs.String("start", "", ""), fs.Bool("stop", false, "")
	}
	rest, err := cli.ParseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New("homelab links space [--start all|<show>,<show> | --stop], or homelab links space empty [--apply]")
	}
	at, now := wiring.BestPath(h.Root), time.Now()
	b := wiring.LoadBest(at)
	b.SeeSpace(at, now)
	st := b.SpaceStatus(now)
	switch {
	case empty:
		if st != nil && st.Running {
			return errors.New("it's still freeing space: empty the recycle bin after")
		}
		if err := h.emptyBin(ctx, *apply); err != nil {
			return err
		}
		if !*apply {
			return nil
		}
	case *start != "" && *stop:
		return errors.New("one of --start and --stop")
	case *stop:
		if err := wiring.StopSpace(at); err != nil {
			return err
		}
	case *start != "":
		if !b.On {
			return errors.New("Best versions is off")
		}
		var ids []int
		if *start == "all" && st != nil {
			for _, s := range st.Shows {
				ids = append(ids, s.ID)
			}
		} else {
			for _, x := range strings.Split(*start, ",") {
				id, err := strconv.Atoi(strings.TrimSpace(x))
				if err != nil {
					return fmt.Errorf("--start is all, or shows by their number, not %q", x)
				}
				ids = append(ids, id)
			}
		}
		if err := wiring.AskSpace(at, ids); err != nil {
			return err
		}
	}
	b = wiring.LoadBest(at)
	b.SeeSpace(at, now)
	if h.UI.JSON {
		cli.Emit(h.UI, "links-best", b.Status(h.EnvMap()["TORBOX_API_KEY"] != ""))
		return nil
	}
	st = b.SpaceStatus(now)
	if st == nil {
		h.UI.Println("TV on the drive wasn't read yet: Best versions does it, once it's on.")
		return nil
	}
	if st.Running {
		h.UI.Info("Freeing space: %d of %d episodes are links now, %s off the shows.", st.Swapped, st.Episodes, size(st.Freed))
	} else {
		rows := [][]string{}
		for _, s := range st.Shows {
			rows = append(rows, []string{strconv.Itoa(s.ID), s.Name, strconv.Itoa(s.Episodes), size(s.Size)})
		}
		h.UI.Table([]string{"Show", "Name", "Episodes on the drive", size(st.Size)}, rows)
	}
	if st.Bin != nil && st.Bin.Size > 0 {
		h.UI.Info("In Sonarr's recycle bin: %s.", size(st.Bin.Size))
	}
	return nil
}

// place is where an app's own path is on this computer, by its container's
// mounts, and whether the app is here at all, running or not.
func (h *Cmd) place(containers []docker.Container) func(context.Context, string, string) (string, bool) {
	report := detect.Analyze(h.Catalog, containers)
	return func(_ context.Context, id, p string) (string, bool) {
		st, m := report.State(id)
		if st == detect.NotInstalled || m == nil {
			return p, st != detect.NotInstalled
		}
		at, longest := p, 0
		for _, mt := range m.Container.Mounts {
			rest, ok := strings.CutPrefix(p, mt.Target)
			if ok && (rest == "" || rest[0] == '/') && len(mt.Target) > longest {
				at, longest = mt.Source+rest, len(mt.Target)
			}
		}
		return at, true
	}
}

func size(n int64) string { return cli.Size(n) }

// sonarrBox is Sonarr's container, and how it sees the drive.
func (h *Cmd) sonarrBox(ctx context.Context) (*docker.Client, *docker.Container, error) {
	client, err := h.Docker(ctx)
	if err != nil {
		return nil, nil, err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return nil, nil, err
	}
	st, m := detect.Analyze(h.Catalog, containers).State("sonarr")
	if st != detect.Running || m == nil {
		return nil, nil, errors.New("Sonarr isn't running")
	}
	return client, &m.Container, nil
}

// disk looks at the TV folder and the recycle bin from inside Sonarr's container.
func (h *Cmd) disk(ctx context.Context, bin string) (wiring.DiskLook, error) {
	client, box, err := h.sonarrBox(ctx)
	if err != nil {
		return wiring.DiskLook{}, err
	}
	out, err := client.Exec(ctx, box.Name, "sh", "-c", wiring.ReadDiskScript, "sh", libraryFolder["sonarr"], bin)
	if err != nil {
		return wiring.DiskLook{}, fmt.Errorf("couldn't look at the TV folder: %w", err)
	}
	return wiring.ParseDisk(out), nil
}

func (h *Cmd) makeFolder(ctx context.Context, dir string) error {
	client, box, err := h.sonarrBox(ctx)
	if err != nil {
		return err
	}
	if _, err := client.Exec(ctx, box.Name, "mkdir", "-p", dir); err != nil {
		return fmt.Errorf("couldn't make Sonarr's recycle bin: %w", err)
	}
	return nil
}

// emptyBin empties Sonarr's recycle bin as Sonarr says it is now, and only
// one of its own in downloads.
func (h *Cmd) emptyBin(ctx context.Context, apply bool) error {
	client, box, err := h.sonarrBox(ctx)
	if err != nil {
		return err
	}
	w, err := h.wirer(ctx)
	if err != nil {
		return err
	}
	bin, err := w.RecycleBin(ctx)
	if err != nil {
		return err
	}
	if !wiring.OwnBin(bin.Path) {
		return errors.New("Sonarr has no recycle bin of its own in downloads: nothing was emptied")
	}
	if bin.Shared != "" {
		return fmt.Errorf("%s uses the same recycle bin, so its files would go too: nothing was emptied", bin.Shared)
	}
	if bin.Unasked != "" {
		return fmt.Errorf("%s didn't say whether it uses the same recycle bin: nothing was emptied", bin.Unasked)
	}
	look, err := h.disk(ctx, bin.Path)
	if err != nil {
		return err
	}
	if !apply {
		h.UI.Info("In Sonarr's recycle bin: %s. --apply deletes it for good.", size(look.Bin))
		return nil
	}
	// macOS's hidden ._ files go with the file they belong to, so a first pass can miss one: twice.
	for range 2 {
		_, err = client.Exec(ctx, box.Name, "find", bin.Path, "-mindepth", "1", "-maxdepth", "1", "-exec", "rm", "-rf", "{}", "+") // not every BusyBox has -delete
		if err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("couldn't empty all of Sonarr's recycle bin: %w", err)
	}
	if err := wiring.SpaceEmptied(wiring.BestPath(h.Root)); err != nil {
		return err
	}
	h.Record("remove", "sonarr", history.ThisComputer, "Emptied Sonarr's recycle bin: "+size(look.Bin))
	if !h.UI.JSON {
		h.UI.OK("Emptied: %s", size(look.Bin))
	}
	return nil
}
