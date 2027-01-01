package finance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/lockedfile"
)

// Path is the plan in the homelab folder; the nightly backup copies data/*.json.
func Path(root string) string { return filepath.Join(root, "data", "finance.json") }

// Load reads the plan; none yet is an empty plan.
func Load(path string) (Plan, error) {
	var p Plan
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		p.Rev = noFile
		return p, nil
	}
	if err != nil {
		return p, err
	}
	return ParsePlan(data)
}

// ParsePlan reads a plan from what its file holds, as Load does: on the
// computer, or on a phone that keeps its plan sealed (mobile/finance).
func ParsePlan(data []byte) (Plan, error) {
	var p Plan
	err := json.Unmarshal(data, &p)
	p.Rev = rev(data)
	// One kept before a check it fails (N56) is not handed on.
	p.Logos = keptLogos(p.Logos)
	return p, err
}

// noFile is the Rev of a plan read before there was a file.
const noFile = "new"

// rev names a version of the file: the start of its SHA-256.
func rev(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

var saving sync.Mutex

// ErrChanged is a save of a plan read before another device saved its own.
var ErrChanged = errors.New("Finances were changed on another device after this was read. The latest is shown now: check your change and save it again")

// Save checks the plan and writes it, readable by its owner only: it is
// the household's money. The file is replaced whole, so a write that
// fails partway leaves the last one. A plan whose Rev is not the file's
// is refused with ErrChanged; the plan saved comes back with its new Rev.
func Save(path string, p Plan) (Plan, error) {
	p, err := Clean(p)
	if err != nil {
		return p, err
	}
	if before, err := Load(path); err == nil {
		stampBalances(p.Accounts, before.Accounts, time.Now())
	}
	was := p.Rev
	p.Rev = ""
	data, err := encode(p)
	if err != nil {
		p.Rev = was
		return p, err
	}
	p.Rev, err = write(path, was, data)
	if err != nil {
		p.Rev = was
		return p, err
	}
	// Pictures no card names any more go after a day; failing to remove one leaves it for the next save.
	_ = pruneCardPictures(filepath.Join(filepath.Dir(path), "finance-cards"), p, time.Now())
	return p, nil
}

// stampBalances gives a balance that changed with no moment of its own the
// one it is saved at: the bank's, and one typed in the iPhone app, kept the
// moment of the balance before, and purchases added since counted twice.
func stampBalances(now, before []Account, at time.Time) {
	for i := range now {
		a := &now[i]
		j := slices.IndexFunc(before, func(b Account) bool { return b.ID == a.ID })
		if j < 0 || a.TypedAt != before[j].TypedAt || a.Updated == "" ||
			a.Balance == before[j].Balance && a.Pending == before[j].Pending && a.Updated == before[j].Updated {
			continue
		}
		a.TypedAt = ""
		if a.Updated == dateOf(at) {
			a.TypedAt = at.UTC().Format(time.RFC3339)
		}
	}
}

// maxMoney is where a number stops being money: nothing a household keeps
// comes near a trillion, and kept as cents a number past it can become
// infinity, which can't be written (N43).
const maxMoney = 1e12

// ErrTooLarge is a plan or ledger with a number too large to be money.
var ErrTooLarge = errors.New("a number in it is too large to be money (a trillion or more): check what was typed or brought in")

// encode is a Finances file's contents, or ErrTooLarge when a number in it
// can't be money: one that can't be encoded, or a trillion or more. A save
// never writes what this refused, so what was there stays (N43: an amount
// of 1e308 once wrote an empty ledger over every transaction).
func encode(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, ErrTooLarge
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var x any
	if err := dec.Decode(&x); err != nil || !money(x) {
		return nil, ErrTooLarge
	}
	return data, nil
}

// money reports whether every number in x, a decoded file, is under maxMoney.
func money(x any) bool {
	switch v := x.(type) {
	case json.Number:
		f, err := v.Float64()
		return err == nil && math.Abs(f) < maxMoney
	case map[string]any:
		for _, e := range v {
			if !money(e) {
				return false
			}
		}
	case []any:
		for _, e := range v {
			if !money(e) {
				return false
			}
		}
	}
	return true
}

// write replaces a Finances file with data, owner-only, when the file is
// still the one read (its rev was); it returns the new rev. With no rev
// nothing was read, so it is only ever a first file, never written over
// one there is. The computer's app and the phones' server each save;
// within one, a save is checked and written before the next is.
func write(path, was string, data []byte) (string, error) {
	saving.Lock()
	defer saving.Unlock()
	data = append(data, '\n')
	// Checked and written under the lock beside the file, which the other
	// process (the app, or the phones' server) takes too.
	var refused error
	err := lockedfile.Update(path, 0o600, func(old []byte) ([]byte, bool) {
		now := noFile
		if old != nil {
			now = rev(old)
		}
		if now != was && (was != "" || old != nil) {
			refused = ErrChanged
			return nil, false
		}
		return data, true
	})
	if err == nil {
		err = refused
	}
	if err != nil {
		return "", err
	}
	return rev(data), nil
}
