//go:build ignore

// The Finances of a release that has them, kept by that release's own code: make.sh runs it after main.go. The household
// is the two JSON files beside this one, read as that release reads its own, so a field it did not know yet is left out,
// as it was in a folder of that time.
//
//	go run ./cmd/fixture/finance.go <homelab folder> <household.json> <ledger.json>
package main

import (
	"fmt"
	"os"

	"github.com/Snooper42/homelab-wizard/internal/finance"
)

func main() {
	if err := write(os.Args[1], os.Args[2], os.Args[3]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func write(root, household, ledger string) error {
	p, err := finance.Load(household)
	if err != nil {
		return err
	}
	l, err := finance.LoadLedger(ledger)
	if err != nil {
		return err
	}
	// None is there yet: the revision a file never read has.
	none, err := finance.Load(finance.Path(root))
	if err != nil {
		return err
	}
	p.Rev = none.Rev
	if p, err = finance.Save(finance.Path(root), p); err != nil {
		return err
	}
	if none, err := finance.LoadLedger(finance.LedgerPath(root)); err != nil {
		return err
	} else {
		l.Rev = none.Rev
	}
	_, err = finance.SaveLedger(finance.LedgerPath(root), l, p)
	return err
}
