package servecmd

import (
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Snooper42/homelab-wizard/internal/cli/clitest"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/ui"
)

// servedCalls reads this package's own code: for each method a device may call, and each function beside them, the
// names it calls, in order ("save" for save(ctx), "SetFinances" for st.SetFinances(...)). A name passed on as a value
// (h.SetEnv, handed to a bank's sign-in) counts too.
func servedCalls(t *testing.T) (methods, others map[string][]string) {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	names := func(n ast.Node) []string {
		var out []string
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && x.Name == "settings" && n.Sel.Name == "Save" {
					out = append(out, "settings.Save")
				} else {
					out = append(out, n.Sel.Name)
				}
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.Ident); ok {
					out = append(out, f.Name)
				}
			}
			return true
		})
		return out
	}
	methods, others = map[string][]string{}, map[string][]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			served := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				kv, ok := n.(*ast.KeyValueExpr)
				if !ok {
					return true
				}
				key, ok := kv.Key.(*ast.BasicLit)
				if !ok || key.Kind != token.STRING {
					return true
				}
				hasCode := false
				ast.Inspect(kv.Value, func(n ast.Node) bool {
					_, lit := n.(*ast.FuncLit)
					hasCode = hasCode || lit
					return true
				})
				if !hasCode {
					return true
				}
				name, _ := strconv.Unquote(key.Value)
				methods[name], served = names(kv.Value), true
				return false
			})
			if !served {
				others[file+" "+fn.Name.Name] = names(fn.Body)
			}
		}
	}
	return methods, others
}

// Whatever gives a device more asks mayGive first, so that one limited in Settings › Devices can't lift its own limit
// or hand on more than it has: a method added later too.
func TestWhatGivesADeviceMoreAsksFirst(t *testing.T) {
	gives := []string{"NewPairing", "NewPersonPairing", "SetPerson", "SetCanChange", "SetFinances", "SetUntil"}
	methods, others := servedCalls(t)
	found := map[string]bool{}
	for name, calls := range methods {
		at := slices.IndexFunc(calls, func(c string) bool { return slices.Contains(gives, c) })
		if at < 0 {
			continue
		}
		found[name] = true
		if asked := slices.Index(calls, "mayGive"); asked < 0 || asked > at {
			t.Errorf("%s calls %s without asking mayGive first", name, calls[at])
		}
	}
	for _, name := range []string{"PairPhone", "PairPerson", "SetPhonePerson", "SetPhoneCanChange", "SetPhoneFinances", "SetPhoneUntil"} {
		if !found[name] {
			t.Errorf("%s isn't seen to give anything: this test no longer reads the code right", name)
		}
	}
	// Outside the methods: the command line, at the computer, and the owner's phone, which only takes away.
	for name, calls := range others {
		if strings.HasPrefix(name, "phone.go ") || name == "serve_phone.go lowerPhone" {
			continue
		}
		if i := slices.IndexFunc(calls, func(c string) bool { return slices.Contains(gives, c) }); i >= 0 {
			t.Errorf("%s calls %s: a device may reach it without mayGive", name, calls[i])
		}
	}
}

// A device changes .env through SaveSettings, which refuses every setting that is changed on the computer. The few
// methods that write a setting another way are here, each with what it may write; a new one needs a look first.
func TestFewMethodsWriteSettingsPastSaveSettings(t *testing.T) {
	writes := []string{"settings.Save", "save", "SetEnv", "KeepKey", "SetCloudflareToken"}
	may := map[string]string{
		"TidySetInbox":       "when, and which of today's folders (inboxFrom)",
		"TidySetPace":        "how fast videos are made smaller",
		"TidySetHidden":      "what Library lists",
		"TidyComicKey":       "a key pasted there, once Comic Vine takes it",
		"AddKey":             "a key pasted there, once Immich takes it",
		"SetCloudflareToken": "a token pasted there, once Cloudflare takes it",
		// For a device that may change Finances:
		"FinancesPlaidSignIn": "the sign-in under way at a bank",
		"FinancesPlaidCheck":  "the bank just signed in to",
	}
	methods, others := servedCalls(t)
	root, _ := clitest.RepoCopy(t)
	h, err := newCmd(&ui.UI{Out: &strings.Builder{}}, root)
	if err != nil {
		t.Fatal(err)
	}
	served := h.ServedMethods()
	for _, name := range slices.Sorted(maps.Keys(methods)) {
		calls := methods[name]
		at := slices.IndexFunc(calls, func(c string) bool { return slices.Contains(writes, c) })
		_, ok := may[name]
		switch m := served[name]; {
		case at < 0 && ok:
			t.Errorf("%s writes no setting now: take it off the list", name)
		case at >= 0 && !ok:
			t.Errorf("%s writes settings with %s, past what SaveSettings refuses", name, calls[at])
		case ok && m.Finances != companion.FinancesEdit && (!m.Change || !m.Private):
			t.Errorf("%s writes a setting: only a device allowed to make changes, over https", name)
		}
	}
	beside := map[string]string{
		"serve_phone.go savePhoneSettings": "SaveSettings, after its checks",
		"serve_phone_push.go pushKey":      "the homelab's own key for alerts, made once",
	}
	for name, calls := range others {
		if beside[name] != "" || strings.HasPrefix(name, "finances") { // the command line's, at the computer
			continue
		}
		if i := slices.IndexFunc(calls, func(c string) bool { return slices.Contains(writes, c) }); i >= 0 {
			t.Errorf("%s writes settings with %s: say here why a device may reach it", name, calls[i])
		}
	}
	if in := methods["TidySetInbox"]; slices.Index(in, "inboxFrom") < 0 || slices.Index(in, "inboxFrom") > slices.Index(in, "save") {
		t.Error("TidySetInbox saves folders without inboxFrom's check")
	}
}
