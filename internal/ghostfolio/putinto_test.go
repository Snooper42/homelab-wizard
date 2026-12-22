package ghostfolio

import "testing"

// Whatever is done with a sale's money or a dividend, what was put in is only what came from outside: selling at a
// profit adds nothing to it.
func TestPutInto(t *testing.T) {
	act := func(kind string, n, price, fee float64) gfActivity {
		return gfActivity{AccountID: "a", Type: kind, Quantity: num(n), UnitPrice: num(price), Fee: num(fee), Currency: "USD"}
	}
	buy := act("BUY", 10, 100, 0)
	for _, c := range []struct {
		name string
		acts []gfActivity
		cash float64
		want float64 // 1000 went in, whatever came of it
	}{
		{"bought", []gfActivity{buy}, 0, 1000},
		{"sold at a profit, kept as cash", []gfActivity{buy, act("SELL", 10, 140, 0)}, 1400, 1000},
		{"sold at a profit, bought with again", []gfActivity{buy, act("SELL", 10, 140, 0), act("BUY", 14, 100, 0)}, 0, 1000},
		{"sold at a profit, taken out", []gfActivity{buy, act("SELL", 10, 140, 0)}, 0, -400},
		{"a dividend kept as cash", []gfActivity{buy, act("DIVIDEND", 10, 2, 0)}, 20, 1000},
		{"a dividend bought with again", []gfActivity{buy, act("DIVIDEND", 10, 2, 0), act("BUY", 0.2, 100, 0)}, 0, 1000},
		{"fees out of its cash", []gfActivity{act("BUY", 10, 99, 5), act("SELL", 1, 100, 1), act("FEE", 0, 0, 4)}, 100, 1000},
		{"somebody else's", []gfActivity{buy, {AccountID: "b", Type: "BUY", Quantity: 5, UnitPrice: 5, Currency: "EUR"}}, 0, 1000},
	} {
		if got, ok := putInto(c.acts, "a", "USD"); !ok || cents(got+c.cash) != c.want {
			t.Errorf("%s: put in %v (%v), want %v", c.name, got+c.cash, ok, c.want)
		}
	}
	for name, odd := range map[string]gfActivity{"a liability": act("LIABILITY", 1, 1, 0), "another currency": {AccountID: "a", Type: "BUY", Quantity: 1, UnitPrice: 1, Currency: "EUR"}} {
		if _, ok := putInto([]gfActivity{buy, odd}, "a", "USD"); ok {
			t.Errorf("%s was added up", name)
		}
	}
}
