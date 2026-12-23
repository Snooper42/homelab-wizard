// Package ghostfolio talks to the homelab's own Ghostfolio, the investment
// tracker, on this machine (127.0.0.1) only, for Finances' Investments:
// reading what each account holds (Read now), looking a ticker up, and
// putting a buy or a sale in. The desktop app and the phone companion
// (homelab serve) both call it, so the native iPhone app can do what the
// card on the computer does. Ghostfolio is AGPL-3.0: this calls its API
// and copies none of its code. It looks prices up by symbol itself; no
// amount or account leaves the homelab, only a ticker typed in.
package ghostfolio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/finance"
)

// Base is Ghostfolio's API on this machine, at its port.
var Base = func(env map[string]string) string {
	port := env["GHOSTFOLIO_PORT"]
	if port == "" {
		port = "3333"
	}
	return "http://127.0.0.1:" + port + "/api/v1"
}

// num is a number Ghostfolio may write as a number or a string (older
// versions quote some); true/false read as 1/0;
// anything else is 0, so one odd row does not stop the rest being read.
type num float64

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	switch s {
	case "", "null", "false":
		*n = 0
		return nil
	case "true":
		*n = 1
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		f = 0
	}
	*n = num(f)
	return nil
}

var (
	errGhostfolioRefused = errors.New("Ghostfolio refused the security token: put the one you sign in with in Settings › GHOSTFOLIO_SECURITY_TOKEN")
	errGhostfolioQuiet   = errors.New("Ghostfolio does not answer on this machine: is it running? (Status)")
	errGhostfolioUnread  = errors.New("Ghostfolio's answer could not be read: is GHOSTFOLIO_PORT Ghostfolio's port?")
)

// missing is an address this Ghostfolio does not have (an older one).
type missing struct{ status string }

func (e missing) Error() string { return "Ghostfolio answered " + e.status }

// Session is a session signed in to Ghostfolio's API.
type Session struct{ base, session string }

// SignIn signs in with the household's security token
// (GHOSTFOLIO_SECURITY_TOKEN), for a session's token.
func SignIn(ctx context.Context, env map[string]string) (Session, error) {
	token := strings.TrimSpace(env["GHOSTFOLIO_SECURITY_TOKEN"])
	if token == "" {
		return Session{}, errors.New("Ghostfolio's security token is not set: put the one you sign in to Ghostfolio with in Settings › GHOSTFOLIO_SECURITY_TOKEN")
	}
	g := Session{base: Base(env)}
	body, _ := json.Marshal(map[string]string{"accessToken": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.base+"/auth/anonymous", bytes.NewReader(body))
	if err != nil {
		return g, errors.New("Ghostfolio's address could not be made from GHOSTFOLIO_PORT")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return g, errGhostfolioQuiet
	}
	var auth struct {
		AuthToken string `json:"authToken"`
	}
	err = json.NewDecoder(res.Body).Decode(&auth)
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return g, errGhostfolioRefused
	case res.StatusCode >= 300:
		return g, fmt.Errorf("Ghostfolio answered %s", res.Status)
	case err != nil || auth.AuthToken == "":
		return g, errGhostfolioUnread
	}
	g.session = auth.AuthToken
	return g, nil
}

// Read GETs one of the API's addresses (path and query) into v.
func (g Session) Read(ctx context.Context, path string, v any) error {
	return g.Call(ctx, http.MethodGet, path, nil, v)
}

// Call sends a request to one of the API's addresses, with body as JSON
// when there is one, and reads its answer into v. What Ghostfolio turns
// down (400) is said in its own words.
func (g Session) Call(ctx context.Context, method, path string, body, v any) error {
	var send io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+path, send)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.session)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return errGhostfolioQuiet
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return errGhostfolioRefused
	case res.StatusCode == http.StatusNotFound:
		return missing{res.Status}
	case res.StatusCode == http.StatusBadRequest:
		var why struct {
			Message json.RawMessage `json:"message"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&why)
		var one string
		var many []string
		if json.Unmarshal(why.Message, &one) == nil && one != "" {
			many = []string{one}
		} else {
			_ = json.Unmarshal(why.Message, &many)
		}
		if len(many) == 0 {
			return fmt.Errorf("Ghostfolio did not take it (%s)", res.Status)
		}
		return fmt.Errorf("Ghostfolio did not take it: %s", strings.Join(many, "; "))
	case res.StatusCode < 200 || res.StatusCode >= 300:
		return fmt.Errorf("Ghostfolio answered %s", res.Status)
	}
	if v == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		return errGhostfolioUnread
	}
	return nil
}

// quote is today's price of a symbol, as Ghostfolio's data provider
// gives it (/symbols since 2.x, /symbol before), in its currency.
func (g Session) quote(ctx context.Context, dataSource, symbol string) (price float64, currency string, ok bool) {
	price, currency, _, ok = g.quoteBack(ctx, dataSource, symbol, 0)
	return price, currency, ok
}

// quoteBack is quote, and the price on each of the days before it that
// Ghostfolio has kept one for, as far back as asked.
func (g Session) quoteBack(ctx context.Context, dataSource, symbol string, days int) (price float64, currency string, back []finance.Point, ok bool) {
	var got struct {
		Currency    string `json:"currency"`
		MarketPrice num    `json:"marketPrice"`
		History     []struct {
			Date  string `json:"date"`
			Value num    `json:"value"`
		} `json:"historicalData"`
	}
	path, ok := symbolPath(dataSource, symbol)
	if !ok {
		return 0, "", nil, false
	}
	if days > 0 {
		path += "?includeHistoricalData=" + strconv.Itoa(days)
	}
	err := g.Read(ctx, "/symbols"+path, &got)
	if errors.As(err, new(missing)) {
		err = g.Read(ctx, "/symbol"+path, &got)
	}
	if err != nil || float64(got.MarketPrice) <= 0 {
		return 0, "", nil, false
	}
	for _, p := range got.History {
		if len(p.Date) >= len(time.DateOnly) {
			back = append(back, finance.Point{Date: p.Date[:len(time.DateOnly)], Amount: float64(p.Value)})
		}
	}
	return float64(got.MarketPrice), strings.ToUpper(strings.TrimSpace(got.Currency)), back, true
}

// symbolPath is "/<dataSource>/<symbol>" for Ghostfolio's addresses of a
// symbol (N57). Escaping keeps a "/", "?" or "#" in either from changing
// the address, but leaves "." and "..", which would step out of it: from
// /admin/gather/<source>/<symbol> to another of Ghostfolio's admin
// addresses, with the homelab's sign-in. Either, or an empty one, is no
// symbol, and ok is false.
func symbolPath(dataSource, symbol string) (string, bool) {
	for _, part := range []string{dataSource, symbol} {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return "/" + url.PathEscape(dataSource) + "/" + url.PathEscape(symbol), true
}
