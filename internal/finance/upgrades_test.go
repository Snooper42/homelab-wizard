package finance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestAnEarlierReleasesFinancesKeepEverything opens the Finances an earlier release's own code kept
// (testdata/upgrades/<tag>/data) and saves them with this one, as the first change after an update does: nothing a
// household typed may go, or read as another number. A field this build adds is fine.
func TestAnEarlierReleasesFinancesKeepEverything(t *testing.T) {
	sets, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "upgrades", "v*", "data", "finance.json"))
	if len(sets) < 2 {
		t.Fatalf("%d releases' Finances in testdata/upgrades, want at least 2", len(sets))
	}
	for _, plan := range sets {
		from := filepath.Dir(plan)
		t.Run(filepath.Base(filepath.Dir(from)), func(t *testing.T) {
			root := t.TempDir()
			for _, name := range []string{"finance.json", "finance-ledger.json"} {
				data, err := os.ReadFile(filepath.Join(from, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(root, "data"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "data", name), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			p, err := Load(Path(root))
			if err != nil {
				t.Fatal(err)
			}
			l, err := LoadLedger(LedgerPath(root))
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Accounts) != 6 || len(p.Payments) != 4 || len(l.Transactions) != 7 {
				t.Fatalf("read %d accounts, %d payments, %d transactions; want 6, 4, 7", len(p.Accounts), len(p.Payments), len(l.Transactions))
			}
			if p, err = Save(Path(root), p); err != nil {
				t.Fatalf("the plan is refused: %v", err)
			}
			if _, err = SaveLedger(LedgerPath(root), l, p); err != nil {
				t.Fatalf("the transactions are refused: %v", err)
			}
			for _, name := range []string{"finance.json", "finance-ledger.json"} {
				was, is := readAny(t, filepath.Join(from, name)), readAny(t, filepath.Join(root, "data", name))
				for _, lost := range gone(name, was, is) {
					t.Error(lost)
				}
			}
		})
	}
}

func readAny(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// gone is each value in was that is not in is, by where it was.
func gone(at string, was, is any) []string {
	switch w := was.(type) {
	case map[string]any:
		have, _ := is.(map[string]any)
		var out []string
		for k, v := range w {
			out = append(out, gone(at+"."+k, v, have[k])...)
		}
		return out
	case []any:
		have, _ := is.([]any)
		if len(have) != len(w) {
			return []string{fmt.Sprintf("%s: %d were kept, now %d", at, len(w), len(have))}
		}
		var out []string
		for i := range w {
			out = append(out, gone(fmt.Sprintf("%s[%d]", at, i), w[i], have[i])...)
		}
		return out
	}
	if was != is {
		return []string{fmt.Sprintf("%s was %v, now %v", at, was, is)}
	}
	return nil
}
