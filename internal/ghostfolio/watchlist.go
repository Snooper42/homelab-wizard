package ghostfolio

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
)

// lookBack is how far back a followed ticker's prices are read: a year,
// for Investments to be set against it, and what weekends take.
const lookBack = 372

// priced is a followed ticker with its price on day and the days before.
// One Ghostfolio has kept few days of is asked for (an admin's token may;
// another's is refused, and that is all): they are there at a later read.
func (g Session) priced(ctx context.Context, w finance.Watched, day string) (finance.Watched, string, bool) {
	price, currency, back, ok := g.quoteBack(ctx, w.DataSource, w.Symbol, lookBack)
	if !ok {
		return w, "", false
	}
	if path, ok := symbolPath(w.DataSource, w.Symbol); ok && len(back) < lookBack/2 {
		_ = g.Call(ctx, http.MethodPost, "/admin/gather"+path, nil, nil)
	}
	back = slices.DeleteFunc(back, func(p finance.Point) bool { return p.Date >= day })
	return w.Filled(back).Priced(day, price), currency, true
}

// priceWatched prices each followed ticker again on day; one Ghostfolio
// has no price for keeps its last.
func (g Session) priceWatched(ctx context.Context, list []finance.Watched, day string) []finance.Watched {
	out := make([]finance.Watched, 0, len(list))
	for _, w := range list {
		w, _, _ = g.priced(ctx, w, day)
		out = append(out, w)
	}
	return out
}

// FollowInto follows a ticker FindSymbol found (the Watchlist): priced by
// Ghostfolio now, kept in the plan at root with the day and that price.
// One followed already is left as it is; one Ghostfolio has no price for
// is refused, saying so.
func FollowInto(ctx context.Context, root string, s Symbol) (finance.Plan, error) {
	path := finance.Path(root)
	p, err := finance.Load(path)
	if err != nil {
		return p, err
	}
	symbol := strings.ToUpper(strings.TrimSpace(s.Symbol))
	if symbol == "" {
		return p, errors.New("follow which ticker? None was given")
	}
	for _, w := range p.Watch {
		if strings.EqualFold(w.Symbol, symbol) {
			return p, nil
		}
	}
	g, err := SignIn(ctx, core.Env(root))
	if err != nil {
		return p, err
	}
	day := time.Now().Format("2006-01-02")
	w, currency, ok := g.priced(ctx, finance.Watched{Symbol: symbol, Name: strings.TrimSpace(s.Name), DataSource: s.DataSource, Since: day}, day)
	if !ok {
		return p, fmt.Errorf("Ghostfolio has no price for %s right now: try again later, or another ticker", symbol)
	}
	if currency == "" {
		currency = strings.ToUpper(strings.TrimSpace(s.Currency))
	}
	w.Currency, w.From = currency, w.Price
	p.Watch = append(p.Watch, w)
	return finance.Save(path, p)
}

// Symbol is a ticker Ghostfolio found: its symbol, name, the currency
// it trades in, and where Ghostfolio prices it.
type Symbol struct {
	Symbol     string `json:"symbol"`
	Name       string `json:"name"`
	Currency   string `json:"currency"`
	DataSource string `json:"dataSource"`
}

// FindSymbol looks a ticker or a name up in Ghostfolio, for the
// form to offer its matches; nothing typed finds nothing.
func FindSymbol(ctx context.Context, env map[string]string, query string) ([]Symbol, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []Symbol{}, nil
	}
	g, err := SignIn(ctx, env)
	if err != nil {
		return nil, err
	}
	var found struct {
		Items []Symbol `json:"items"`
	}
	if err := g.Read(ctx, "/symbol/lookup?query="+url.QueryEscape(strings.ToLower(query)), &found); err != nil {
		return nil, err
	}
	out := []Symbol{}
	for _, s := range found.Items {
		s.Symbol, s.Name = strings.TrimSpace(s.Symbol), strings.TrimSpace(s.Name)
		if s.Symbol == "" || s.DataSource == "" {
			continue
		}
		out = append(out, s)
		if len(out) == 8 {
			break
		}
	}
	return out, nil
}
