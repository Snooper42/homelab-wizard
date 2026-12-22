package ghostfolio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
)

// Add is a buy (or, Sold, a sale) typed in on the card: into the
// plan's account Account, or a new investment account NewName; the
// symbol as Ghostfolio found it; how many shares, and what was paid (or
// got) for them in all, in Currency; on Date (YYYY-MM-DD).
type Add struct {
	Account    string  `json:"account,omitempty"`
	NewName    string  `json:"newName,omitempty"`
	Symbol     string  `json:"symbol"`
	DataSource string  `json:"dataSource"`
	Currency   string  `json:"currency"`
	Shares     float64 `json:"shares"`
	Total      float64 `json:"total"`
	Date       string  `json:"date"`
	Sold       bool    `json:"sold,omitempty"`
}

// AddInvestment puts a buy or a sale into Ghostfolio, in the
// Ghostfolio account of the plan account's name (made there first when
// it has none), then the caller reads the investments again (ReadInto). A new account is made
// in Ghostfolio and in the plan by one name, so the two always match; it
// is kept in the plan only once Ghostfolio has taken the buy.
func AddInvestment(ctx context.Context, root string, add Add) error {
	path := finance.Path(root)
	p, err := finance.Load(path)
	if err != nil {
		return err
	}
	add.Symbol, add.NewName = strings.TrimSpace(add.Symbol), strings.TrimSpace(add.NewName)
	day, err := time.ParseInLocation("2006-01-02", add.Date, time.Local)
	switch {
	case add.Symbol == "" || add.DataSource == "" || add.Currency == "":
		return errors.New("pick what was bought from the list Ghostfolio finds")
	case !(add.Shares > 0) || math.IsInf(add.Shares, 0):
		return errors.New("how many shares: more than 0")
	case !(add.Total >= 0) || math.IsInf(add.Total, 0):
		return errors.New("what was paid: type it without a minus")
	case err != nil:
		return fmt.Errorf("the day %q is no date", add.Date)
	case day.After(time.Now()):
		return errors.New("the day is still to come: type the day it was bought")
	}
	// The plan's account, or a new one.
	var acct finance.Account
	if add.NewName != "" {
		acct = finance.Account{Name: add.NewName, Kind: finance.Investment}
	} else {
		found := false
		for _, x := range p.Accounts {
			if x.ID == add.Account {
				acct, found = x, true
			}
		}
		switch {
		case !found:
			return errors.New("pick the account it is in")
		case acct.Kind != finance.Investment && acct.Kind != finance.Retirement:
			return fmt.Errorf("%s is not an investment or retirement account", acct.Name)
		}
	}
	code := strings.ToUpper(acct.Currency)
	if code == "" {
		code = strings.ToUpper(strings.TrimSpace(p.Currency))
	}
	if code == "" {
		code = "USD"
	}

	g, err := SignIn(ctx, core.Env(root))
	if err != nil {
		return err
	}
	id, err := g.accountOf(ctx, acct)
	if err != nil {
		return err
	}
	if id == "" {
		var made struct {
			ID string `json:"id"`
		}
		err := g.Call(ctx, http.MethodPost, "/account", map[string]any{"name": acct.Name, "currency": code, "balance": 0, "platformId": nil}, &made)
		if err != nil {
			return err
		}
		if made.ID == "" {
			return errGhostfolioUnread
		}
		id = made.ID
	}
	kind := "BUY"
	if add.Sold {
		kind = "SELL"
	}
	activity := map[string]any{
		"accountId":  id,
		"currency":   strings.ToUpper(add.Currency),
		"dataSource": add.DataSource,
		"date":       add.Date + "T00:00:00.000Z",
		"fee":        0,
		"quantity":   add.Shares,
		"symbol":     add.Symbol,
		"type":       kind,
		"unitPrice":  add.Total / add.Shares,
	}
	// /activities since 2.249 (the newest answers there only); /order before.
	err = g.Call(ctx, http.MethodPost, "/activities", activity, nil)
	if errors.As(err, new(missing)) {
		err = g.Call(ctx, http.MethodPost, "/order", activity, nil)
	}
	if err != nil {
		return err
	}
	// Ghostfolio prices a symbol new to it only once it has gathered its
	// prices: asked now (an admin's token may), it need not wait a day.
	if path, ok := symbolPath(add.DataSource, strings.ToUpper(strings.TrimSpace(add.Symbol))); ok {
		_ = g.Call(ctx, http.MethodPost, "/admin/gather"+path, nil, nil)
	}
	if add.NewName != "" {
		p.Accounts = append(p.Accounts, acct)
		if _, err := finance.Save(path, p); err != nil {
			return err
		}
	}
	return nil
}

// accountOf is the id of Ghostfolio's account for one of the plan's: the
// one picked by hand, else the same name, else the one name inside the
// other when only one is; "" when it has none.
func (g Session) accountOf(ctx context.Context, acct finance.Account) (string, error) {
	var list struct {
		Accounts []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"accounts"`
	}
	if err := g.Read(ctx, "/account", &list); err != nil {
		return "", err
	}
	want := strings.TrimSpace(acct.Ghostfolio)
	if want == "" {
		want = acct.Name
	}
	plain := func(s string) string { return strings.Join(strings.FieldsFunc(strings.ToLower(s), notWordRune), " ") }
	for _, x := range list.Accounts {
		if plain(x.Name) == plain(want) {
			return x.ID, nil
		}
	}
	if acct.Ghostfolio != "" {
		return "", nil
	}
	var near []string
	for _, x := range list.Accounts {
		n, w := plain(x.Name), plain(want)
		if n != "" && (strings.Contains(n, w) || strings.Contains(w, n)) {
			near = append(near, x.ID)
		}
	}
	if len(near) == 1 {
		return near[0], nil
	}
	return "", nil
}

// Trade is a buy or a sale Ghostfolio keeps, as the card lists it under
// its holding to put right: its id there, the plan's account, the symbol
// as Ghostfolio prices it, how many shares, what was paid (or got) for
// them in all, in Currency, the fee Ghostfolio has on it, and the day.
type Trade struct {
	ID         string  `json:"id"`
	Account    string  `json:"account"`
	Symbol     string  `json:"symbol"`
	DataSource string  `json:"dataSource"`
	Currency   string  `json:"currency"`
	Shares     float64 `json:"shares"`
	Total      float64 `json:"total"`
	Fee        float64 `json:"fee,omitempty"`
	Date       string  `json:"date"`
	Sold       bool    `json:"sold,omitempty"`
}

// gfActivity is a buy or a sale as Ghostfolio answers: its symbol under
// assetProfile (since 2.249) or SymbolProfile (before).
type gfActivity struct {
	ID        string `json:"id"`
	AccountID string `json:"accountId"`
	Date      string `json:"date"`
	Type      string `json:"type"`
	Quantity  num    `json:"quantity"`
	UnitPrice num    `json:"unitPrice"`
	Fee       num    `json:"fee"`
	Currency  string `json:"currency"`
	Profile   *struct {
		Symbol     string `json:"symbol"`
		DataSource string `json:"dataSource"`
		Currency   string `json:"currency"`
	} `json:"assetProfile"`
	Old *struct {
		Symbol     string `json:"symbol"`
		DataSource string `json:"dataSource"`
		Currency   string `json:"currency"`
	} `json:"SymbolProfile"`
}

// investedAccount is the plan's investment or retirement account by id.
func investedAccount(p finance.Plan, id string) (finance.Account, error) {
	for _, a := range p.Accounts {
		if a.ID == id {
			if a.Kind != finance.Investment && a.Kind != finance.Retirement {
				return a, fmt.Errorf("%s is not an investment or retirement account", a.Name)
			}
			return a, nil
		}
	}
	return finance.Account{}, errors.New("pick the account it is in")
}

// activities are the buys, sales and the rest Ghostfolio keeps in one of
// its accounts: /activities since 2.249, /order before.
func (g Session) activities(ctx context.Context, id string) ([]gfActivity, error) {
	list, _, err := g.activitiesWhole(ctx, id)
	return list, err
}

// activitiesWhole is activities, and whether the list is all of them:
// not when Ghostfolio counts more than it sent (a page of them).
func (g Session) activitiesWhole(ctx context.Context, id string) ([]gfActivity, bool, error) {
	var got struct {
		Activities []gfActivity `json:"activities"`
		Count      *num         `json:"count"`
	}
	q := "?accounts=" + url.QueryEscape(id)
	err := g.Read(ctx, "/activities"+q, &got)
	if errors.As(err, new(missing)) {
		err = g.Read(ctx, "/order"+q, &got)
	}
	whole := got.Count == nil || int(*got.Count) <= len(got.Activities)
	return got.Activities, whole, err
}

// sourceOf is the data source Ghostfolio prices a symbol by, from its buys
// and sales in an account; "" when none says.
func sourceOf(acts []gfActivity, id, symbol string) string {
	for _, x := range acts {
		prof := x.Profile
		if prof == nil {
			prof = x.Old
		}
		if prof != nil && x.AccountID == id && strings.EqualFold(strings.TrimSpace(prof.Symbol), symbol) && prof.DataSource != "" {
			return prof.DataSource
		}
	}
	return ""
}

// heldOf is how many shares of a symbol an account holds by its buys
// less its sales; ok is false when it has none, or has an activity that
// counts shares some other way (a valuable, ITEM, or a LIABILITY).
func heldOf(acts []gfActivity, id, symbol string) (n float64, ok bool) {
	for _, x := range acts {
		prof := x.Profile
		if prof == nil {
			prof = x.Old
		}
		if prof == nil || x.AccountID != id || !strings.EqualFold(strings.TrimSpace(prof.Symbol), symbol) {
			continue
		}
		switch x.Type {
		case "BUY":
			n += float64(x.Quantity)
			ok = true
		case "SELL":
			n -= float64(x.Quantity)
			ok = true
		case "ITEM", "LIABILITY":
			return 0, false
		}
	}
	return math.Round(n*1e6) / 1e6, ok
}

// paidFor is what the shares of a symbol still held in an account cost,
// from its buys and sales oldest first: a buy adds what was paid, a sale
// takes off its shares' part of what they cost on average. ok is false
// when there are none, or one is in another currency than code.
func paidFor(acts []gfActivity, id, symbol, code string) (paid float64, ok bool) {
	list := append([]gfActivity(nil), acts...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].Date < list[j].Date })
	held := 0.0
	for _, x := range list {
		prof := x.Profile
		if prof == nil {
			prof = x.Old
		}
		if prof == nil || x.AccountID != id || (x.Type != "BUY" && x.Type != "SELL") || !strings.EqualFold(strings.TrimSpace(prof.Symbol), symbol) {
			continue
		}
		cur := x.Currency
		if cur == "" {
			cur = prof.Currency
		}
		if code != "" && cur != "" && !strings.EqualFold(cur, code) {
			return 0, false
		}
		n := float64(x.Quantity)
		if x.Type == "BUY" {
			paid += n * float64(x.UnitPrice)
			held += n
		} else if held > 0 {
			paid -= paid * math.Min(1, n/held)
			held = math.Max(0, held-n)
		}
		ok = true
	}
	return cents(paid), ok
}

// putInto is what went into an account's holdings less what came out of
// them: buys, less sales, dividends and interest, each with its fee. With
// the account's cash it is the money put in, however a sale or a dividend
// is kept (as cash, bought with again, or taken out). ok is false when one
// is in another currency than code, or of a kind that is no money moved.
func putInto(acts []gfActivity, id, code string) (put float64, ok bool) {
	for _, x := range acts {
		if x.AccountID != id {
			continue
		}
		prof, cur := x.Profile, x.Currency
		if prof == nil {
			prof = x.Old
		}
		if cur == "" && prof != nil {
			cur = prof.Currency
		}
		if code != "" && cur != "" && !strings.EqualFold(cur, code) {
			return 0, false
		}
		amount := float64(x.Quantity) * float64(x.UnitPrice)
		switch x.Type {
		case "BUY", "FEE":
			put += amount + float64(x.Fee)
		case "SELL", "DIVIDEND", "INTEREST":
			put -= amount - float64(x.Fee)
		default:
			return 0, false
		}
	}
	return put, true
}

// trades signs in and lists the buys and sales Ghostfolio keeps in the
// plan's account (of symbol, when one is given), the newest first, with
// the session and Ghostfolio's id for the account.
func trades(ctx context.Context, root, account, symbol string) ([]Trade, Session, string, finance.Account, error) {
	p, err := finance.Load(finance.Path(root))
	if err != nil {
		return nil, Session{}, "", finance.Account{}, err
	}
	acct, err := investedAccount(p, account)
	if err != nil {
		return nil, Session{}, "", acct, err
	}
	g, err := SignIn(ctx, core.Env(root))
	if err != nil {
		return nil, g, "", acct, err
	}
	id, err := g.accountOf(ctx, acct)
	if err != nil || id == "" {
		if err == nil {
			err = fmt.Errorf("Ghostfolio has no account for %s yet", acct.Name)
		}
		return nil, g, "", acct, err
	}
	acts, err := g.activities(ctx, id)
	if err != nil {
		return nil, g, id, acct, err
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	out := []Trade{}
	for _, x := range acts {
		prof := x.Profile
		if prof == nil {
			prof = x.Old
		}
		if prof == nil || x.ID == "" || x.AccountID != id || (x.Type != "BUY" && x.Type != "SELL") {
			continue
		}
		sym := strings.ToUpper(strings.TrimSpace(prof.Symbol))
		if symbol != "" && sym != symbol {
			continue
		}
		code := x.Currency
		if code == "" {
			code = prof.Currency
		}
		day := x.Date
		if len(day) > 10 {
			day = day[:10]
		}
		out = append(out, Trade{ID: x.ID, Account: account, Symbol: sym, DataSource: prof.DataSource, Currency: strings.ToUpper(code),
			Shares: float64(x.Quantity), Total: cents(float64(x.Quantity) * float64(x.UnitPrice)), Fee: float64(x.Fee), Date: day, Sold: x.Type == "SELL"})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out, g, id, acct, nil
}

// Trades lists the buys and sales of a holding (symbol) in one of the
// plan's investment or retirement accounts, as Ghostfolio keeps them, the
// newest first, for the card to put one right or delete it.
func Trades(ctx context.Context, root, account, symbol string) ([]Trade, error) {
	out, _, _, _, err := trades(ctx, root, account, symbol)
	return out, err
}

// kept is the trade of this id in the account's list, or why not.
func kept(list []Trade, id string, acct finance.Account) (Trade, error) {
	for _, t := range list {
		if t.ID == id {
			return t, nil
		}
	}
	return Trade{}, fmt.Errorf("that buy or sale is not in %s in Ghostfolio: read again, then try once more", acct.Name)
}

// ChangeTrade puts a buy or a sale right in Ghostfolio: how many shares,
// what was paid (or got) in all, the day, and bought or sold. Its
// account, symbol, and fee stay as Ghostfolio has them; one not in the
// account named is refused. The caller then reads again (ReadInto).
func ChangeTrade(ctx context.Context, root string, t Trade) error {
	day, err := time.ParseInLocation("2006-01-02", t.Date, time.Local)
	switch {
	case !(t.Shares > 0) || math.IsInf(t.Shares, 0):
		return errors.New("how many shares: more than 0")
	case !(t.Total >= 0) || math.IsInf(t.Total, 0):
		return errors.New("what was paid: type it without a minus")
	case err != nil:
		return fmt.Errorf("the day %q is no date", t.Date)
	case day.After(time.Now()):
		return errors.New("the day is still to come: type the day it happened")
	}
	list, g, id, acct, err := trades(ctx, root, t.Account, "")
	if err != nil {
		return err
	}
	was, err := kept(list, t.ID, acct)
	if err != nil {
		return err
	}
	kind := "BUY"
	if t.Sold {
		kind = "SELL"
	}
	activity := map[string]any{
		"id":         was.ID,
		"accountId":  id,
		"currency":   was.Currency,
		"dataSource": was.DataSource,
		"date":       t.Date + "T00:00:00.000Z",
		"fee":        was.Fee,
		"quantity":   t.Shares,
		"symbol":     was.Symbol,
		"type":       kind,
		"unitPrice":  t.Total / t.Shares,
	}
	err = g.Call(ctx, http.MethodPut, "/activities/"+url.PathEscape(was.ID), activity, nil)
	if errors.As(err, new(missing)) {
		err = g.Call(ctx, http.MethodPut, "/order/"+url.PathEscape(was.ID), activity, nil)
	}
	return err
}

// DeleteTrade deletes a buy or a sale from Ghostfolio, only from the
// plan's account named. The caller then reads again (ReadInto).
func DeleteTrade(ctx context.Context, root, account, id string) error {
	list, g, _, acct, err := trades(ctx, root, account, "")
	if err != nil {
		return err
	}
	was, err := kept(list, id, acct)
	if err != nil {
		return err
	}
	err = g.Call(ctx, http.MethodDelete, "/activities/"+url.PathEscape(was.ID), nil, nil)
	if errors.As(err, new(missing)) {
		err = g.Call(ctx, http.MethodDelete, "/order/"+url.PathEscape(was.ID), nil, nil)
	}
	return err
}

// notWordRune is a character that is not part of a name's words.
func notWordRune(r rune) bool {
	return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
}
