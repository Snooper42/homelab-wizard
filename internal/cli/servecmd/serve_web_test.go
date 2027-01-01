package servecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cli"
	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/host"
	"github.com/Snooper42/homelab-wizard/internal/selfupdate"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// The web page's methods (serve_web.go): what changes needs a device allowed to change things, passwords and keys go
// over https only, and the phone's own answer wins where both serve one.
func TestWebMethods(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "NPM_API_PASSWORD=hunter2hunter2", "TZ=Europe/Lisbon", "PHONE_COMPANION=true")
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	web := h.webMethods()
	for _, name := range []string{"CrashSeen", "MarkKept", "CopySetting", "CopyAppKey", "SendToPhone", "RecoveryKit", "MeasureStorage", "UpdateWizard"} {
		if !web[name].Change {
			t.Errorf("%s changes something or hands out a secret: only a device allowed to change things may call it", name)
		}
	}
	for _, name := range []string{"Kept", "Unkept", "MarkKept", "CopySetting", "CopyAppKey", "People", "RecoveryKit"} {
		if !web[name].Private {
			t.Errorf("%s is about passwords or the household: over https only", name)
		}
	}
	for name, m := range web {
		if m.Member {
			t.Errorf("%s is the owner's alone", name)
		}
	}
	all := h.ServedMethods()
	for name := range h.PhoneMethods() {
		if _, ok := all[name]; !ok {
			t.Errorf("the phone's %s is no longer served", name)
		}
	}
	call := func(name string, args ...any) (any, error) {
		t.Helper()
		var raw []json.RawMessage
		for _, a := range args {
			b, _ := json.Marshal(a)
			raw = append(raw, b)
		}
		v, _, err := all[name].Call(context.Background(), raw)
		return v, err
	}
	// Homelab Wizard's own update: with none waiting there is nothing to put in, and one going in already is followed,
	// not asked for a second time (the app, closed here, would have been missed).
	config := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, config)
	}
	if _, err := call("UpdateWizard"); err == nil {
		t.Error("UpdateWizard with no update waiting")
	}
	if err := selfupdate.SaveFound(selfupdate.Found{Ready: true, Version: "0.74.0", Step: "app", Percent: 70, StepAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := call("UpdateWizard"); err != nil {
		t.Errorf("UpdateWizard while one goes in: %v", err)
	}
	if v, err := call("CopySetting", "NPM_API_PASSWORD"); err != nil || v != "hunter2hunter2" {
		t.Errorf("CopySetting of a saved password: %v, %v", v, err)
	}
	if _, err := call("CopySetting", "TZ"); err == nil {
		t.Error("CopySetting handed out a setting that is not a secret")
	}
	if _, err := call("MarkKept", "NPM_API_PASSWORD", true); err != nil {
		t.Fatal(err)
	}
	if v, _ := call("Kept"); !v.(map[string]bool)["NPM_API_PASSWORD"] {
		t.Errorf("ticked Saved, Kept says %v", v)
	}
	if _, err := call("QR", "javascript:alert(1)"); err == nil {
		t.Error("QR made a code of something that is not a web address")
	}
	if v, err := call("QR", "https://todo.example.com"); err != nil || !strings.HasPrefix(v.(string), "data:image/svg+xml") {
		t.Errorf("QR: %.40v, %v", v, err)
	}
	if v, err := call("People"); err != nil || v == nil {
		t.Errorf("People with no household yet: %v, %v", v, err)
	}
}

// Adding apps from the web page (serve_web_install.go): a device allowed to change things, over https (the form's
// passwords go through it), and the selection is apps or sets, never a flag for the command it runs.
func TestWebInstallMethods(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	m := h.webInstallMethods()
	for _, name := range []string{"Plan", "Install", "AddCustom", "Wire", "WireSeerr", "FixQbitPassword"} {
		if !m[name].Change {
			t.Errorf("%s: only a device allowed to change things", name)
		}
	}
	for _, name := range []string{"Plan", "Install", "WireSeerr"} {
		if !m[name].Private {
			t.Errorf("%s carries passwords: over https only", name)
		}
	}
	raw := func(v ...any) []json.RawMessage {
		var out []json.RawMessage
		for _, x := range v {
			b, _ := json.Marshal(x)
			out = append(out, b)
		}
		return out
	}
	if _, _, err := installArgs(raw([]string{"--root=/"}, nil)); err == nil {
		t.Error("a flag passed as an app")
	}
	if tokens, set, err := installArgs(raw([]string{"jellyfin", "media"}, map[string]string{"TZ": "Europe/Lisbon"})); err != nil || len(tokens) != 2 || set["TZ"] != "Europe/Lisbon" {
		t.Errorf("installArgs: %v %v %v", tokens, set, err)
	}
	if _, _, err := installArgs(raw([]string{"jellyfin"})); err != nil {
		t.Errorf("no settings typed: %v", err)
	}
	if err := h.runSelfJSON(context.Background(), time.Second, map[string]string{"X": "a\nB=b"}, func(jsonLine) {}, func(string) {}, "plan"); err == nil || !strings.Contains(err.Error(), "one line") {
		t.Errorf("a setting with a line break would set another: %v", err)
	}
	if all := h.ServedMethods(); all["Install"].Stream == nil || all["Wire"].Stream == nil {
		t.Error("Install and Connect apps stream their progress")
	}
}

// Settings and Phones on the web page (serve_web_settings.go): the computer's powers, each for a device allowed to
// change things over https; a phone paired, given more, and removed.
func TestWebSettingsMethods(t *testing.T) {
	root, _ := clitest.RepoCopy(t, "PHONE_COMPANION=true")
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	phones := h.webPhoneMethods()
	for name, m := range phones {
		if !m.Change || !m.Private || m.Member {
			t.Errorf("%s: the owner's device allowed to change things, over https: %+v", name, m)
		}
	}
	for _, name := range []string{"PersonAction", "OpenWelcome"} {
		if m := h.webSettingsMethods()[name]; !m.Change || !m.Private {
			t.Errorf("%s: a device allowed to change things, over https", name)
		}
	}
	call := func(name string, args ...any) (any, error) {
		t.Helper()
		var raw []json.RawMessage
		for _, a := range args {
			b, _ := json.Marshal(a)
			raw = append(raw, b)
		}
		v, _, err := phones[name].Call(context.Background(), raw)
		return v, err
	}
	v, err := call("PairPhone", "Sam's iPhone", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if p := v.(webPairing); p.Code == "" {
		t.Fatalf("no code: %+v", p)
	}
	if _, _, err := h.webSettingsMethods()["PersonAction"].Call(context.Background(), nil); err == nil {
		t.Error("PersonAction with nothing")
	}
	if _, _, err := h.webSettingsMethods()["PersonAction"].Call(context.Background(), []json.RawMessage{json.RawMessage(`"add"`), json.RawMessage(`"--root=/"`)}); err == nil {
		t.Error("a flag taken as a name")
	}
	if _, _, err := h.webSettingsMethods()["OpenWelcome"].Call(context.Background(), []json.RawMessage{json.RawMessage(`"../../etc/passwd"`)}); err == nil {
		t.Error("a path taken as a person")
	}
}

// Finances on the web page (serve_web_finances.go): reading the apps and a logo change Finances, so a device that may
// change them; the calendar's link for one that may see them; never a member's.
func TestWebFinanceMethods(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	m := h.webFinanceMethods()
	for _, name := range []string{"FinancesFromFirefly", "FinancesFromWallos", "FinancesFromGhostfolio", "FinancesFetchLogo", "FinancesFindLogos"} {
		if m[name].Finances != companion.FinancesEdit || m[name].Member {
			t.Errorf("%s: a device that may change Finances, the owner's: %+v", name, m[name])
		}
	}
	if m["FinancesCalendar"].Finances != companion.FinancesView {
		t.Error("the calendar's link: a device that may see Finances")
	}
	if _, _, err := m["FinancesFromWallos"].Call(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "WALLOS_API_KEY") {
		t.Errorf("Wallos with no key says so: %v", err)
	}
	// The logo service without the household's key: off, and nothing asked of anyone.
	got, _, err := m["FinancesFindLogos"].Call(context.Background(), []json.RawMessage{json.RawMessage(`[{"key":"name:publix","name":"Publix"}]`)})
	if f, ok := got.(foundLogos); err != nil || !ok || f.On || f.View != nil {
		t.Errorf("with no key: %#v, %v", got, err)
	}
	if _, _, err := m["FinancesFindLogos"].Call(context.Background(), []json.RawMessage{json.RawMessage(`"publix"`)}); err == nil {
		t.Error("a word taken as a list")
	}
}

// The web page's methods come from three tables: a name in two would
// silently lose one of them.
func TestWebMethodTablesDoNotOverlap(t *testing.T) {
	h := &Cmd{Homelab: &cli.Homelab{Root: t.TempDir(), UI: &ui.UI{Out: &strings.Builder{}}}}
	seen := map[string]int{}
	for i, part := range []map[string]companion.Method{h.webStatusMethods(), h.webSecretMethods(), h.webSendMethods()} {
		for name := range part {
			if j, ok := seen[name]; ok {
				t.Errorf("%s is in tables %d and %d", name, j, i)
			}
			seen[name] = i
		}
	}
	var got []string
	for name := range h.webMethods() {
		got = append(got, name)
	}
	slices.Sort(got)
	want := []string{"Answers", "BackupGaps", "ClearStopped", "CopyAppKey", "CopySetting", "CrashSeen", "DownloadsPrivate", "Explainer",
		"Kept", "MarkKept", "MeasureStorage", "Month", "NetSpeed", "People", "QR", "RecoveryKit", "SecondCopy", "SendTargets", "SendToPhone", "StartRuntime", "Storage", "Unkept", "UpdateWizard", "Usage", "WizardUpdate"}
	if !slices.Equal(got, want) || len(seen) != len(want) {
		t.Errorf("webMethods = %v (%d in the tables), want %v", got, len(seen), want)
	}
}

// Home's Start from a phone: a change (a device that only looks is refused), which opens the runtime or says why not,
// never a command to type.
func TestStartingTheRuntimeFromAPhone(t *testing.T) {
	was := AskRuntime
	defer func() { AskRuntime = was }()
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	h.Host = host.For("darwin")
	m := h.webMethods()["StartRuntime"]
	if !m.Change {
		t.Error("a device that only looks can start it")
	}
	for _, c := range []struct {
		asked bool
		err   error
		want  string
	}{
		{true, nil, ""},
		{false, nil, "Start it on the computer"},
		{true, errors.New("exit status 1"), "OrbStack didn't open: is someone signed in on the computer?"},
	} {
		var got host.Profile
		AskRuntime = func(p host.Profile) (bool, error) { got = p; return c.asked, c.err }
		_, _, err := m.Call(context.Background(), nil)
		if said := fmt.Sprint(err); (err == nil) != (c.want == "") || (err != nil && said != c.want) {
			t.Errorf("asked %v, %v: said %v, want %q", c.asked, c.err, err, c.want)
		}
		if got.Runtime != "OrbStack" {
			t.Errorf("started %q", got.Runtime)
		}
	}
}

// Once begun, connecting the apps outlives the phone that asked (its screen locked, the link lost), but not for ever,
// and still knows who asked.
func TestAChangeRunsToTheEndWithoutItsPhone(t *testing.T) {
	type who struct{}
	asked, gone := context.WithCancel(context.WithValue(context.Background(), who{}, "iPad"))
	ctx, cancel := toTheEnd(asked, time.Minute)
	defer cancel()
	gone()
	if ctx.Err() != nil || ctx.Value(who{}) != "iPad" {
		t.Errorf("the phone going ended it: %v, asked by %v", ctx.Err(), ctx.Value(who{}))
	}
	short, stop := toTheEnd(asked, time.Nanosecond)
	defer stop()
	select {
	case <-short.Done():
	case <-time.After(5 * time.Second):
		t.Error("it has no end")
	}
}

// A device limited in Settings › Devices can't lift its own limit, or hand a second device more than it has; one with no
// limit does all the computer does (the owner's, Nov 26).
func TestADeviceGivesNoMoreThanItHas(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	st := companion.NewStore(companion.StorePath(root))
	pair := func(name, finances string, until time.Time) companion.Device {
		t.Helper()
		code, err := st.NewPairing(name, true, finances)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.Pair(code, name); err != nil {
			t.Fatal(err)
		}
		d, err := st.SetUntil(name, until)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	day := time.Now().Add(24 * time.Hour)
	full, look := pair("full", companion.FinancesEdit, time.Time{}), pair("look", companion.FinancesView, time.Time{})
	none, guest := pair("none", "", time.Time{}), pair("guest", companion.FinancesEdit, day)
	methods := h.ServedMethods()
	money := ""
	for _, a := range h.Catalog.Apps {
		if a.Category() == "finance" {
			money = a.ID
		}
	}
	for _, c := range []struct {
		by      companion.Device
		name    string
		args    []any
		refused bool
	}{
		{none, "SetPhoneFinances", []any{none.ID, "view"}, true},
		{none, "SetPhoneFinances", []any{full.ID, "edit"}, true},
		{none, "PairPhone", []any{"second", true, "card"}, true},
		{none, "PairPhone", []any{"second", true, ""}, false},
		{look, "SetPhoneFinances", []any{look.ID, "edit"}, true},
		{look, "SetPhoneFinances", []any{look.ID, " EDIT"}, true},
		{look, "SetPhoneFinances", []any{none.ID, "view"}, false},
		{guest, "SetPhoneUntil", []any{guest.ID, 0}, true},
		{guest, "SetPhoneUntil", []any{guest.ID, 720}, true},
		{guest, "PairPhone", []any{"second", false, ""}, true},
		{guest, "PairPerson", []any{"anna"}, true},
		{guest, "SetPhonePerson", []any{full.ID, ""}, true},
		{guest, "SetPhoneCanChange", []any{look.ID, true}, true},
		{guest, "SetPhoneCanChange", []any{look.ID, false}, false},
		{guest, "SetPhoneFinances", []any{look.ID, ""}, false},
		{full, "SetPhoneFinances", []any{none.ID, "edit"}, false},
		{full, "SetPhoneUntil", []any{guest.ID, 0}, false},
		{full, "PairPhone", []any{"third", true, "edit"}, false},
		{none, "CopySetting", []any{"SIMPLEFIN_ACCESS_SECRET"}, true},
		{look, "CopySetting", []any{"PLAID_SECRET"}, true},
		// Not through a household member either, whose own phone may change Finances.
		{none, "PairPerson", []any{"anna"}, true},
		{none, "SetPhonePerson", []any{full.ID, ""}, true},
		{none, "PersonAction", []any{"share", "anna", "", []string{"bills"}}, true},
		{look, "CopySignIn", []any{money, "KEY"}, true},
		{look, "CopyAppKey", []any{money}, true},
	} {
		var raw []json.RawMessage
		for _, a := range c.args {
			b, _ := json.Marshal(a)
			raw = append(raw, b)
		}
		_, _, err := methods[c.name].Call(companion.WithCaller(context.Background(), c.by), raw)
		if refused := err != nil && strings.Contains(err.Error(), "on the computer"); refused != c.refused || !c.refused && err != nil {
			t.Errorf("%s by %q %v: %v", c.name, c.by.Name, c.args, err)
		}
	}
}

// Who has which phone is for a device that may send to one; an app's log is not for a wall screen.
func TestAWallScreenReadsNoNamesOrLogs(t *testing.T) {
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	methods := h.ServedMethods()
	if m := methods["SendTargets"]; !m.Change || !m.Private || m.Member {
		t.Errorf("SendTargets: %+v", m)
	}
	wall := companion.WithCaller(context.Background(), companion.Device{Name: "Kitchen", Kiosk: true})
	for _, name := range []string{"Logs", "LogProblems"} {
		if _, _, err := methods[name].Call(wall, []json.RawMessage{json.RawMessage(`"jellyfin"`)}); err == nil || !strings.Contains(err.Error(), "wall screen") {
			t.Errorf("%s on a wall screen: %v", name, err)
		}
	}
}
