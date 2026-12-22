package finance

import (
	"reflect"
	"strings"
	"testing"
)

func TestSavedReportsAreKeptOnceAndGoWithTheirAccount(t *testing.T) {
	p := Plan{
		Accounts: []Account{{ID: "chk", Name: "Checking", Kind: Checking}},
		Reports: []SavedReport{
			{Name: " Car ", Stretch: "year", Tag: "car", From: "2026-01-01"},
			{Name: "Trip", Stretch: "dates", From: "2026-06-01", To: "2026-06-14"},
			{Name: "car", Stretch: "before", Account: "chk"},
			{Name: "Old card", Stretch: "month", Account: "gone"},
			{Name: "No days", Stretch: "dates", From: "2026-13-40", To: "2026-06-14"},
			{Name: "Odd", Stretch: "fortnight"},
			{Name: "  ", Stretch: "month"},
			{Name: strings.Repeat("é", 50), Stretch: "all"},
		},
	}
	got, err := Clean(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []SavedReport{
		{Name: "car", Stretch: "before", Account: "chk"},
		{Name: "Trip", Stretch: "dates", From: "2026-06-01", To: "2026-06-14"},
		{Name: strings.Repeat("é", 40), Stretch: "all"},
	}
	if !reflect.DeepEqual(got.Reports, want) {
		t.Errorf("kept %+v\nwant %+v", got.Reports, want)
	}
	again, err := Clean(got)
	if err != nil || !reflect.DeepEqual(again.Reports, want) {
		t.Errorf("a second save changed them: %+v (%v)", again.Reports, err)
	}
}
