// Command imagecheck makes image-check.json, the list of critical holes in
// the images the catalog's apps run, and of which ones an update removes.
// .github/workflows/image-check.yml runs it once a day and publishes the
// list; the app only reads it, so no homelab says what it runs.
//
//	go run ./tools/imagecheck scan -trivy trivy -out image-check.json [-previous last.json] [-only 2] [-for 90m]
//	go run ./tools/imagecheck check -list image-check.json [-previous published.json]
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if err := do(context.Background(), os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "imagecheck:", err)
		os.Exit(1)
	}
}

func do(ctx context.Context, args []string, w io.Writer) error {
	if len(args) == 0 {
		return errors.New("scan or check?")
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	root := f.String("root", ".", "the repository")
	previous := f.String("previous", "", "the last list published, if there is one")
	bin := f.String("trivy", "trivy", "the scanner")
	out := f.String("out", "image-check.json", "where the list goes")
	in := f.String("list", "image-check.json", "the list to check")
	only := f.Int("only", 0, "look at this many images, to try it")
	limit := f.Duration("for", 90*time.Minute, "start no scan after this long")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	imgs, err := images(*root, time.Now())
	if err != nil {
		return err
	}
	var old *List
	if *previous != "" {
		if old, err = load(*previous); err != nil {
			return fmt.Errorf("the last list: %w", err)
		}
	}
	now := func() time.Time { return time.Now().UTC().Truncate(time.Second) }
	switch args[0] {
	case "check":
		l, err := load(*in)
		if err != nil {
			return err
		}
		if err := check(l, old, imgs, now()); err != nil {
			return err
		}
		_, err = fmt.Fprintln(w, summary(l))
		return err
	case "scan":
		if *only > 0 && *only < len(imgs) {
			imgs = imgs[:*only]
		}
		cache, err := os.MkdirTemp("", "imagecheck")
		if err != nil {
			return err
		}
		defer os.RemoveAll(cache)
		t := trivy{bin: *bin, cache: filepath.Join(cache, "trivy")}
		l := List{Version: 1}
		if l.Scanner, err = t.fetch(ctx); err != nil {
			return errors.New("the scanner's lists: " + clean(err))
		}
		ctx, cancel := context.WithTimeout(ctx, *limit)
		defer cancel()
		l.Images = run{builds: registry{web, "https"}.builds, scan: t.scan, now: now, log: w}.list(ctx, imgs, old)
		l.MadeAt = now()
		data, err := json.Marshal(l)
		if err != nil {
			return err
		}
		if err := os.WriteFile(*out, append(data, '\n'), 0o600); err != nil {
			return err
		}
		_, err = fmt.Fprintln(w, summary(&l))
		return err
	}
	return fmt.Errorf("%s is neither scan nor check", args[0])
}

func load(path string) (*List, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return read(data)
}

// summary is what the job's page says of a list.
func summary(l *List) string {
	builds, not, critical, fixed := 0, 0, 0, 0
	for _, im := range l.Images {
		if im.NotScanned {
			not++
		}
		has := false
		for _, p := range im.Platforms {
			for _, b := range p.Builds {
				builds++
				if b.NotScanned {
					not++
				}
				if len(b.FixedByUpdate) > 0 {
					fixed++
				}
				has = has || b.Digest == p.Newest && b.Critical > 0
			}
		}
		if has {
			critical++
		}
	}
	return fmt.Sprintf("%d images, %d builds, %d not scanned. %d images have a critical hole in their newest build; an update fixes one in %d older builds.",
		len(l.Images), builds, not, critical, fixed)
}
