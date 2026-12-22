package banksync

import (
	"regexp"
	"sort"
	"strings"
)

// The payee a person would write for a bank's wording, as the screen makes
// it (web/src/finances/payees.ts): a transaction brought in overnight and
// one brought in by hand read alike. testdata/payees.json holds both to the
// same answers: payee_test.go checks this side, app/preview/bankfiles.mjs
// the screen's.

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	processors = words("sq tst sp pp py paypal in ggl google gglpay clover toast zettle izettle pmt chk lsp cke wwp wl")
	suffixes   = words("llc inc corp corporation ltd pllc llp")
	states     = words("al ak az ar ca co ct de dc fl ga hi id il in ia ks ky la me md ma mi mn ms mo mt ne nv nh nj nm ny nc nd oh ok or pa ri sc sd tn tx ut vt va wa wv wi wy pr")

	leading    = regexp.MustCompile(`(?i)^(?:(?:pos|debit|credit|purchase|checkcard|check card|card|visa|mc|ach|recurring|electronic|point of sale|preauthorized|preauth|bill pay|web|online|aplpay)\b[\s#:*-]*)+`)
	achID      = regexp.MustCompile(`(?i)\b(?:PPD|CCD|WEB|TEL|CTX|IAT|ARC|BOC|POP|RCK|CIE)\s*ID\s*:?\s*\S*`)
	achTail    = regexp.MustCompile(`(?i)(?:\s+(?:PPD|CCD|WEB|TEL))+$`)
	townColumn = regexp.MustCompile(`^(?:[A-Za-z][A-Za-z .'/-]*|\d{3}[-. ]\d{3}[-. ]\d{4})$`)
	unglue     = regexp.MustCompile(`^(.*[A-Za-z].*\d)[A-Z][A-Z .'-]{1,12}$`)
	glued      = regexp.MustCompile(`^(.*[A-Za-z].*\d)([A-Z][A-Z .'-]{1,12}) ([A-Z]{2})$`)
	site       = regexp.MustCompile(`(?i)\.(?:com|net|org|co|io|tv|us)\b`)
	columns    = regexp.MustCompile(`\s{2,}`)
	lastWord   = regexp.MustCompile(`^(.+)\s(\S+)$`)
	webLine    = regexp.MustCompile(`^(.+) (\S+) (\S+)$`)
	letter     = regexp.MustCompile(`[A-Za-z]`)
	zelle      = regexp.MustCompile(`(?i)^zelle\s+(?:payment\s+|transfer\s+)?(from|to)\s+(.+?)(?:\s+[A-Za-z]*\d[A-Za-z0-9]{5,})?$`)
	cardPaid   = regexp.MustCompile(`(?i)^payment to (.+?) card ending in (\d{4})\b`)
	reference  = regexp.MustCompile(`^[A-Za-z0-9]{8,}$`)
	digit      = regexp.MustCompile(`\d`)
	star       = regexp.MustCompile(`^([A-Za-z. ]{1,12}?)\s*\*\s*(.+)$`)
	starTail   = regexp.MustCompile(`\s*\*\s*\S*$`)
	storeToken = regexp.MustCompile(`^[A-Za-z]{0,2}\d{3,}[A-Za-z0-9]*$`)
	tailMarks  = regexp.MustCompile(`[\s,.;:-]+$`)
	initials   = regexp.MustCompile(`(^|[\s(&/-])[a-z]`)
	possessive = regexp.MustCompile(`'S\b`)
	notWord    = regexp.MustCompile(`[^a-z0-9]+`)

	noise = []struct {
		re *regexp.Regexp
		to string
	}{
		{regexp.MustCompile(`(?i)\bwww\.`), ""},
		{regexp.MustCompile(`(?i)\.(?:com|net|org|co|io|tv|us)\b(?:/\S*)?`), ""},
		{regexp.MustCompile(`\b\d{1,2}/\d{1,2}(?:/\d{2,4})?\b`), " "},
		{regexp.MustCompile(`\b\d{3}[-. ]\d{3}[-. ]\d{4}\b`), " "},
		{regexp.MustCompile(`(?i)\b(?:x{2,}|\*{2,})\d+\b`), " "},
		{regexp.MustCompile(`(?i)\bstore\s*#?\s*\d+\b`), " "},
		{regexp.MustCompile(`#\s*\d+`), " "},
	}
)

// chains are the wordings a chain or a biller goes by, and its name.
var chains = func() [][2]string {
	list := [][2]string{
		{"amzn mktp", "Amazon"},
		{"amzn mktplace", "Amazon"},
		{"amazon mktplace", "Amazon"},
		{"amazon mktpl", "Amazon"},
		{"amazon mktp", "Amazon"},
		{"amzn", "Amazon"},
		{"amazon com", "Amazon"},
		{"amazon prime", "Amazon Prime"},
		{"prime video", "Prime Video"},
		{"wm supercenter", "Walmart"},
		{"wal mart", "Walmart"},
		{"walmart supercenter", "Walmart"},
		{"walmart", "Walmart"},
		{"tgt", "Target"},
		{"target t", "Target"},
		{"target", "Target"},
		{"costco whse", "Costco"},
		{"costco gas", "Costco"},
		{"costco", "Costco"},
		{"shell oil", "Shell"},
		{"shell service", "Shell"},
		{"exxonmobil", "Exxon"},
		{"exxon mobil", "Exxon"},
		{"chevron", "Chevron"},
		{"mcdonald s", "McDonald's"},
		{"mcdonalds", "McDonald's"},
		{"starbucks", "Starbucks"},
		{"uber eats", "Uber Eats"},
		{"uber trip", "Uber"},
		{"uber", "Uber"},
		{"lyft ride", "Lyft"},
		{"lyft", "Lyft"},
		{"dd doordash", "DoorDash"},
		{"doordash", "DoorDash"},
		{"cvs pharmacy", "CVS"},
		{"cvs", "CVS"},
		{"walgreens", "Walgreens"},
		{"apple com bill", "Apple"},
		{"itunes com", "Apple"},
		{"kroger fuel", "Kroger"},
		{"kroger", "Kroger"},
		{"youtubepremium", "YouTube Premium"},
		{"youtube premium", "YouTube Premium"},
		{"youtube", "YouTube"},
		{"apple", "Apple"},
		{"netflix", "Netflix"},
		{"spotify usa", "Spotify"},
		{"spotify", "Spotify"},
		{"hulu", "Hulu"},
		{"disney plus", "Disney+"},
		{"instacart", "Instacart"},
		{"chipotle", "Chipotle"},
		{"comcast xfinity", "Xfinity"},
		{"comcast cable", "Xfinity"},
		{"xfinity", "Xfinity"},
		{"apple gs savings", "Apple Savings"},
		{"apple savings", "Apple Savings"},
		{"verizon wireless", "Verizon"},
		{"fpl", "FPL"},
		{"florida power light", "FPL"},
		{"duke energy", "Duke Energy"},
		{"american express", "American Express"},
		{"amex epayment", "American Express"},
		{"applecard gsbank", "Apple Card"},
		{"applecard", "Apple Card"},
		{"apple card", "Apple Card"},
		{"apple cash", "Apple Cash"},
		{"fid bkg svc", "Fidelity"},
		{"fidelity investments", "Fidelity"},
		{"royal caribbean", "Royal Caribbean"},
		{"amazon markeplace", "Amazon"},
		{"amazon marketplace", "Amazon"},
		{"anthropic claude", "Claude"},
		{"steam purchase", "Steam"},
		{"steamgames", "Steam"},
		{"steam games", "Steam"},
		{"steampowered", "Steam"},
		{"steam store", "Steam"},
		{"playstation network", "PlayStation"},
		{"sony playstation", "PlayStation"},
		{"playstation", "PlayStation"},
		{"playstation plus", "PlayStation Plus"},
		{"xbox", "Xbox"},
		{"xbox game pass", "Xbox Game Pass"},
		{"nintendo", "Nintendo"},
		{"nintendo switch", "Nintendo Switch"},
		{"epic games", "Epic Games"},
		{"gamestop", "GameStop"},
		{"roblox", "Roblox"},
		{"mazda financial", "Mazda"},
		{"toyota financial", "Toyota"},
		{"toyota motor credit", "Toyota"},
		{"lexus financial", "Lexus"},
		{"honda financial", "Honda"},
		{"american honda finance", "Honda"},
		{"ford credit", "Ford"},
		{"ford motor credit", "Ford"},
		{"nissan motor acceptance", "Nissan"},
		{"nissan infiniti", "Nissan"},
		{"hyundai motor finance", "Hyundai"},
		{"hyundai capital", "Hyundai"},
		{"kia motors finance", "Kia"},
		{"kia finance", "Kia"},
		{"bmw financial", "BMW"},
		{"subaru motors finance", "Subaru"},
		{"vw credit", "Volkswagen"},
		{"volkswagen credit", "Volkswagen"},
		{"lowes", "Lowe's"},
		{"lowe s", "Lowe's"},
		{"the home depot", "The Home Depot"},
		{"home depot", "The Home Depot"},
		{"trader joe s", "Trader Joe's"},
		{"whole foods", "Whole Foods"},
		{"apple music", "Apple Music"},
		{"apple one", "Apple One"},
		{"apple tv", "Apple TV"},
		{"apple fitness", "Apple Fitness+"},
		{"apple news", "Apple News+"},
		{"apple arcade", "Apple Arcade"},
		{"walmart member", "Walmart+"},
		{"walmart membership", "Walmart+"},
		{"royal carib", "Royal Caribbean"},
		{"royalcaribbean", "Royal Caribbean"},
		{"rcl cruises", "Royal Caribbean"},
		{"rccl", "Royal Caribbean"},
		{"celebrity cruises", "Celebrity Cruises"},
		{"celebrity cruise", "Celebrity Cruises"},
		{"carnival cruise", "Carnival Cruise Line"},
		{"norwegian cruise", "Norwegian Cruise Line"},
		{"msc cruises", "MSC Cruises"},
		{"lego", "LEGO"},
		{"sams club", "Sam's Club"},
		{"sam s club", "Sam's Club"},
		{"samsclub", "Sam's Club"},
		{"walmart plus", "Walmart+"},
		{"h e b", "H-E-B"},
		{"winn dixie", "Winn-Dixie"},
		{"wegmans", "Wegmans"},
		{"food lion", "Food Lion"},
		{"sprouts farmers", "Sprouts"},
		{"meijer", "Meijer"},
		{"bjs wholesale", "BJ's Wholesale"},
		{"bj s wholesale", "BJ's Wholesale"},
		{"albertsons", "Albertsons"},
		{"stop shop", "Stop & Shop"},
		{"publix super", "Publix"},
		{"aldi", "ALDI"},
		{"wholefds", "Whole Foods"},
		{"trader joes", "Trader Joe's"},
		{"7 eleven", "7-Eleven"},
		{"wawa", "Wawa"},
		{"sheetz", "Sheetz"},
		{"circle k", "Circle K"},
		{"racetrac", "RaceTrac"},
		{"sunoco", "Sunoco"},
		{"citgo", "Citgo"},
		{"texaco", "Texaco"},
		{"speedway", "Speedway"},
		{"marathon petro", "Marathon Petroleum"},
		{"mobil", "Mobil"},
		{"chick fil a", "Chick-fil-A"},
		{"dunkin", "Dunkin'"},
		{"wendys", "Wendy's"},
		{"wendy s", "Wendy's"},
		{"burger king", "Burger King"},
		{"taco bell", "Taco Bell"},
		{"popeyes", "Popeyes"},
		{"little caesars", "Little Caesars"},
		{"papa johns", "Papa Johns"},
		{"papa john s", "Papa Johns"},
		{"dominos", "Domino's"},
		{"domino s", "Domino's"},
		{"pizza hut", "Pizza Hut"},
		{"five guys", "Five Guys"},
		{"raising canes", "Raising Cane's"},
		{"raising cane s", "Raising Cane's"},
		{"zaxbys", "Zaxby's"},
		{"zaxby s", "Zaxby's"},
		{"shake shack", "Shake Shack"},
		{"whataburger", "Whataburger"},
		{"culvers", "Culver's"},
		{"culver s", "Culver's"},
		{"in n out", "In-N-Out"},
		{"sonic drive", "Sonic Drive-In"},
		{"arbys", "Arby's"},
		{"arby s", "Arby's"},
		{"jersey mikes", "Jersey Mike's"},
		{"jersey mike s", "Jersey Mike's"},
		{"jimmy johns", "Jimmy John's"},
		{"jimmy john s", "Jimmy John's"},
		{"panera", "Panera Bread"},
		{"olive garden", "Olive Garden"},
		{"texas roadhouse", "Texas Roadhouse"},
		{"cracker barrel", "Cracker Barrel"},
		{"ihop", "IHOP"},
		{"dennys", "Denny's"},
		{"denny s", "Denny's"},
		{"applebees", "Applebee's"},
		{"applebee s", "Applebee's"},
		{"chilis grill", "Chili's"},
		{"chili s", "Chili's"},
		{"buffalo wild wings", "Buffalo Wild Wings"},
		{"outback steak", "Outback Steakhouse"},
		{"cheesecake factory", "Cheesecake Factory"},
		{"the cheesecake factory", "Cheesecake Factory"},
		{"crumbl", "Crumbl"},
		{"t j maxx", "T.J. Maxx"},
		{"tj maxx", "T.J. Maxx"},
		{"tjmaxx", "T.J. Maxx"},
		{"marshalls", "Marshalls"},
		{"homegoods", "HomeGoods"},
		{"ross store", "Ross"},
		{"ross stores", "Ross"},
		{"burlington stores", "Burlington"},
		{"burlington coat", "Burlington"},
		{"victoria s secret", "Victoria's Secret"},
		{"victorias secret", "Victoria's Secret"},
		{"bath body works", "Bath & Body Works"},
		{"bath and body works", "Bath & Body Works"},
		{"ulta", "Ulta Beauty"},
		{"dicks sporting", "Dick's Sporting Goods"},
		{"dick s sporting", "Dick's Sporting Goods"},
		{"academy sports", "Academy Sports"},
		{"hobby lobby", "Hobby Lobby"},
		{"michaels stores", "Michaels"},
		{"michaels stor", "Michaels"},
		{"office depot", "Office Depot"},
		{"officemax", "Office Depot"},
		{"five below", "Five Below"},
		{"family dollar", "Family Dollar"},
		{"dollar general", "Dollar General"},
		{"dollar tree", "Dollar Tree"},
		{"ace hardware", "Ace Hardware"},
		{"harbor freight", "Harbor Freight"},
		{"tractor supply", "Tractor Supply"},
		{"bestbuy", "Best Buy"},
		{"best buy", "Best Buy"},
		{"autozone", "AutoZone"},
		{"o reilly", "O'Reilly Auto Parts"},
		{"oreilly auto", "O'Reilly Auto Parts"},
		{"advance auto", "Advance Auto Parts"},
		{"napa auto", "NAPA Auto Parts"},
		{"jiffy lube", "Jiffy Lube"},
		{"sunpass", "SunPass"},
		{"e zpass", "E-ZPass"},
		{"ezpass", "E-ZPass"},
		{"enterprise rent", "Enterprise Rent-A-Car"},
		{"hertz", "Hertz"},
		{"avis rent", "Avis"},
		{"budget rent", "Budget Rent a Car"},
		{"u haul", "U-Haul"},
		{"uhaul", "U-Haul"},
		{"spirit airl", "Spirit Airlines"},
		{"spirit airlines", "Spirit Airlines"},
		{"allegiant", "Allegiant Air"},
		{"alaska air", "Alaska Airlines"},
		{"universal orlando", "Universal Orlando"},
		{"holiday inn", "Holiday Inn"},
		{"the ups store", "UPS"},
		{"ups store", "UPS"},
		{"fedex", "FedEx"},
		{"usps", "USPS"},
		{"the lego store", "LEGO"},
		{"youtube tv", "YouTube TV"},
		{"google youtube tv", "YouTube TV"},
		{"youtube music", "YouTube Music"},
		{"wsj", "Wall Street Journal"},
		{"d j wsj", "Wall Street Journal"},
		{"espn plus", "ESPN+"},
		{"discovery plus", "Discovery+"},
		{"crunch fitness", "Crunch Fitness"},
		{"la fitness", "LA Fitness"},
		{"planet fit", "Planet Fitness"},
		{"planet fitness", "Planet Fitness"},
	}
	sort.SliceStable(list, func(i, j int) bool { return len(list[i][0]) > len(list[j][0]) })
	return list
}()

func chainOf(f string) string {
	for _, c := range chains {
		if f == c[0] || strings.HasPrefix(f, c[0]+" ") {
			return c[1]
		}
	}
	return ""
}

func one(s string) string { return strings.Join(strings.Fields(s), " ") }

func flat(s string) string {
	return strings.TrimSpace(notWord.ReplaceAllString(strings.ToLower(s), " "))
}

// ordinary is a line in capitals as a person writes it; one in mixed case is left.
func ordinary(s string) string {
	if s != strings.ToUpper(s) {
		return s
	}
	s = initials.ReplaceAllStringFunc(strings.ToLower(s), strings.ToUpper)
	return possessive.ReplaceAllString(s, "'s")
}

func isState(w string) bool {
	return len(w) == 2 && w == strings.ToUpper(w) && states[strings.ToLower(w)]
}

// shopOf is a line without the town and state a bank ends it with.
func shopOf(line string) string {
	s := strings.TrimSpace(line)
	keeps := func(x string) string {
		if letter.MatchString(leading.ReplaceAllString(x, "")) {
			return x
		}
		return s
	}
	if cols := columns.Split(s, -1); len(cols) > 1 {
		last := cols[len(cols)-1]
		if isState(last) {
			if len(cols) > 2 && townColumn.MatchString(cols[len(cols)-2]) {
				return keeps(strings.Join(cols[:len(cols)-2], " "))
			}
			shop := strings.Join(cols[:len(cols)-1], " ")
			if m := unglue.FindStringSubmatch(shop); m != nil {
				shop = m[1]
			}
			return keeps(shop)
		}
		if two := lastWord.FindStringSubmatch(last); two != nil && isState(two[2]) && townColumn.MatchString(two[1]) {
			return keeps(strings.Join(cols[:len(cols)-1], " "))
		}
		return s
	}
	if m := glued.FindStringSubmatch(s); m != nil && isState(m[3]) {
		return keeps(m[1])
	}
	if m := webLine.FindStringSubmatch(s); m != nil && isState(m[3]) && site.MatchString(m[2]) {
		return keeps(m[1])
	}
	return s
}

// without drops the words of s that drop says to.
func without(s string, drop func(string) bool) string {
	var out []string
	for _, w := range strings.Fields(s) {
		if !drop(w) {
			out = append(out, w)
		}
	}
	return strings.Join(out, " ")
}

// cleanPayee is the payee a person would write for a bank's wording; the
// wording itself when nothing in it says who.
func cleanPayee(raw string) string {
	s := one(shopOf(raw))
	if s == "" {
		return ""
	}
	if m := zelle.FindStringSubmatch(s); m != nil {
		return "Zelle " + strings.ToLower(m[1]) + " " + ordinary(strings.TrimSpace(m[2]))
	}
	if m := cardPaid.FindStringSubmatch(s); m != nil {
		return "Payment to " + ordinary(strings.TrimSpace(m[1])) + " card ••" + m[2]
	}
	if achID.MatchString(s) {
		s = without(achID.ReplaceAllString(s, " "), func(w string) bool {
			return strings.Contains(w, "_") || reference.MatchString(w) && digit.MatchString(w) && letter.MatchString(w)
		})
		s = achTail.ReplaceAllString(s, "")
	}
	s = strings.TrimSpace(leading.ReplaceAllString(s, ""))
	if m := star.FindStringSubmatch(s); m != nil && (processors[strings.ReplaceAll(flat(m[1]), " ", "")] || chainOf(flat(m[2])) != "") {
		s = m[2]
	} else {
		s = strings.ReplaceAll(starTail.ReplaceAllString(s, ""), "*", " ")
	}
	for _, n := range noise {
		s = n.re.ReplaceAllString(s, n.to)
	}
	parts := strings.Fields(without(s, storeToken.MatchString))
	if len(parts) > 1 && isState(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	for len(parts) > 1 && suffixes[strings.NewReplacer(".", "", ",", "").Replace(strings.ToLower(parts[len(parts)-1]))] {
		parts = parts[:len(parts)-1]
	}
	s = strings.TrimSpace(tailMarks.ReplaceAllString(strings.Join(parts, " "), ""))
	if s == "" {
		return one(raw)
	}
	if c := chainOf(flat(s)); c != "" {
		return c
	}
	return ordinary(s)
}

// sayNothing are a payee's words that don't say who it is.
var sayNothing = words("the and inc llc payment purchase card debit pos")

// named are the words of a payee that say who it is: three letters or more.
func named(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r < 'a' || r > 'z' }) {
		if len(w) >= 3 && !sayNothing[w] {
			out = append(out, w)
		}
	}
	return out
}

// alike is two payees for the same one: a word that says who in both.
func alike(a, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	y := words(strings.Join(named(b), " "))
	for _, w := range named(a) {
		if y[w] {
			return true
		}
	}
	return false
}
