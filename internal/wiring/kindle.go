package wiring

import (
	"context"
	"errors"

	"github.com/Snooper42/homelab-wizard/internal/calibre"
)

// kindleMail gives Calibre-Web the mail account in .env (KINDLE_SMTP_) that
// Send to Kindle sends from. It reads no mail settings from its environment,
// and its page takes them only from its administrator, whose password the
// homelab doesn't have: so they go in its database, with it stopped for a
// moment, as it writes back what it holds in memory.
func (w *Wirer) kindleMail(ctx context.Context) (string, string, error) {
	m, _, err := calibre.MailFrom(w.Env)
	if err != nil {
		return "", "", err
	}
	app := w.Apps[calibre.Service]
	has, err := calibre.HasMail(app.ConfigDir, m)
	switch {
	case errors.Is(err, calibre.ErrNotStarted):
		return "manual", err.Error(), nil
	case err != nil:
		return "", "", err
	case has:
		return "already", "", nil
	case w.Docker == nil || app.container == "":
		return "", "", errors.New("it couldn't be stopped to be given the mail account")
	}
	err = w.Docker.WhileStopped(ctx, app.container, func() error { return calibre.SetMail(app.ConfigDir, m) })
	if err != nil {
		return "", "", err
	}
	return "done", "", nil
}
