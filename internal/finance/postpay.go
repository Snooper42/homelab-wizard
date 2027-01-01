package finance

import (
	"math"
	"slices"
	"strings"
)

// PostPay is checking once so many paychecks are in, added up as a
// household does on paper: what is there now, the paychecks, less the bills
// due by the last of them, less what every card owes today. Only what was
// typed in, synced or is on the calendar: nothing guessed about spending to
// come. So it goes down as a card's balance goes up, by the same amount.
type PostPay struct {
	// Date is the last paycheck's payday.
	Date string `json:"date"`
	// Checks is how many paychecks are in it, two people's on one day counted once.
	Checks int       `json:"checks"`
	Now    float64   `json:"now"` // checking today
	Pay    []PayPart `json:"pay"`
	Other  []PayPart `json:"other"` // other money into checking
	Bills  []PayPart `json:"bills"`
	Saved  []PayPart `json:"saved"` // into savings, an investment, or retirement
	Cards  []PayPart `json:"cards"` // every card, one owing nothing too
	Left   float64   `json:"left"`
	// Savings are the savings accounts today and on Date; nil without one.
	Savings *PayKept `json:"savings,omitempty"`
}

// PayPart is a line's part: "Mortgage", twice, $3,690 in all.
type PayPart struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Times  int     `json:"times"`
	Amount float64 `json:"amount"`
}

// PayKept is the savings accounts today, and then.
type PayKept struct {
	Now  float64 `json:"now"`
	Then float64 `json:"then"`
}

func partsSum(list []PayPart) float64 {
	t := 0.0
	for _, x := range list {
		t += x.Amount
	}
	return cents(t)
}

func addPart(list []PayPart, id, name string, amount float64) []PayPart {
	if amount < 0.005 {
		return list
	}
	if i := slices.IndexFunc(list, func(x PayPart) bool { return x.ID == id }); i >= 0 {
		list[i].Times++
		list[i].Amount = cents(list[i].Amount + amount)
		return list
	}
	return append(list, PayPart{ID: id, Name: name, Times: 1, Amount: cents(amount)})
}

// postPays is the sum after one paycheck, after two, and so on; none
// without a checking account or a paycheck ahead.
func postPays(v View) []PostPay {
	if v.Checking == "" || len(v.Periods) == 0 {
		return nil
	}
	payments := map[string]*Payment{}
	for i := range v.Plan.Payments {
		payments[v.Plan.Payments[i].ID] = &v.Plan.Payments[i]
	}
	people := map[string]string{}
	for _, p := range v.Plan.People {
		people[p.ID] = p.Name
	}
	savings, cards := map[string]bool{}, []PayPart{}
	kept := 0.0
	for _, a := range v.Plan.Accounts {
		switch a.Kind {
		case Savings:
			savings[a.ID] = true
			kept += v.Start[a.ID]
		case Card:
			cards = append(cards, PayPart{ID: a.ID, Name: a.Name, Times: 1, Amount: cents(math.Max(0, v.Start[a.ID]))})
		}
	}
	byAmount := func(list []PayPart) []PayPart {
		list = slices.Clone(list)
		slices.SortStableFunc(list, func(a, b PayPart) int {
			if a.Amount > b.Amount {
				return -1
			}
			if a.Amount < b.Amount {
				return 1
			}
			return 0
		})
		if list == nil {
			list = []PayPart{}
		}
		return list
	}

	var out []PostPay
	for _, last := range v.Periods {
		if last.Pay == nil {
			continue
		}
		r := PostPay{Date: last.Pay.Date, Now: v.Periods[0].Carried, Pay: []PayPart{}}
		var other, bills, saved []PayPart
		into := 0.0
		for _, per := range v.Periods {
			if per.Start > last.Start {
				break
			}
			if per.Pay != nil {
				r.Checks++
				names := make([]string, len(per.Pay.People))
				for i, id := range per.Pay.People {
					if names[i] = people[id]; names[i] == "" {
						names[i] = id
					}
				}
				r.Pay = addPart(r.Pay, strings.Join(per.Pay.People, "+"), strings.Join(names, " and ")+"'s paycheck", per.Pay.Amount)
			}
			for _, row := range per.Rows {
				if row.Outside || row.Date > r.Date {
					continue
				}
				x, name := payments[row.Payment], row.Payment
				// A card's payment is its card's line: what it owes now, once.
				if x != nil && x.Card != "" || strings.HasPrefix(row.Payment, CardID("")) {
					continue
				}
				if x != nil {
					if x.Name != "" {
						name = x.Name
					}
					if savings[x.To] {
						into += row.Amount
					}
				}
				switch {
				case row.Into:
					other = addPart(other, row.Payment, name, row.Amount)
				case row.Saved:
					saved = addPart(saved, row.Payment, name, row.Amount)
				default:
					bills = addPart(bills, row.Payment, name, row.Amount)
				}
			}
		}
		r.Other, r.Bills, r.Saved, r.Cards = byAmount(other), byAmount(bills), byAmount(saved), byAmount(cards)
		r.Left = cents(r.Now + partsSum(r.Pay) + partsSum(r.Other) - partsSum(r.Bills) - partsSum(r.Saved) - partsSum(r.Cards))
		if len(savings) > 0 {
			r.Savings = &PayKept{Now: cents(kept), Then: cents(kept + into)}
		}
		out = append(out, r)
	}
	return out
}
