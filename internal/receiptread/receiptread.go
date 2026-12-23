// Package receiptread reads a photo of a receipt: where it was, the day, the
// total, and each thing bought. The words are read on this computer, by the
// Mac's own text recognition (Vision) or by Tesseract where it is installed,
// so a receipt never leaves the house.
package receiptread

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A Word is a piece of text as it was found: where it is on the picture, as
// parts of its width and height from the top left, and how far its line falls
// from left to right.
type Word struct {
	Text  string  `json:"t"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"` // its middle
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Slope float64 `json:"s"`
}

// A Receipt is what a photo of one said. What could not be read is left out:
// an empty box is typed in a moment, a wrong one is believed.
type Receipt struct {
	// Read is whether any words were found.
	Read bool `json:"read"`
	// Top is its first lines, the shop's name among them.
	Top   []string `json:"top,omitempty"`
	Day   string   `json:"day,omitempty"`
	Total float64  `json:"total,omitempty"`
	Tax   float64  `json:"tax,omitempty"`
	Items []Item   `json:"items,omitempty"`
}

// An Item is one thing bought, and the heading it was printed under
// (GROCERY, HOME), on a receipt that has them.
type Item struct {
	Name    string  `json:"name"`
	Amount  float64 `json:"amount"`
	Section string  `json:"section,omitempty"`
}

var (
	// An amount ends its line: 4.99, $1,204.50, 2.00-, 4.99 T.
	price    = regexp.MustCompile(`(-?)\s*[$€£]?\s*(-?)((?:\d{1,3}(?:,\d{3})+|\d{1,6})[.,]\s?\d{2})\s?(-?)\s*(?:[A-Z*]{1,2}\d?)?$`)
	totals   = regexp.MustCompile(`(?i)\b(?:total|balance due|amount due)\b`)
	notTotal = regexp.MustCompile(`(?i)sub\s?-?\s?total|\b(?:saved|savings?|items?|tax|discounts?|coupons?|points|number|tender|before|qty)\b`)
	paidBy   = regexp.MustCompile(`(?i)\b(?:visa|mastercard|master card|amex|american express|discover|debit|credit|charged?|amount|payment|purchase)\b`)
	subtotal = regexp.MustCompile(`(?i)\bsub\s?-?\s?total\b`)
	tax      = regexp.MustCompile(`(?i)\b(?:tax|vat|gst|hst)\b`)
	// Lines in among the things bought that are none of them.
	noItem = regexp.MustCompile(`(?i)\b(?:change|cash|tendered|tend|balance|you saved|savings|regular price|reg price|approval|auth|account|card|visa|mastercard|amex|debit|credit|tip|gratuity|rounding)\b`)
	each   = regexp.MustCompile(`(?i)^\s*(?:qty\s*)?\d+(?:\.\d+)?\s*(?:lbs?|kg|oz|ea)?\.?\s*(?:@|x|at)\s*[$€£]?\s*\d`)
	code   = regexp.MustCompile(`^(?:[A-Z]\s)?\d{4,}\s+|\s+\d{6,}(?:\s+[A-Z]{1,2})?$`)
	marks  = regexp.MustCompile(`(?:\s+[A-Z]{1,2}){1,2}$`) // T, F, N: how it is taxed.
	letter = regexp.MustCompile(`[A-Za-z]`)
	wordy  = regexp.MustCompile(`[A-Za-z]{3}`)

	slashDay = regexp.MustCompile(`\b(\d{1,2})[/\-.](\d{1,2})[/\-.](\d{4}|\d{2})\b`)
	isoDay   = regexp.MustCompile(`\b(20\d{2})[-/](\d{1,2})[-/](\d{1,2})(?:\b|T)`)
	namedDay = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?\s+(\d{1,2})(?:st|nd|rd|th)?,?\s+(20\d{2})\b`)
	dayNamed = regexp.MustCompile(`(?i)\b(\d{1,2})[\s-](jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?[\s,-]+(20\d{2}|\d{2})\b`)
)

// Parse works out a receipt from its words, wherever they lie on the picture.
func Parse(words []Word, today time.Time) Receipt {
	lines := rows(words)
	r := Receipt{Read: len(lines) > 0, Day: day(lines, today)}
	// The things bought come before the first line that adds them up.
	end := len(lines)
	for i, l := range lines {
		if _, ok := amount(l); ok && (subtotal.MatchString(l) || (totals.MatchString(l) && !notTotal.MatchString(l))) {
			end = i
			break
		}
	}
	first := len(lines)
	for i, l := range lines {
		if _, ok := amount(l); ok {
			first = i
			break
		}
	}
	for _, l := range lines[:min(first, 8)] {
		if wordy.MatchString(l) {
			r.Top = append(r.Top, l)
		}
	}
	r.Total = total(lines)
	for _, l := range lines {
		if a, ok := amount(l); ok && tax.MatchString(l) && !totals.MatchString(l) {
			r.Tax += a
		}
	}
	r.Tax = cents(r.Tax)
	if end < len(lines) {
		r.Items = items(lines[first:end], heading(lines[:first]))
	}
	return r
}

// rows puts the words back into printed lines: a photo held a little askew is
// straightened by its own longest lines, then what sits level is one line.
func rows(words []Word) []string {
	var slopes []float64
	for _, w := range words {
		if w.W > 0.12 {
			slopes = append(slopes, w.Slope)
		}
	}
	slope := 0.0
	if len(slopes) > 0 {
		sort.Float64s(slopes)
		slope = slopes[len(slopes)/2]
	}
	ws := make([]Word, 0, len(words))
	for _, w := range words {
		if w.Text = strings.Join(strings.Fields(w.Text), " "); w.Text != "" {
			w.Y -= slope * (w.X + w.W/2)
			ws = append(ws, w)
		}
	}
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].Y < ws[j].Y })
	var out []string
	for i := 0; i < len(ws); {
		// A line is every word whose middle is within half a letter of its first's.
		line, y, j := []Word{ws[i]}, ws[i].Y, i+1
		for ; j < len(ws) && ws[j].Y-y < 0.45*math.Max(ws[i].H, ws[j].H); j++ {
			line = append(line, ws[j])
			y += (ws[j].Y - y) / float64(len(line))
		}
		sort.SliceStable(line, func(a, b int) bool { return line[a].X < line[b].X })
		parts := make([]string, len(line))
		for k, w := range line {
			parts[k] = w.Text
		}
		out = append(out, strings.Join(parts, " "))
		i = j
	}
	return out
}

// amount is the money a line ends with; one marked off (2.00-) is below zero.
func amount(line string) (float64, bool) {
	m := price.FindStringSubmatchIndex(line)
	if m == nil {
		return 0, false
	}
	// Part of something longer is no price: 555.12.34, 10/12.50.
	if at := m[6]; at > 0 && strings.ContainsRune("0123456789./:", rune(line[at-1])) {
		return 0, false
	}
	s := strings.ReplaceAll(line[m[6]:m[7]], " ", "")
	whole, part := s[:len(s)-3], s[len(s)-2:]
	n, err := strconv.ParseFloat(strings.ReplaceAll(whole, ",", "")+"."+part, 64)
	if err != nil {
		return 0, false
	}
	if m[2] < m[3] || m[4] < m[5] || m[8] < m[9] {
		n = -n
	}
	return n, true
}

// total is the most any line calling itself the total says (a card's slip may
// print it again before the tip), or else what was charged.
func total(lines []string) float64 {
	most := func(is func(string) bool) float64 {
		best := 0.0
		for i, l := range lines {
			if !is(l) {
				continue
			}
			a, ok := amount(l)
			// Large print puts the amount on the next line.
			if !ok && i+1 < len(lines) && !letter.MatchString(lines[i+1]) {
				a, ok = amount(lines[i+1])
			}
			if ok && a > best {
				best = a
			}
		}
		return best
	}
	if t := most(func(l string) bool { return totals.MatchString(l) && !notTotal.MatchString(l) }); t > 0 {
		return t
	}
	return most(func(l string) bool { return paidBy.MatchString(l) && !notTotal.MatchString(l) })
}

// items reads the lines between the first price and the total: a name and its
// amount; how many of it (2 @ 1.99) goes with the name above; money off comes
// off the one before.
func items(lines []string, section string) []Item {
	var out []Item
	waiting := ""
	for _, l := range lines {
		a, ok := amount(l)
		if !ok {
			if s := heading([]string{l}); s != "" {
				section, waiting = s, ""
			} else if waiting = name(l); each.MatchString(l) {
				waiting = ""
			}
			continue
		}
		if tax.MatchString(l) || noItem.MatchString(l) {
			// "CARD GAME 12.99" is lost here; what's left then doesn't add up, and no split is offered.
			waiting = ""
			continue
		}
		loc := price.FindStringIndex(l)
		n := name(l[:loc[0]])
		if each.MatchString(l) || !letter.MatchString(n) {
			n = waiting
			if n == "" && each.MatchString(l) {
				continue // The line above had its own amount: this only says how it came to that.
			}
		}
		waiting = ""
		if a < 0 {
			if len(out) > 0 {
				out[len(out)-1].Amount = cents(out[len(out)-1].Amount + a)
			}
			continue
		}
		if n == "" || a == 0 {
			continue
		}
		out = append(out, Item{Name: n, Amount: a, Section: section})
	}
	return out
}

// name is an item without its number, or the letters after it that say how
// it is taxed.
func name(s string) string {
	s = strings.TrimSpace(s)
	for code.MatchString(s) {
		s = strings.TrimSpace(code.ReplaceAllString(s, ""))
	}
	if short := marks.ReplaceAllString(s, ""); wordy.MatchString(short) {
		s = short
	}
	return strings.Trim(s, " -*.:$")
}

// headings are the ones shops print above their things.
var headings = map[string]bool{}

func init() {
	for _, h := range strings.Split("grocery groceries produce dairy deli bakery meat seafood frozen beverages snacks home kitchen household cleaning apparel clothing accessories shoes electronics entertainment toys sports pets pet pharmacy health beauty cosmetics health-beauty-cosmetics baby stationery stationery/office office automotive garden seasonal hardware", " ") {
		headings[h] = true
	}
}

func heading(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if h := strings.ToLower(strings.Trim(strings.ReplaceAll(lines[i], " - ", "-"), " -*:")); headings[h] {
			return h
		}
	}
	return ""
}

// day is the first day printed that could be when it was bought: within the
// last two years, never one to come (a coupon's end).
func day(lines []string, today time.Time) string {
	for _, l := range lines {
		for _, d := range days(l) {
			if !d.After(today) && d.After(today.AddDate(-2, 0, 0)) {
				return d.Format("2006-01-02")
			}
		}
	}
	return ""
}

func days(l string) []time.Time {
	var out []time.Time
	add := func(y, m, d int) {
		if y < 100 {
			y += 2000
		}
		if t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC); m >= 1 && m <= 12 && t.Day() == d {
			out = append(out, t)
		}
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	month := func(s string) int {
		return strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(s))/3 + 1
	}
	for _, m := range isoDay.FindAllStringSubmatch(l, -1) {
		add(n(m[1]), n(m[2]), n(m[3]))
	}
	for _, m := range slashDay.FindAllStringSubmatch(l, -1) {
		if a, b := n(m[1]), n(m[2]); a > 12 {
			add(n(m[3]), b, a)
		} else {
			add(n(m[3]), a, b)
		}
	}
	for _, m := range namedDay.FindAllStringSubmatch(l, -1) {
		add(n(m[3]), month(m[1]), n(m[2]))
	}
	for _, m := range dayNamed.FindAllStringSubmatch(l, -1) {
		add(n(m[3]), month(m[2]), n(m[1]))
	}
	return out
}

func cents(n float64) float64 { return math.Round(n*100) / 100 }
