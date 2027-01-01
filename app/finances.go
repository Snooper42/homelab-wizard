package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Snooper42/homelab-wizard/internal/cardprice"
	"github.com/Snooper42/homelab-wizard/internal/companion"
	"github.com/Snooper42/homelab-wizard/internal/core"
	"github.com/Snooper42/homelab-wizard/internal/finance"
	"github.com/Snooper42/homelab-wizard/internal/history"
	"github.com/Snooper42/homelab-wizard/internal/people"
	"github.com/Snooper42/homelab-wizard/internal/receiptread"
	"github.com/Snooper42/homelab-wizard/internal/tapadd"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Finances is the household's money plan read forward from today: each
// paycheck, what it pays, and every account post-pay. Its Rev is the file
// as read, so a save made after a phone's is refused (finance.ErrChanged).
func (a *App) Finances() (finance.View, error) {
	p, err := finance.Load(finance.Path(a.root))
	return finance.ProjectWith(p, a.ledger(), time.Now(), finance.Ahead), err
}

// FinancesWall is the money card a wall screen shows when allowed it
// (finance.WallCard): Settings › Phones shows what it would say.
func (a *App) FinancesWall() (finance.Wall, error) {
	p, err := finance.Load(finance.Path(a.root))
	if err != nil {
		return finance.Wall{}, err
	}
	return finance.WallCard(finance.ProjectWith(p, a.ledger(), time.Now(), finance.Ahead), 3), nil
}

// ledger is what the ledger says happened, for reading the plan forward;
// one that cannot be read is left out here (Transactions says why).
func (a *App) ledger() finance.Ledger {
	return finance.LedgerOrNone(a.root)
}

// SaveFinances keeps the plan (in data/finance.json, which the nightly
// backup takes off-site encrypted) and reads it forward again.
func (a *App) SaveFinances(p finance.Plan) (finance.View, error) {
	saved, err := finance.Save(finance.Path(a.root), finance.Remember(p, a.ledger(), time.Now()))
	if err != nil {
		return finance.View{}, err
	}
	history.Record(a.root, history.Entry{Kind: "finances", Who: history.ThisComputer, Text: "Changed the Finances plan"})
	return finance.ProjectWith(saved, a.ledger(), time.Now(), finance.Ahead), nil
}

// TryFinances reads a plan forward without keeping it: Try a change sets
// the year ahead with a change against the year as planned. The plan is
// checked as a save checks it, and nothing is written.
func (a *App) TryFinances(p finance.Plan) (finance.View, error) {
	tried, err := finance.Clean(p)
	if err != nil {
		return finance.View{}, err
	}
	return finance.ProjectWith(tried, a.ledger(), time.Now(), finance.Ahead), nil
}

// FinancesDemo reads a made-up household forward (finance.Demonstrate), to
// try Finances with or show it by; with no accounts, the one it starts as.
// The page holds it, and no file is read or written.
func (a *App) FinancesDemo(p finance.Plan, l finance.Ledger) (finance.Demo, error) {
	return finance.Demonstrate(p, l, time.Now())
}

// FinancesLedger is what actually happened to the household's money, a
// transaction at a time (data/finance-ledger.json, beside the plan).
func (a *App) FinancesLedger() (finance.Ledger, error) {
	return finance.LoadLedger(finance.LedgerPath(a.root))
}

// SaveFinancesLedger keeps the ledger, checked against the plan, and
// refused as the plan is when a phone saved after this was read.
func (a *App) SaveFinancesLedger(l finance.Ledger) (finance.Ledger, error) {
	p, err := finance.Load(finance.Path(a.root))
	if err != nil {
		return l, err
	}
	saved, err := finance.SaveLedger(finance.LedgerPath(a.root), l, p)
	if err == nil {
		history.Record(a.root, history.Entry{Kind: "finances", Who: history.ThisComputer, Text: "Changed Finances' transactions"})
	}
	return saved, err
}

// SaveFinancesReceipt keeps a receipt (a picture made small on this device,
// or a PDF), sent as a data URL, and returns its name for a transaction.
func (a *App) SaveFinancesReceipt(dataURL string) (string, error) {
	return finance.SaveReceipt(finance.ReceiptsDir(a.root), dataURL)
}

// ReadFinancesReceipt reads the words of a kept receipt's photo, on this
// computer: where it was, the day, the total, and the things bought.
func (a *App) ReadFinancesReceipt(name string) (receiptread.Receipt, error) {
	path, err := finance.ReceiptFile(finance.ReceiptsDir(a.root), name)
	if err != nil {
		return receiptread.Receipt{}, err
	}
	return receiptread.Read(context.Background(), path)
}

// FinancesReceipt reads a kept receipt back as a data URL.
func (a *App) FinancesReceipt(name string) (string, error) {
	return finance.ReadReceipt(finance.ReceiptsDir(a.root), name)
}

// FinancesUpdatePrices reads the Collection's prices (and a picture for a
// card with none) from TCGdex, on the click that asks, and says what it did.
func (a *App) FinancesUpdatePrices() (cardprice.Result, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	res, err := cardprice.Update(ctx, a.root, cardprice.Default(), time.Now())
	if err == nil {
		history.Record(a.root, history.Entry{Kind: "finances", Who: history.ThisComputer, Text: "Updated the Collection's prices"})
	}
	return res, err
}

// FinancesCardPrices is each card's price over time, by its id.
func (a *App) FinancesCardPrices() (map[string][]finance.Point, error) {
	return cardprice.LoadHistory(a.root)
}

// SaveFinancesCardPicture keeps a card's own photo (made small on this
// device), sent as a data URL, and returns its name for the card.
func (a *App) SaveFinancesCardPicture(dataURL string) (string, error) {
	return finance.SaveCardPicture(finance.CardPicturesDir(a.root), dataURL)
}

// FinancesCardPicture reads a card's kept picture back as a data URL.
func (a *App) FinancesCardPicture(name string) (string, error) {
	return finance.ReadCardPicture(finance.CardPicturesDir(a.root), name)
}

// FinancesTap is the iPhone Shortcut that adds what Apple Pay paid: how it
// stands (""), turned on with a new key ("on"), or off ("off").
func (a *App) FinancesTap(do string) (tapadd.Link, error) {
	return tapadd.Set(a.root, companion.SecureBase(core.Env(a.root)), do)
}

// FinancesCalendar is the calendar feed's link for the plan's key, for a
// phone's calendar to subscribe to: the companion's https address only
// (the feed is never sent over the home Wi-Fi). "" with no key; an error
// when the homelab has neither its own domain nor Tailscale.
func (a *App) FinancesCalendar() (string, error) {
	p, err := finance.Load(finance.Path(a.root))
	if err != nil || p.CalendarKey == "" {
		return "", err
	}
	base := companion.SecureBase(core.Env(a.root))
	if base == "" {
		return "", errors.New("the calendar needs Tailscale or the homelab's own domain: it is never sent over the home Wi-Fi")
	}
	return base + "/finances.ics?key=" + p.CalendarKey, nil
}

// ExportFinances asks where to save a Finances export (Reports' CSV) and
// writes it there, readable only by its owner: it is money. name is the
// file's suggested name, a CSV's; the dialog opens in Downloads when there
// is one. It returns "" when the dialog was cancelled, else the file.
func (a *App) ExportFinances(name, text string) (string, error) {
	name = filepath.Base(strings.TrimSpace(name))
	ext := strings.ToLower(filepath.Ext(name))
	filter, ok := exportKinds[ext]
	if !ok || len(name) <= len(ext) {
		return "", fmt.Errorf("an export is a .csv, .json, or .html file, not %q", name)
	}
	home, _ := os.UserHomeDir()
	dir := home
	if st, err := os.Stat(filepath.Join(home, "Downloads")); err == nil && st.IsDir() {
		dir = filepath.Join(home, "Downloads")
	}
	file, err := saveDialog(a.ctx, runtime.SaveDialogOptions{Title: "Save the Finances export", DefaultDirectory: dir, DefaultFilename: name, CanCreateDirectories: true,
		Filters: []runtime.FileFilter{filter}})
	if err != nil || file == "" {
		return "", err
	}
	return file, os.WriteFile(file, []byte(text), 0o600)
}

// openFile opens a file of the homelab's in its own app (a page in the browser); tests replace it.
var openFile = core.OpenFile

// exportKinds are the files Finances exports, each with its dialog's filter.
var exportKinds = map[string]runtime.FileFilter{
	".csv":  {DisplayName: "Spreadsheet (*.csv)", Pattern: "*.csv"},
	".json": {DisplayName: "JSON (*.json)", Pattern: "*.json"},
	".html": {DisplayName: "Web page (*.html)", Pattern: "*.html"},
}

// PrintFinances puts a month's page (a self-contained .html the screen
// made) in the homelab folder's reports/finances, readable by this user
// alone, and opens it in the browser, where it prints itself. It returns
// where the page is.
func (a *App) PrintFinances(name, html string) (string, error) {
	name = filepath.Base(strings.TrimSpace(name))
	if strings.ToLower(filepath.Ext(name)) != ".html" || len(name) <= 5 || !strings.HasPrefix(name, "finances-") {
		return "", fmt.Errorf("a printed month is a finances-….html page, not %q", name)
	}
	dir := filepath.Join(a.root, "reports", "finances")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(html), 0o600); err != nil {
		return "", err
	}
	return file, openFile(file)
}

// PrintMonth puts the month's report (Analytics › This month, a
// self-contained page the screen made) in reports/months and opens it in
// the browser, where it prints itself.
func (a *App) PrintMonth(month, html string) error {
	if _, err := time.Parse("2006-01", month); err != nil {
		return fmt.Errorf("%q is not a month", month)
	}
	dir := filepath.Join(a.root, "reports", "months")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file := filepath.Join(dir, "homelab-"+month+".html")
	if err := os.WriteFile(file, []byte(html), 0o600); err != nil {
		return err
	}
	return openFile(file)
}

// PrivateFinances is who in the household keeps their Finances private
// (sealed on their own phone, private-finances.md), by username, with when
// they last saved them (RFC 3339): Settings › People says that and nothing
// more, as nothing on the computer can read what is in them.
func (a *App) PrivateFinances() (map[string]string, error) {
	list, err := people.Load(people.Path(a.root))
	out := map[string]string{}
	for _, p := range list {
		if !people.Valid(p.Username) {
			continue
		}
		if at, ok := finance.PrivateSince(people.MemberRoot(a.root, p.Username)); ok {
			out[p.Username] = at.UTC().Format(time.RFC3339)
		}
	}
	return out, err
}
