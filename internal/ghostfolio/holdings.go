package ghostfolio

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
)

// gfHolding is a holding as Ghostfolio answers: its symbol, name, and kind
// on it (before 2.249) or under assetProfile (since); its numbers in the
// user's base currency, its worth missing while it has no price yet.
type gfHolding struct {
	Symbol        string `json:"symbol"`
	Name          string `json:"name"`
	AssetSubClass string `json:"assetSubClass"`
	AssetProfile  *struct {
		Symbol        string `json:"symbol"`
		Name          string `json:"name"`
		AssetSubClass string `json:"assetSubClass"`
	} `json:"assetProfile"`
	Quantity            num  `json:"quantity"`
	Investment          num  `json:"investment"`
	MarketPrice         num  `json:"marketPrice"`
	ValueInBaseCurrency *num `json:"valueInBaseCurrency"`
}

// gfHoldings is a list of holdings, or (details, in older versions) one by symbol.
type gfHoldings []gfHolding

func (h *gfHoldings) UnmarshalJSON(b []byte) error {
	var list []gfHolding
	if err := json.Unmarshal(b, &list); err == nil {
		*h = list
		return nil
	}
	var bySymbol map[string]gfHolding
	if err := json.Unmarshal(b, &bySymbol); err != nil {
		return err
	}
	keys := make([]string, 0, len(bySymbol))
	for k := range bySymbol {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		*h = append(*h, bySymbol[k])
	}
	return nil
}

// holdings reads one account's holdings: its own address since 2.4x,
// else details (older versions), both filtered to the account.
func (g Session) holdings(ctx context.Context, id string) (gfHoldings, error) {
	var got struct {
		Holdings gfHoldings `json:"holdings"`
	}
	q := "?accounts=" + url.QueryEscape(id)
	err := g.Read(ctx, "/portfolio/holdings"+q, &got)
	if errors.As(err, new(missing)) {
		err = g.Read(ctx, "/portfolio/details"+q, &got)
	}
	return got.Holdings, err
}

// Investments reads each of Ghostfolio's accounts: its worth and
// holdings in the account's own currency (Ghostfolio's base turned into
// it at the rate its own two figures give), the largest first; cash, and
// holdings sold, left out.
func Investments(ctx context.Context, env map[string]string) ([]finance.Invested, error) {
	g, err := SignIn(ctx, env)
	if err != nil {
		return nil, err
	}
	var list struct {
		Accounts []struct {
			ID                  string `json:"id"`
			Name                string `json:"name"`
			Currency            string `json:"currency"`
			Balance             num    `json:"balance"`
			Value               *num   `json:"value"`
			ValueInBaseCurrency num    `json:"valueInBaseCurrency"`
		} `json:"accounts"`
	}
	if err := g.Read(ctx, "/account", &list); err != nil {
		return nil, err
	}
	out := []finance.Invested{}
	for _, x := range list.Accounts {
		name := strings.TrimSpace(x.Name)
		if name == "" || x.ID == "" {
			continue
		}
		// Ghostfolio's own figure for the account gives the rate from its
		// base currency to the account's; its worth is added up below.
		rate := 1.0
		if x.Value != nil {
			if own, base := float64(*x.Value), float64(x.ValueInBaseCurrency); base > 0 && own > 0 {
				rate = own / base
			}
		}
		found, err := g.holdings(ctx, x.ID)
		if err != nil {
			return nil, err
		}
		inv := finance.Invested{Name: name, Currency: strings.ToUpper(strings.TrimSpace(x.Currency)), Holdings: []finance.Holding{}}
		// What the account is worth is its cash and its holdings, as the
		// card lists them: Ghostfolio's own figure for the account can
		// lag a buy just put in, while its holdings already have it.
		worth := float64(x.Balance)
		// Ghostfolio says nothing went into a holding until it has its
		// prices (one just bought), and its worth is then only what was
		// paid: what was paid is read from its buys and sales, its worth
		// from today's price Ghostfolio looks up, and Ghostfolio is asked
		// to gather the symbol's prices itself (an admin's token may;
		// another's is refused, and that is all). Its own count of a
		// holding's shares can be far off then while its buys and sales
		// are right, so each holding's is checked against those: read
		// once for the account, and trusted only when the list is whole.
		var acts []gfActivity
		read, whole := false, false
		for _, h := range found {
			sym, title, sub := h.Symbol, h.Name, h.AssetSubClass
			if p := h.AssetProfile; p != nil {
				sym, title, sub = p.Symbol, p.Name, p.AssetSubClass
			}
			shares := float64(h.Quantity)
			if strings.EqualFold(sub, "CASH") || shares == 0 || strings.TrimSpace(sym) == "" {
				continue
			}
			if !read {
				read = true
				if got, all, err := g.activitiesWhole(ctx, x.ID); err == nil {
					acts, whole = got, all
				}
			}
			value := shares * float64(h.MarketPrice)
			if h.ValueInBaseCurrency != nil {
				value = float64(*h.ValueInBaseCurrency)
			}
			unpriced := float64(h.Investment) == 0
			recounted := false
			if n, ok := heldOf(acts, x.ID, sym); whole && ok && disagree(shares, n) {
				if n <= 0 {
					continue // sold, by its buys and sales
				}
				// Ghostfolio's worth is of its own count: a share's of it, times those held.
				value, shares, recounted = value/shares*n, n, true
			}
			paid := cents(float64(h.Investment) * rate)
			if paid == 0 && shares > 0 {
				if p, ok := paidFor(acts, x.ID, sym, inv.Currency); ok {
					paid = p
				}
			}
			worthNow, quoted := cents(value*rate), false
			if unpriced && recounted {
				// Unpriced, Ghostfolio's worth is what was paid, not a price.
				worthNow = paid
			}
			if unpriced && shares > 0 {
				if src := sourceOf(acts, x.ID, sym); src != "" {
					if price, code, ok := g.quote(ctx, src, sym); ok && (code == "" || inv.Currency == "" || strings.EqualFold(code, inv.Currency)) {
						worthNow, quoted = cents(shares*price), true
					}
					if path, ok := symbolPath(src, sym); ok {
						_ = g.Call(ctx, http.MethodPost, "/admin/gather"+path, nil, nil)
					}
				}
			}
			inv.Holdings = append(inv.Holdings, finance.Holding{
				Symbol:    strings.ToUpper(strings.TrimSpace(sym)),
				Name:      strings.TrimSpace(title),
				Shares:    shares,
				Paid:      paid,
				Value:     worthNow,
				Quoted:    quoted,
				Recounted: recounted,
				Doubtful:  !recounted && paid > 0 && worthNow > TooMuch*paid,
			})
			worth += worthNow
		}
		inv.Value = cents(worth)
		if !read && worth != 0 {
			if got, all, err := g.activitiesWhole(ctx, x.ID); err == nil {
				acts, whole = got, all
			}
		}
		if put, ok := putInto(acts, x.ID, inv.Currency); whole && ok {
			put = cents(put + float64(x.Balance))
			inv.PaidIn = &put
		}
		sort.SliceStable(inv.Holdings, func(i, j int) bool { return inv.Holdings[i].Value > inv.Holdings[j].Value })
		out = append(out, inv)
	}
	return out, nil
}

func cents(x float64) float64 { return math.Round(x*100) / 100 }

// TooMuch is how many times what was paid a holding may be worth before
// it is marked to check in Ghostfolio (Doubtful), when its buys and sales
// could not be read to count its shares.
const TooMuch = finance.TooMuch

// disagree is two counts of shares more than a rounding apart: a
// thousandth of the larger, and never less than 0.0001 of a share.
func disagree(a, b float64) bool {
	return math.Abs(a-b) > math.Max(0.0001, 0.001*math.Max(math.Abs(a), math.Abs(b)))
}

// Read is what Read now did: the plan as saved, the names of Ghostfolio's
// accounts no account in it matched, and how many accounts and holdings
// Ghostfolio has, matched or not: a read of a Ghostfolio with nothing in
// it yet still shows the token worked.
type Read struct {
	Plan      finance.Plan
	Unmatched []string
	Accounts  int
	Holdings  int
}

// ReadInto reads what each of Ghostfolio's accounts holds and keeps it on
// the plan's accounts it matches (Read now, or once a day on opening
// Finances), in the homelab at root: nothing is kept when the read fails.
func ReadInto(ctx context.Context, root string) (Read, error) {
	found, err := Investments(ctx, core.Env(root))
	if err != nil {
		return Read{}, err
	}
	path := finance.Path(root)
	p, err := finance.Load(path)
	if err != nil {
		return Read{}, err
	}
	p, left := finance.TakeHoldings(p, found, time.Now())
	// The Watchlist's tickers, priced again: one Ghostfolio has no price for
	// now keeps its last. Ghostfolio answered just now, so a sign-in that
	// fails here leaves them as they were rather than failing the read.
	if len(p.Watch) > 0 {
		if g, err := SignIn(ctx, core.Env(root)); err == nil {
			p.Watch = g.priceWatched(ctx, p.Watch, time.Now().Format("2006-01-02"))
		}
	}
	saved, err := finance.Save(path, p)
	if err != nil {
		return Read{}, err
	}
	if left == nil {
		left = []string{}
	}
	held := 0
	for _, f := range found {
		held += len(f.Holdings)
	}
	return Read{Plan: saved, Unmatched: left, Accounts: len(found), Holdings: held}, nil
}
