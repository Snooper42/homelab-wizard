package romm

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/media"
)

// Moved is whether a Library run changed what RomM's folders hold: games
// filed (from Downloads too), games put back, or BIOS files added.
func Moved(kind string, run media.Run) bool {
	n := func(v any) bool { f, _ := v.(float64); return f > 0 }
	res := run.Result
	switch kind {
	case "games":
		return n(res["filed"]) || n(res["restored"]) || n(res["added"])
	case "inbox":
		applied, _ := res["applied"].(bool)
		filed, _ := res["filed"].(map[string]any)
		return applied && n(filed["games"])
	}
	return false
}

// Owe notes that RomM hasn't seen the newest change yet.
func Owe(root string) {
	rec := media.LoadRecord(root)
	rec.RommOwed = true
	_ = rec.Save(root)
}

// Look has RomM look again when it is owed a look and is connected. One
// that is stopped or scanning stays owed, for the agent's next turn; one
// that refuses the token isn't asked again until it's connected anew.
func Look(ctx context.Context, root string, env map[string]string) error {
	rec, token := media.LoadRecord(root), Token(env)
	if !rec.RommOwed || rec.RommRefused || token == "" {
		return nil
	}
	// A run stopped by hand still says what it filed.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	err := Scan(ctx, Base(env), token)
	if err != nil && !errors.Is(err, ErrPairAgain) {
		return err
	}
	rec = media.LoadRecord(root)
	rec.RommOwed, rec.RommRefused = err != nil, err != nil
	_ = rec.Save(root)
	return err
}

// Pair connects RomM, keeps its token in .env, and has it look now.
func Pair(ctx context.Context, root string, env map[string]string, open func(page string)) error {
	if !Installed(root) {
		return errors.New("RomM isn't installed: homelab install romm")
	}
	token, err := Connect(ctx, Base(env), open)
	if err != nil {
		return err
	}
	f, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil || !f.Exists() {
		return errors.New("couldn't read .env: start the homelab first")
	}
	f.Set(TokenKey, token)
	if err := f.Save(); err != nil {
		return errors.New("couldn't keep the connection in .env")
	}
	rec := media.LoadRecord(root)
	rec.RommRefused, rec.RommOwed = false, true
	_ = rec.Save(root)
	// Just started, or scanning: it stays owed, and the agent asks again.
	_ = Look(ctx, root, f.Map())
	return nil
}

// State is "on" (RomM looks again by itself), "off" (never connected),
// "again" (it stopped taking the connection), or "" without RomM.
func State(root string, env map[string]string, rec media.Record) string {
	switch {
	case !Installed(root):
		return ""
	case Token(env) == "":
		return "off"
	case rec.RommRefused:
		return "again"
	}
	return "on"
}
