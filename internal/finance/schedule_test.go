package finance

import (
	"strings"
	"testing"
)

func TestSchedule(t *testing.T) {
	cases := []struct {
		s    Schedule
		from string
		to   string
		want string
	}{
		{Schedule{Every: Monthly, Start: "2026-01-31"}, "2026-01-15", "2026-04-30", "2026-01-31 2026-02-28 2026-03-31 2026-04-30"},
		{Schedule{Every: TwiceMonth, Start: "2026-01-01", Day2: 15}, "2026-02-10", "2026-03-20", "2026-02-15 2026-03-01 2026-03-15"},
		{Schedule{Every: TwiceMonth, Start: "2026-01-30", Day2: 31}, "2026-02-01", "2026-03-31", "2026-02-28 2026-03-30 2026-03-31"},
		{Schedule{Every: Quarterly, Start: "2025-01-10"}, "2026-01-01", "2026-12-31", "2026-01-10 2026-04-10 2026-07-10 2026-10-10"},
		{Schedule{Every: Yearly, Start: "2024-03-03"}, "2026-01-01", "2027-12-31", "2026-03-03 2027-03-03"},
		{Schedule{Every: TwoMonths, Start: "2025-12-31"}, "2026-01-01", "2026-07-01", "2026-02-28 2026-04-30 2026-06-30"},
		{Schedule{Every: FourMonths, Start: "2025-01-10"}, "2026-01-01", "2026-12-31", "2026-01-10 2026-05-10 2026-09-10"},
		{Schedule{Every: HalfYearly, Start: "2025-08-15"}, "2026-01-01", "2027-03-01", "2026-02-15 2026-08-15 2027-02-15"},
		{Schedule{Every: TwoYears, Start: "2024-02-29"}, "2025-01-01", "2028-12-31", "2026-02-28 2028-02-29"},
		{Schedule{Every: Once, Start: "2026-05-01"}, "2026-01-01", "2026-12-31", "2026-05-01"},
		{Schedule{Every: Once, Start: "2025-05-01"}, "2026-01-01", "2026-12-31", ""},
		{Schedule{Every: Weekly, Start: "2026-10-31"}, "2026-11-03", "2026-11-21", "2026-11-07 2026-11-14 2026-11-21"},
		{Schedule{Every: Biweekly, Start: "2026-11-06"}, "2026-10-01", "2026-12-05", "2026-11-06 2026-11-20 2026-12-04"},
		{Schedule{Every: Biweekly, Start: "2026-01-02"}, "2026-11-01", "2026-11-30", "2026-11-06 2026-11-20"},
		{Schedule{Every: Monthly, Start: "bad"}, "2026-01-01", "2026-12-31", ""},
		// A lease from Jan 2024 to Jan 2027: its last payment on Until's day, none after.
		{Schedule{Every: Monthly, Start: "2024-01-15", Until: "2027-01-15"}, "2026-12-01", "2027-03-31", "2026-12-15 2027-01-15"},
		{Schedule{Every: Weekly, Start: "2026-11-02", Until: "2026-11-20"}, "2026-11-01", "2026-12-31", "2026-11-02 2026-11-09 2026-11-16"},
		{Schedule{Every: TwiceMonth, Start: "2026-01-01", Day2: 15, Until: "2026-02-10"}, "2026-01-01", "2026-03-31", "2026-01-01 2026-01-15 2026-02-01"},
		// An end that is no day is no end.
		{Schedule{Every: Yearly, Start: "2024-03-03", Until: "soon"}, "2026-01-01", "2027-12-31", "2026-03-03 2027-03-03"},
	}
	for _, c := range cases {
		var got []string
		for _, d := range c.s.Dates(date(c.from), date(c.to)) {
			got = append(got, dateOf(d))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%+v from %s: %v, want %s", c.s, c.from, got, c.want)
		}
	}
}

func TestHoliday(t *testing.T) {
	for d, want := range map[string]string{
		"2026-11-26": "Thanksgiving", "2026-05-25": "Memorial Day", "2026-09-07": "Labor Day", "2026-01-19": "Martin Luther King Jr. Day",
		"2026-02-16": "Presidents' Day", "2026-10-12": "Columbus Day", "2026-06-19": "Juneteenth", "2026-12-25": "Christmas",
		"2027-07-05": "Independence Day", // the 4th is a Sunday
		"2026-07-03": "",                 // the 4th is a Saturday: not moved
		"2026-11-11": "Veterans Day", "2027-01-01": "New Year's Day", "2026-11-19": "",
	} {
		if got := Holiday(date(d)); got != want {
			t.Errorf("%s: %q, want %q", d, got, want)
		}
	}
	if d, why := BankDay(date("2026-11-27")); dateOf(d) != "2026-11-27" || why != "" {
		t.Errorf("a Friday after Thanksgiving: %s %q", dateOf(d), why)
	}
}

func TestUKHolidays(t *testing.T) {
	for d, want := range map[string]string{
		"2026-04-03": "Good Friday", "2026-04-06": "Easter Monday", "2026-05-04": "Early May bank holiday", "2026-05-25": "Spring bank holiday",
		"2026-08-31": "Summer bank holiday", "2026-12-25": "Christmas", "2026-12-28": "Boxing Day", // the 26th is a Saturday
		"2027-03-26": "Good Friday", "2027-12-27": "Christmas", "2027-12-28": "Boxing Day", // both on a weekend
		"2028-01-03": "New Year's Day", // the 1st is a Saturday
		"2026-11-26": "",               // Thanksgiving is not one
	} {
		if got := HolidayIn(date(d), UK); got != want {
			t.Errorf("%s: %q, want %q", d, got, want)
		}
	}
	if got := HolidayIn(date("2026-12-25"), Weekends); got != "" {
		t.Errorf("weekends only: %q", got)
	}
	// A UK payday on Boxing Day's Monday comes the Thursday before (Friday is Christmas).
	if d, why := BankDayIn(date("2026-12-28"), UK); dateOf(d) != "2026-12-24" || why != "Boxing Day, the weekend and Christmas" {
		t.Errorf("moved to %s for %q", dateOf(d), why)
	}
	// With weekends only, Thanksgiving pays on the day.
	p := household()
	p.Holidays = Weekends
	for _, per := range Project(p, date("2026-10-30"), 4).Periods {
		if per.Pay != nil && per.Pay.Date == "2026-11-25" {
			t.Fatal("moved for Thanksgiving with weekends only")
		}
	}
}
