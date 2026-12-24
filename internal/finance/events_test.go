package finance

import (
	"strings"
	"testing"
)

func TestLifeEventsAreKeptInOrder(t *testing.T) {
	p, err := Clean(Plan{Events: []LifeEvent{
		{Kind: "retire", Name: "Retire", On: "2055-06"},
		{Kind: "home", Name: " A home ", On: "2030-03", Amount: 400000, Down: 80000, Rate: 6.5, Monthly: 1500},
		{Kind: "cost", Name: "A boat", On: "2032-01", Amount: 9000, Down: 5, Rate: 3, Sell: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Events) != 3 || p.Events[0].Name != "A home" || p.Events[2].Kind != "retire" {
		t.Fatalf("kept %+v", p.Events)
	}
	if e := p.Events[1]; e.Down != 0 || e.Rate != 0 || e.Sell {
		t.Errorf("a cost keeps a home's loan: %+v", e)
	}
	for _, e := range p.Events {
		if e.ID == "" {
			t.Errorf("%s has no ID", e.Name)
		}
	}
}

func TestALifeEventThatCannotBeIsRefused(t *testing.T) {
	ok := LifeEvent{Kind: "cost", Name: "A boat", On: "2032-01", Amount: 9000}
	for want, change := range map[string]func(*LifeEvent){
		"no name":        func(e *LifeEvent) { e.Name = " " },
		"kind":           func(e *LifeEvent) { e.Kind = "party" },
		"its month":      func(e *LifeEvent) { e.On = "2032" },
		"below nothing":  func(e *LifeEvent) { e.Amount = -1 },
		"no amount":      func(e *LifeEvent) { e.Amount = 0 },
		"years":          func(e *LifeEvent) { e.Years = 61 },
		"more down":      func(e *LifeEvent) { e.Kind, e.Down = "home", 9001 },
		"a rate from":    func(e *LifeEvent) { e.Kind, e.Rate = "home", 31 },
		"one retirement": func(e *LifeEvent) { e.Kind = "retire" },
	} {
		e := ok
		change(&e)
		list := []LifeEvent{e}
		if want == "one retirement" {
			list = append(list, e)
		}
		if _, err := Clean(Plan{Events: list}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%+v: %v, want %q", e, err, want)
		}
	}
}
