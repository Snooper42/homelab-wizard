// Package tapadd adds what an iPhone's Apple Pay paid to Finances: a
// Shortcut the household makes sends the shop, the amount and the card as
// each tap happens. Its key can only add a purchase: it reads nothing, and
// changes and removes nothing.
package tapadd

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Snooper42/homelab-wizard/internal/envfile"
	"github.com/Snooper42/homelab-wizard/internal/finance"
)

const (
	// Key keeps the Shortcut's key in .env (0600); empty, nothing is taken.
	Key = "FINANCES_TAP_SECRET"
	// Path is where the companion takes one, on its https address.
	Path = "/finances/add"
	// maxHour is the most taken in an hour: a key that got out can't fill
	// the ledger up.
	maxHour = 40
	// again is how long the same purchase sent twice is one: the Shortcut
	// run again.
	again = 2 * time.Minute
)

// ErrKey is a key that isn't this homelab's, or taps turned off.
var ErrKey = errors.New("this Shortcut's key is not this homelab's: copy it again from Finances")

// A Tap is a purchase as the Shortcut sends it: Apple Pay's own words.
type Tap struct {
	Shop   string `json:"shop"`
	Amount string `json:"amount"`
	Card   string `json:"card"`
}

// A Taker adds taps to the Finances in the homelab folder at root.
type Taker struct {
	Root string
	// Now is the clock; nil is time.Now.
	Now func() time.Time

	mu    sync.Mutex
	taken []taken
}

type taken struct {
	at time.Time
	t  Tap
}

// Secret is the key as .env has it, "" when taps are off.
func Secret(root string) string {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return ""
	}
	k, _ := env.Get(Key)
	return strings.TrimSpace(k)
}

// A Link is what the Shortcut is given: where to send, and its key.
type Link struct {
	On  bool   `json:"on"`
	URL string `json:"url,omitempty"`
	Key string `json:"key,omitempty"`
	// Heard is how the Shortcut got on with that key.
	Heard Heard `json:"heard"`
}

// Set turns taps on ("on", a new key each time) or off ("off"), or only
// says how they stand (""). base is the companion's https address.
func Set(root, base, do string) (Link, error) {
	key := Secret(root)
	switch do {
	case "":
	case "on":
		if base == "" {
			return Link{}, errors.New("this needs Tailscale or the homelab's own domain: a purchase is never sent over the home Wi-Fi")
		}
		var err error
		if key, err = turn(root, true); err != nil {
			return Link{}, err
		}
	case "off":
		if _, err := turn(root, false); err != nil {
			return Link{}, err
		}
		key = ""
	default:
		return Link{}, fmt.Errorf("on, off, or nothing, not %q", do)
	}
	if key == "" {
		return Link{}, nil
	}
	return Link{On: true, URL: base + Path, Key: key, Heard: loadHeard(root)}, nil
}

// turn turns taps on with a new key (the old one stops working), or off,
// and gives the key.
func turn(root string, on bool) (string, error) {
	env, err := envfile.Load(filepath.Join(root, ".env"))
	if err != nil {
		return "", err
	}
	if !env.Exists() {
		return "", errors.New(".env does not exist yet; start the homelab first")
	}
	key := ""
	if on {
		b := make([]byte, 24)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		key = hex.EncodeToString(b)
	}
	env.Set(Key, key)
	if err := env.Save(); err != nil {
		return "", errors.New("couldn't keep the Shortcut's key in .env")
	}
	forget(root)
	return key, nil
}

// Add keeps a purchase sent with key, and says so in a line the Shortcut
// can show.
func (k *Taker) Add(key string, body []byte) (string, error) {
	have := Secret(k.Root)
	if len(have) < 32 || subtle.ConstantTimeCompare([]byte(key), []byte(have)) != 1 {
		return "", ErrKey
	}
	now := time.Now()
	if k.Now != nil {
		now = k.Now()
	}
	said, added, err := k.add(body, now)
	problem := ""
	if err != nil {
		problem = err.Error()
	}
	note(k.Root, now, added, problem)
	return said, err
}

func (k *Taker) add(body []byte, now time.Time) (said string, added bool, err error) {
	var t Tap
	if err := json.Unmarshal(body, &t); err != nil {
		return "", false, errors.New("send shop, amount and card, as text")
	}
	t.Shop, t.Card = line(t.Shop), line(t.Card)
	if t.Shop == "" && t.Card == "" && strings.TrimSpace(t.Amount) == "" { // run by hand, to try it: nothing was paid
		return "Got through: now pay with your iPhone", false, nil
	}
	amount, err := money(t.Amount)
	if err != nil {
		return "", false, err
	}
	if t.Shop == "" {
		t.Shop = "Apple Pay" // iOS now and then leaves the shop out: the money still went.
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.taken = slices.DeleteFunc(k.taken, func(o taken) bool { return now.Sub(o.at) > time.Hour })
	said = fmt.Sprintf("%s, %.2f", t.Shop, amount)
	if slices.ContainsFunc(k.taken, func(o taken) bool { return o.t == t && now.Sub(o.at) < again }) {
		return "Already added: " + said, false, nil
	}
	if len(k.taken) >= maxHour {
		return "", false, fmt.Errorf("%d were added this hour, the most taken", maxHour)
	}
	if err := keep(k.Root, t, amount, now); err != nil {
		return "", false, err
	}
	k.taken = append(k.taken, taken{now, t})
	return "Added: " + said, true, nil
}

// keep writes it into the ledger, over again when another device saved in
// between.
func keep(root string, t Tap, amount float64, now time.Time) error {
	p, err := finance.Load(finance.Path(root))
	if err != nil {
		return err
	}
	for try := 0; ; try++ {
		l, err := finance.LoadLedger(finance.LedgerPath(root))
		if err != nil {
			return err
		}
		account, sure := accountFor(p, l, t.Card)
		if account == "" {
			return errors.New("add an account in Finances first")
		}
		l.Transactions = append(l.Transactions, finance.Transaction{Date: now.Format("2006-01-02"), At: now.UTC().Format(time.RFC3339), Account: account, Amount: -amount, Payee: t.Shop, Tap: t.Card, Unsure: !sure, Review: true})
		if _, err = finance.SaveLedger(finance.LedgerPath(root), l, p); err == nil || !errors.Is(err, finance.ErrChanged) || try == 4 {
			return err
		}
	}
}

// accountFor is the account a card in Apple Wallet is: the one its last tap
// was kept on once looked over, else the only one its name fits, else a
// guess to look over.
func accountFor(p finance.Plan, l finance.Ledger, card string) (id string, sure bool) {
	open := func(id string) bool {
		return slices.ContainsFunc(p.Accounts, func(a finance.Account) bool { return a.ID == id })
	}
	for i := len(l.Transactions) - 1; card != "" && i >= 0; i-- {
		if t := l.Transactions[i]; strings.EqualFold(t.Tap, card) && !t.Review && open(t.Account) {
			return t.Account, true
		}
	}
	var pays []finance.Account
	for _, a := range p.Accounts {
		if a.Kind == "card" || a.Kind == "checking" {
			pays = append(pays, a)
		}
	}
	best, most, tied := "", 0, false
	for _, a := range pays {
		n := alike(card, a.Name+" "+a.Detail+" "+a.Institution)
		if n > most {
			best, most, tied = a.ID, n, false
		} else if n == most {
			tied = true
		}
	}
	if best != "" {
		return best, !tied
	}
	// What it was mostly bought with lately, or the first that could be.
	count := map[string]int{}
	for _, t := range l.Transactions[max(0, len(l.Transactions)-60):] {
		if t.Amount < 0 && t.To == "" && slices.ContainsFunc(pays, func(a finance.Account) bool { return a.ID == t.Account }) {
			if count[t.Account]++; count[t.Account] > count[best] {
				best = t.Account
			}
		}
	}
	if best == "" && len(pays) > 0 {
		best = pays[0].ID
	} else if best == "" && len(p.Accounts) > 0 {
		best = p.Accounts[0].ID
	}
	return best, false
}

// plain are the words that tell no card from another.
var plain = map[string]bool{"card": true, "credit": true, "debit": true, "visa": true, "mastercard": true, "rewards": true, "the": true, "of": true, "bank": true, "checking": true}

// alike counts the words a card's name shares with an account's.
func alike(card, account string) int {
	split := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	has := map[string]bool{}
	for _, w := range split(account) {
		has[w] = true
	}
	n := 0
	for _, w := range split(card) {
		if has[w] && !plain[w] {
			n++
			has[w] = false
		}
	}
	return n
}

var number = regexp.MustCompile(`\d[\d.,\s]*`)

// money reads an amount as a phone writes it: $12.34, US$1,204.50, 12,34 €.
func money(s string) (float64, error) {
	m := strings.TrimRight(strings.Join(strings.Fields(number.FindString(s)), ""), ".,")
	if i := strings.LastIndexAny(m, ".,"); i >= 0 && len(m)-i == 3 {
		m = strings.NewReplacer(".", "", ",", "").Replace(m[:i]) + "." + m[i+1:]
	} else {
		m = strings.ReplaceAll(m, ",", "")
	}
	n, err := strconv.ParseFloat(m, 64)
	if err != nil || n <= 0 || n >= 1e6 {
		return 0, errors.New("no amount was sent")
	}
	return n, nil
}

// line is one line of words, no longer than a payee needs.
func line(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimSpace(string(r[:80]))
	}
	return s
}
