package monthly

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/backup"
	"github.com/Snooper42/homelab-wizard/internal/health"
	"github.com/Snooper42/homelab-wizard/internal/history"
)

func at(day, hour, minute int) time.Time {
	return time.Date(2026, time.December, day, hour, minute, 0, 0, time.Local)
}

func sources() Sources {
	return Sources{
		Watchdog: health.State{
			Days: map[string]map[string][2]int{
				"Immich":  {"2026-12-09": {90, 96}, "2026-12-10": {16, 16}},
				"Kavita":  {"2026-12-09": {96, 96}},
				"Outside": {"2026-11-20": {1, 1}}, // further back than is read
			},
			Outages: map[string][]health.Outage{
				// Over midnight: an hour of the 8th, half an hour of the 9th.
				"Immich": {{From: at(8, 23, 0), To: at(9, 0, 30)}, {From: at(9, 12, 0), To: at(9, 12, 45)}},
				"Kavita": {{From: at(10, 3, 0)}}, // still down
			},
		},
		Nights: []backup.Night{
			{Date: "2026-12-09", Apps: map[string]string{"immich": "copied", "kavita": "copied", "mealie": "stopped"}},
			{Date: "2026-12-10", Apps: map[string]string{"immich": "copied", "kavita": "failed"}},
		},
		Done: []history.Entry{
			{At: at(9, 4, 0), Kind: "update", App: "immich"},
			{At: at(9, 5, 0), Kind: "update", App: "immich"},
			{At: at(9, 5, 0), Kind: "update"}, // Homelab Wizard itself
			{At: at(9, 6, 0), Kind: "rollback", App: "immich"},
			{At: at(10, 1, 0), Kind: "heal", App: "kavita"},
			{At: at(10, 1, 0), Kind: "settings"},
		},
	}
}

func TestADayIsWrittenDownFromWhatTheOthersKeep(t *testing.T) {
	got := Days(at(10, 4, 0), sources())
	want := []Day{
		{Date: "2026-12-08", Down: map[string]int{"Immich": 60}},
		{Date: "2026-12-09", Checks: 192, Passed: 186, Down: map[string]int{"Immich": 75}, Copied: 2, Updated: []string{"immich"}, Undone: []string{"immich"}},
		{Date: "2026-12-10", Checks: 16, Passed: 16, Down: map[string]int{"Kavita": 60}, Copied: 1, Failed: 1, Healed: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestADayOutOfReachStaysAndOneWithinItIsWrittenAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "days.json")
	if err := Record(path, at(10, 4, 0), sources()); err != nil {
		t.Fatal(err)
	}
	// Three weeks on, the others have forgotten December 9; the 10th's rest is never read.
	later := Sources{Watchdog: health.State{Days: map[string]map[string][2]int{"Immich": {"2026-12-30": {5, 5}}}}}
	if err := Record(path, at(30, 4, 0), later); err != nil {
		t.Fatal(err)
	}
	days := Load(path)
	if len(days) != 4 || days[1].Date != "2026-12-09" || days[1].Checks != 192 || days[3].Date != "2026-12-30" {
		t.Fatalf("days = %+v", days)
	}
	later.Watchdog.Days["Immich"]["2026-12-30"] = [2]int{9, 10}
	if err := Record(path, at(30, 23, 0), later); err != nil {
		t.Fatal(err)
	}
	if days = Load(path); len(days) != 4 || days[3].Checks != 10 || days[3].Passed != 9 {
		t.Errorf("the same day again: %+v", days)
	}
	later.Watchdog.Days["Immich"]["2026-12-30"] = [2]int{2, 2}
	if err := Record(path, at(30, 23, 0), later); err != nil {
		t.Fatal(err)
	}
	if days = Load(path); days[3].Checks != 10 {
		t.Errorf("a day half forgotten lost its record: %+v", days[3])
	}
	// Over a year on, they go.
	if err := Record(path, at(30, 4, 0).AddDate(1, 2, 0), Sources{}); err != nil {
		t.Fatal(err)
	}
	if days = Load(path); len(days) != 0 {
		t.Errorf("kept over a year: %+v", days)
	}
}

func TestADamagedFileStartsAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "days.json")
	if err := os.WriteFile(path, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Load(path) != nil {
		t.Error("read from a damaged file")
	}
	if err := Record(path, at(10, 4, 0), sources()); err != nil || len(Load(path)) != 3 {
		t.Errorf("after a damaged file: %v, %+v", err, Load(path))
	}
}

func TestAMonthAddedUp(t *testing.T) {
	now := at(10, 4, 0)
	days := append([]Day{{Date: "2026-11-30", Checks: 10, Passed: 1, Updated: []string{"mealie"}}}, Days(now, sources())...)
	tests := []backup.RestoreRun{{When: at(1, 9, 0), Passed: true}, {When: at(2, 9, 0)}, {When: at(1, 9, 0).AddDate(0, -1, 0), Passed: true}}
	r := Of("2026-12", days, tests, map[string]float64{"2026-12-01": 365, "2026-12-02": 730, "2026-11-30": 9999}, now)
	want := Report{Month: "2026-12", Days: 3, Of: 10, Checks: 208, Passed: 202.0 / 208,
		Down:   []Down{{Name: "Immich", Minutes: 135, Days: 2}, {Name: "Kavita", Minutes: 60, Days: 1}},
		Nights: 1, NightsFailed: 1, Tests: 1, TestsFailed: 1,
		Updates: 1, Updated: []string{"immich"}, Undone: []string{"immich"}, Healed: 1, Saved: 3}
	if !reflect.DeepEqual(r, want) {
		t.Errorf("got  %+v\nwant %+v", r, want)
	}
	if m := Months(days); !reflect.DeepEqual(m, []string{"2026-12", "2026-11"}) {
		t.Errorf("months = %v", m)
	}
}

func TestAMonthWithNothingOnRecord(t *testing.T) {
	for _, m := range []string{"2026-12", "nonsense", ""} {
		r := Of(m, nil, nil, nil, at(10, 4, 0))
		if r.Days != 0 || r.Passed != 0 || r.Down == nil || r.Updated == nil || r.Undone == nil {
			t.Errorf("%q: %+v", m, r)
		}
	}
	if m := Months([]Day{{Date: "damaged"}}); len(m) != 0 {
		t.Errorf("months = %v", m)
	}
}
