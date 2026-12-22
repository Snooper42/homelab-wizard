package jobscmd

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/detect"
	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/notify"
	"github.com/Snooper42/homelab-wizard/internal/people"
)

// notifyPerson is homelab notify person <name> [--apply]: a household
// member's own Finances reminders, on a topic only their ntfy account reads.
func (h *Cmd) notifyPerson(ctx context.Context, args []string) error {
	fs := cli.NewFlags("notify person")
	apply := cli.ApplyFlag(fs)
	pos, err := cli.ParseFlags(fs, args[1:])
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage: homelab notify person <name> [--apply]")
	}
	list, err := people.Load(people.Path(h.Root))
	if err != nil {
		return err
	}
	i, ok := people.Find(list, pos[0])
	if !ok || !list[i].Active() || !people.Valid(list[i].Username) {
		return fmt.Errorf("%s is not in the household (homelab person list)", pos[0])
	}
	p := list[i]
	env := h.EnvMap()
	if env["NTFY_PUBLISH_TOKEN"] == "" {
		return fmt.Errorf("alerts aren't set up yet: homelab notify setup --apply first")
	}
	client, err := h.Docker(ctx)
	if err != nil {
		return err
	}
	containers, err := client.Containers(ctx)
	if err != nil {
		return err
	}
	ctr, ok := cli.RunningContainer(detect.Analyze(h.Catalog, containers), "ntfy")
	if !ok {
		return fmt.Errorf("ntfy is not running (homelab up starts it)")
	}
	user, topic, key := notify.PersonUser(p.Username), notify.PersonTopic(p.Username), notify.PersonKey(p.Username)
	h.UI.Title(p.Name + "'s Finances reminders")
	h.UI.Info("user %s may read the topic %s, and nobody else in the household", user, topic)
	if err := h.GoAhead(*apply, "\nSet them up?"); err != nil {
		return err
	}
	password := env[key]
	isNew := password == ""
	if isNew {
		if password, err = envfile.NewSecret(key); err != nil {
			return err
		}
	}
	os.Setenv("NTFY_PASSWORD", password)
	defer os.Unsetenv("NTFY_PASSWORD")
	if _, err := client.ExecEnv(ctx, ctr.Name, []string{"NTFY_PASSWORD"}, "ntfy", "user", "add", user); err != nil {
		if !strings.Contains(err.Error(), "exists") {
			return fmt.Errorf("adding the %s user: %w", user, err)
		}
		if isNew {
			if _, err := client.ExecEnv(ctx, ctr.Name, []string{"NTFY_PASSWORD"}, "ntfy", "user", "change-pass", user); err != nil {
				return fmt.Errorf("setting the %s user's password: %w", user, err)
			}
		}
	}
	// ntfy denies everyone by default; a leftover grant to all is taken off, as setup does.
	_, _ = client.Exec(ctx, ctr.Name, "ntfy", "access", "--reset", "*", topic)
	for who, level := range map[string]string{publisherUser: "write-only", user: "read-only"} {
		if _, err := client.Exec(ctx, ctr.Name, "ntfy", "access", who, topic, level); err != nil {
			return fmt.Errorf("granting %s: %w", topic, err)
		}
	}
	// Kept last: with it in .env, the reminders start going out.
	if isNew {
		f, err := envfile.Load(h.EnvFile)
		if err != nil {
			return err
		}
		f.Set(key, password)
		if err := f.Save(); err != nil {
			return err
		}
	}
	h.UI.OK("%s's reminders go to %s", p.Name, topic)
	h.UI.Info("On their phone: the ntfy app › Settings › Users › add %s, user %s, and the password %s in .env; then subscribe to %s.", h.NtfyPhoneAddress(env), user, key, topic)
	return nil
}
