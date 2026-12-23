package receiptread

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)

// printed lays lines out as Vision finds them: what is left of a wide gap,
// and what is right of it, each a piece of its own, the photo held askew.
func printed(slope float64, text string) []Word {
	var ws []Word
	lines := strings.Split(strings.Trim(text, "\n"), "\n")
	h := 1 / float64(len(lines)+1)
	for i, l := range lines {
		for at := 0; at < len(l); {
			if l[at] == ' ' {
				at++
				continue
			}
			end := strings.Index(l[at:], "  ")
			if end < 0 {
				end = len(l) - at
			}
			w := Word{Text: l[at : at+end], X: float64(at) / 50, W: float64(end) / 50, H: h * 0.7, Slope: slope}
			w.Y = (float64(i)+0.5)*h + slope*(w.X+w.W/2)
			ws = append(ws, w)
			at += end
		}
	}
	return ws
}

func TestAReceiptIsReadWhole(t *testing.T) {
	for _, slope := range []float64{0, 0.04, -0.04} {
		r := Parse(printed(slope, `
          CORNER MARKET
       100 Main Street
  12/20/2026 06:12 PM      EXPIRES 03/20/27
GROCERY
267030011 GG MILK        T F      $4.19
284000512 BANANAS          F      $1.77
   3 lb @ $0.59 / lb
HOME
072050044 TOWEL SET      T       $12.00
HEALTH - BEAUTY - COSMETICS
049001206 TOOTHPASTE     T        $5.49
  Circle offer                    $1.00-
                SUBTOTAL         $22.45
T = TAX 7.0000% on $16.49         $1.15
                TOTAL            $23.60
*1004 VISA CHARGE                $23.60
YOU SAVED                         $1.00`), today)
		want := []Item{{"GG MILK", 4.19, "grocery"}, {"BANANAS", 1.77, "grocery"}, {"TOWEL SET", 12, "home"}, {"TOOTHPASTE", 4.49, "health-beauty-cosmetics"}}
		if !r.Read || r.Day != "2026-12-20" || r.Total != 23.60 || r.Tax != 1.15 || !reflect.DeepEqual(r.Items, want) {
			t.Errorf("slope %v: %+v", slope, r)
		}
		if len(r.Top) == 0 || r.Top[0] != "CORNER MARKET" {
			t.Errorf("its top: %q", r.Top)
		}
	}
}

func TestTheTotalIsTheOnePaid(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want float64
	}{
		"before the tip, printed twice": {"Subtotal   46.25\nTax   3.24\nTotal   49.49\nTip\nTotal", 49.49},
		"with the tip":                  {"Total   49.49\nTip   10.00\nTotal   59.49", 59.49},
		"on the line under it":          {"MILK   4.00\nTOTAL\n$1,204.50", 1204.50},
		"none, but charged":             {"COFFEE   4.00\nVISA   4.28", 4.28},
		"what was saved is no total":    {"MILK   4.00\nTOTAL SAVINGS   9.00\nTOTAL ITEMS   12.00\nBALANCE DUE   4.00", 4},
		"a number is no price":          {"TOTAL   555.123.45", 0},
		"nothing said":                  {"Thank you\nCome again", 0},
	} {
		if got := Parse(printed(0, c.text), today).Total; got != c.want {
			t.Errorf("%s: %v, not %v", name, got, c.want)
		}
	}
}

func TestItemsKeepTheirNames(t *testing.T) {
	r := Parse(printed(0, `
GV WHL MLK  007874235186 F      3.62 N
PAPER TOWELS
  2 @ 6.00                     12.00
VITAMIN C  049001206            7.00
CHANGE                          0.00
CASH                           40.00
12345678                        5.00
SUBTOTAL                       22.62`), today)
	want := []Item{{Name: "GV WHL MLK", Amount: 3.62}, {Name: "PAPER TOWELS", Amount: 12}, {Name: "VITAMIN", Amount: 7}}
	if !reflect.DeepEqual(r.Items, want) {
		t.Errorf("%+v", r.Items)
	}
	if r := Parse(printed(0, "MILK   4.00\nEGGS   3.00"), today); r.Items != nil {
		t.Errorf("things with no total under them: %+v", r.Items)
	}
}

func TestTheDayIsOneThatCouldBe(t *testing.T) {
	for text, want := range map[string]string{
		"Exp 01/15/27 Sold 12/21/26": "2026-12-21",
		"Dec 19, 2026 7:45 PM":       "2026-12-19",
		"19 Dec 2026":                "2026-12-19",
		"2026-12-01T10:00":           "2026-12-01",
		"25/11/2026":                 "2026-11-25",
		"02/30/2026":                 "",
		"Since 05/01/1998":           "",
		"tel 555-0123":               "",
	} {
		if got := Parse(printed(0, text), today).Day; got != want {
			t.Errorf("%s: %q, not %q", text, got, want)
		}
	}
}

func TestReadingAFile(t *testing.T) {
	was := Words
	t.Cleanup(func() { Words = was })
	Words = func(context.Context, string) ([]Word, error) { return printed(0, "CAFE\nTotal   4.50"), nil }
	if r, err := Read(context.Background(), "a.jpg"); err != nil || r.Total != 4.5 {
		t.Errorf("%+v %v", r, err)
	}
	if r, err := Read(context.Background(), "a.pdf"); err != nil || r.Read {
		t.Errorf("a PDF: %+v %v", r, err)
	}
	Words = func(context.Context, string) ([]Word, error) { return nil, ErrNoReader }
	if r, err := Read(context.Background(), "a.jpg"); err != nil || r.Read {
		t.Errorf("no reader here: %+v %v", r, err)
	}
	Words = func(context.Context, string) ([]Word, error) { return nil, errors.New("broken") }
	if _, err := Read(context.Background(), "a.jpg"); err == nil {
		t.Error("a failed read said nothing")
	}
}

func TestTesseractsTable(t *testing.T) {
	head := "level\tpage\tblock\tpar\tline\tword\tleft\ttop\twidth\theight\tconf\ttext\n"
	ws := tsvWords(head + "1\t1\t0\t0\t0\t0\t0\t0\t800\t400\t-1\t\n5\t1\t1\t1\t1\t1\t80\t40\t160\t20\t96.1\tTotal\n5\t1\t1\t1\t1\t2\t600\t40\t80\t20\t12\t~~\n5\t1\n")
	if want := []Word{{Text: "Total", X: 0.1, Y: 0.125, W: 0.2, H: 0.05}}; !reflect.DeepEqual(ws, want) {
		t.Errorf("%+v", ws)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := tesseractWords(context.Background(), "a.jpg"); !errors.Is(err, ErrNoReader) {
		t.Errorf("not installed: %v", err)
	}
}
