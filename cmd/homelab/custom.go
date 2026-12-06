package main

import (
	"bufio"
	"context"
	"fmt"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/custom"
	"github.com/Snooper42/homelab-wizard/internal/detect"
)

// custom lists, adds, or removes your own apps (internal/custom).
func (h *homelab) custom(ctx context.Context, args []string) error {
	action := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		action, args = args[0], args[1:]
	}
	u := h.UI
	switch action {
	case "list":
		apps := custom.Apps(h.Catalog)
		if len(apps) == 0 {
			u.Println("No apps of your own yet: homelab custom add <id> --image <image> --port <web port>")
			return nil
		}
		u.Title("Your own apps")
		var rows [][]string
		for _, a := range apps {
			rows = append(rows, []string{a.ID, u.Dim(a.Image), a.Meta.Description})
		}
		u.Table(nil, rows)
		return nil

	case "add":
		fs := cli.NewFlags("custom add")
		apply := cli.ApplyFlag(fs)
		spec := custom.Spec{Env: map[string]string{}}
		fs.StringVar(&spec.Image, "image", "", "")
		fs.IntVar(&spec.Port, "port", 0, "")
		fs.StringVar(&spec.Name, "name", "", "")
		fs.StringVar(&spec.Category, "category", "documents", "")
		fs.StringVar(&spec.Description, "description", "", "")
		fs.Func("volume", "", func(v string) error { spec.Volumes = append(spec.Volumes, v); return nil })
		fs.Func("env", "", func(kv string) error {
			k, v, ok := strings.Cut(kv, "=")
			if !ok {
				return fmt.Errorf("--env wants KEY=value")
			}
			spec.Env[k] = v
			return nil
		})
		// Its settings as KEY=value lines on the input, kept off the command
		// line (the desktop app and the web page send them so: custom.AddArgs).
		envStdin := fs.Bool("env-stdin", false, "")
		install := fs.Bool("install", false, "")
		rest, err := cli.ParseFlags(fs, args)
		if err != nil {
			return err
		}
		if *envStdin {
			sc := bufio.NewScanner(u.In)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				k, v, ok := strings.Cut(line, "=")
				if !ok {
					return fmt.Errorf("--env-stdin wants KEY=value lines")
				}
				spec.Env[k] = v
			}
			if err := sc.Err(); err != nil {
				return err
			}
		}
		if len(rest) != 1 {
			return fmt.Errorf("usage: homelab custom add <id> --image <image> [--port <web port>] [--name <name>] [--category <id>] [--description <text>] [--volume /path]... [--env KEY=value]... [--env-stdin] [--install]")
		}
		spec.ID = rest[0]
		if spec.Name == "" {
			spec.Name = spec.ID
		}
		if err := spec.Check(h.Catalog); err != nil {
			return err
		}
		env := h.EnvMap()
		port := custom.FreePort(h.Catalog, env)
		u.Title("Add " + spec.Name)
		u.Info("service %s in %s, optional (it starts with homelab install %s)", spec.ID, custom.File, spec.ID)
		u.Info("image %s, category %s", spec.Image, h.Catalog.CategoryLabel(spec.Category))
		if spec.Port > 0 {
			u.Info("web port %d: http://localhost:%d on %s, https://%s.%s after domain setup", spec.Port, port, h.Host.Machine, spec.ID, env["HOMELAB_DOMAIN"])
		}
		for _, v := range spec.Volumes {
			u.Info("keep %s in data/appdata/%s (backed up with the other apps' data)", v, spec.ID)
		}
		if err := h.GoAhead(*apply, "\nAdd it?"); err != nil {
			return err
		}
		next, _, err := custom.Add(h.Root, h.Catalog, spec, env)
		if err != nil {
			return err
		}
		h.Catalog = next
		u.OK("added %s to %s (yours alone, like .env: git ignores it)", spec.ID, custom.File)
		if *install {
			return h.runInstall(ctx, []string{spec.ID}, installOptions{apply: *apply}, "Install plan")
		}
		u.Printf("\n  Install it with %s; %s gives it its address.\n", u.Bold("homelab install "+spec.ID), u.Bold("homelab domain setup"))
		return nil

	case "remove":
		fs := cli.NewFlags("custom remove")
		apply := cli.ApplyFlag(fs)
		rest, err := cli.ParseFlags(fs, args)
		if err != nil {
			return err
		}
		if len(rest) != 1 {
			return fmt.Errorf("usage: homelab custom remove <id>")
		}
		id := rest[0]
		if client, err := h.Docker(ctx); err == nil {
			if containers, err := client.Containers(ctx); err == nil {
				if st, _ := detect.Analyze(h.Catalog, containers).State(id); st == detect.Running {
					return fmt.Errorf("%s is running; remove its container first: homelab remove %s", id, id)
				}
			}
		}
		u.Title("Remove " + id)
		u.Info("take %s out of %s", id, custom.File)
		u.Info("its data in data/appdata/%s stays", id)
		if err := h.GoAhead(*apply, "\nRemove it?"); err != nil {
			return err
		}
		if err := custom.Remove(h.Root, id); err != nil {
			return err
		}
		u.OK("removed %s", id)
		return nil
	}
	return fmt.Errorf("unknown custom command %q (list, add, remove)", action)
}
