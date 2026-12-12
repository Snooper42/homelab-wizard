package bootcheck

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fake answers as macOS's own commands do.
func fake(answers map[string]struct {
	out string
	err bool
}) Runner {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		a, ok := answers[strings.Join(append([]string{name}, args...), " ")]
		if !ok {
			a, ok = answers[name]
		}
		if !ok {
			return nil, errors.New("not found")
		}
		if a.err {
			return []byte(a.out), errors.New("exit status 1")
		}
		return []byte(a.out), nil
	}
}

type ans = struct {
	out string
	err bool
}

func TestRead(t *testing.T) {
	pmset := "System-wide power settings:\nCurrently in use:\n standby              1\n autorestart          1\n sleep                0\n"
	r := Read(context.Background(), fake(map[string]ans{
		"fdesetup": {out: "FileVault is On.\n"},
		"defaults": {out: "2026-11-27 21:00:00.000 defaults[123:456] \nThe domain/default pair of (/Library/Preferences/com.apple.loginwindow, autoLoginUser) does not exist\n", err: true},
		"pmset":    {out: pmset},
	}))
	if r != (Readings{FileVault: "on", AutoLogin: "-", AutoRestart: "on"}) {
		t.Errorf("%+v", r)
	}
	r = Read(context.Background(), fake(map[string]ans{
		"fdesetup": {out: "FileVault is Off.\n"},
		"defaults": {out: "homelab\n"},
		"pmset":    {out: strings.Replace(pmset, "autorestart          1", "autorestart          0", 1)},
	}))
	if r != (Readings{FileVault: "off", AutoLogin: "homelab", AutoRestart: "off"}) {
		t.Errorf("%+v", r)
	}
	// A MacBook: pmset lists a battery and no autorestart at all.
	r = Read(context.Background(), fake(map[string]ans{
		"fdesetup":      {out: "FileVault is On.\n"},
		"defaults":      {out: "homelab\n"},
		"pmset":         {out: "System-wide power settings:\nCurrently in use:\n standby              1\n sleep                1\n"},
		"pmset -g batt": {out: "Now drawing from 'AC Power'\n -InternalBattery-0 (id=12345)\t100%; charged; 0:00 remaining present: true\n"},
	}))
	if r != (Readings{FileVault: "on", AutoLogin: "homelab", AutoRestart: "", Laptop: true}) {
		t.Errorf("a MacBook: %+v", r)
	}
	// A Mac mini lists its power source and no battery.
	r = Read(context.Background(), fake(map[string]ans{
		"pmset":         {out: pmset},
		"pmset -g batt": {out: "Now drawing from 'AC Power'\n"},
	}))
	if r.Laptop || r.AutoRestart != "on" {
		t.Errorf("a Mac mini: %+v", r)
	}
	// Nothing answers (not a Mac, or the commands refused): nothing is assumed.
	if r := Read(context.Background(), fake(nil)); r != (Readings{}) {
		t.Errorf("%+v", r)
	}
}

func TestAssess(t *testing.T) {
	for _, c := range []struct {
		r          Readings
		unattended bool
		want       []string
	}{
		{Readings{"on", "-", "on", false}, false, []string{"FileVault's unlock screen", "fdesetup authrestart", "turns on again by itself"}},
		{Readings{"off", "homelab", "on", false}, true, []string{"logs in as homelab by itself"}},
		{Readings{"off", "homelab", "off", false}, false, []string{"stays off until someone presses the power button", "pmset autorestart 1"}},
		{Readings{"off", "-", "on", false}, false, []string{"waits at the login window"}},
		{Readings{}, false, []string{"Could not read whether this Mac logs in", "Could not read whether it turns on again"}},
		// A MacBook: no autorestart to read, and the battery is the answer.
		{Readings{"off", "homelab", "", true}, true, []string{"logs in as homelab by itself", "After a power cut, it runs on its battery"}},
	} {
		rep := Assess(c.r)
		var all []string
		for _, l := range rep.Lines {
			all = append(all, l.Text)
		}
		text := strings.Join(all, "\n")
		if c.r.Laptop {
			for _, l := range rep.Lines {
				if strings.Contains(l.Text, "power cut") && !l.OK {
					t.Errorf("%+v: a laptop's power-cut line is a warning: %q", c.r, l.Text)
				}
			}
			if strings.Contains(text, "Could not read whether it turns on again") || strings.Contains(text, "autorestart") {
				t.Errorf("%+v: a laptop is told about autorestart:\n%s", c.r, text)
			}
		}
		if rep.Unattended != c.unattended {
			t.Errorf("%+v: unattended %v", c.r, rep.Unattended)
		}
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%+v: no %q in\n%s", c.r, w, text)
			}
		}
	}
}
