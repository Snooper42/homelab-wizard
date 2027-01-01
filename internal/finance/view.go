package finance

// View is the plan read forward from today: what the Finances screen draws.
type View struct {
	Plan Plan `json:"plan"`
	// Today is the day it was read from (YYYY-MM-DD).
	Today string `json:"today"`
	// Checking is the account paychecks land in and payments come out of,
	// by ID ("" before there is a checking account).
	Checking string `json:"checking"`
	// Typed is the oldest day a checking or card balance was typed in
	// (YYYY-MM-DD), "" when none says.
	Typed string `json:"typed"`
	// Start is each account at the start of today, by ID: as typed in, with
	// what has happened since (what a card or loan owes).
	Start map[string]float64 `json:"start"`
	// Since are the paychecks and payments taken to be in the balances or
	// to have happened since they were typed in, oldest first, and each
	// that is waiting (Plan.Waiting), so the household can say which have not.
	Since []Past `json:"since"`
	// Back is what the household still waits to have back, the first due first.
	Back []Owing `json:"back,omitempty"`
	// CancelBy are the payments with a notice that can still be cancelled before they renew, the soonest first.
	CancelBy []CancelBy `json:"cancelBy,omitempty"`
	// PayIn are the paychecks the ledger has, each in place of its payday;
	// PayDue the paydays of the last two weeks it has none for.
	PayIn  []PayIn  `json:"payIn,omitempty"`
	PayDue []PayDue `json:"payDue,omitempty"`
	// Periods are now (until the next paycheck) and each paycheck after it.
	Periods []Period `json:"periods"`
	// PostPay is checking once one paycheck is in, two, and so on, with the
	// bills and every card paid (postPays): After payday's own sum.
	PostPay []PostPay `json:"postPay,omitempty"`
	// Paydays are the paychecks ahead, wherever they land: a check into
	// savings is one too, though it starts no period.
	Paydays []Payday `json:"paydays"`
	// Before are checking's paydays before today, newest first, at most
	// pastPaydays of them: the Dashboard's period bar steps back into
	// them, a past period running from one to the day before the next,
	// read from the ledger rather than the plan.
	Before []Payday `json:"before,omitempty"`
	// Days are checking at the end of each day from today, for the chart.
	Days []Day `json:"days"`
	// Later are the days after Days, up to a year from today, that a
	// paycheck or payment falls on, with those events but no balance
	// (Balance is 0): the calendar shows a yearly renewal in its month.
	Later []Day `json:"later,omitempty"`
	// Months are checking month by month for a year from today, the first
	// from today on: the months the plan reads in full, not the part month
	// a year out.
	Months []MonthAhead `json:"months,omitempty"`
	// Worth is net worth each day from the first balance kept (Account.History)
	// through today, as typed in: what is there less what is owed, an
	// account before its first kept balance at that one (or at its balance,
	// with none kept). Today's estimate is in Start, and what is ahead in
	// Periods' Accounts.
	Worth []Point `json:"worth"`
	// WorthEstimated is net worth each day from Plan.TrackFrom to the day
	// before Worth's first, worked back from the first balance typed in
	// (worthBack); WorthBack says how each account went back. Neither is
	// saved: both are read again from the plan and the ledger each time.
	WorthEstimated []Point     `json:"worthEstimated,omitempty"`
	WorthBack      []WorthBack `json:"worthBack,omitempty"`
	// CardSpend is, for each card paid off in full with each paycheck, what
	// goes on it between paychecks as the ledger says (cardSpend), by
	// account ID. Its payoff after the first payday pays it when no
	// Account.Spend is typed in; a typed one wins. A card with too little
	// to go on has none.
	CardSpend map[string]float64 `json:"cardSpend,omitempty"`
	// Next is each payment's next day from today (YYYY-MM-DD), by ID, read
	// from its own schedule as far as two years ahead: a yearly one comes
	// after the paychecks in Periods. One with no day ahead has none.
	Next map[string]string `json:"next"`
	// Last is each payment's last day before today (YYYY-MM-DD), by ID, as
	// far as a year back: Subscriptions says one was just paid. One that
	// has not come yet has none.
	Last map[string]string `json:"last,omitempty"`
	// Dues are each payment's days from DuesBack days before today to
	// matchWindow after (YYYY-MM-DD), by ID, so a row of a bank's file can be
	// linked to the payment it pays. A card paid off with each paycheck, or
	// a payment of nothing, has none: no amount to know it by.
	Dues map[string][]string `json:"dues,omitempty"`
	// Paid are the planned payments the ledger says were paid, each by a
	// transaction on a day near its own, with what was planned and what it
	// came to (ProjectWith): its day is then the transaction's, not the plan's.
	Paid []Paid `json:"paid,omitempty"`
	// Categories are the plan's, or DefaultCategories while it has none:
	// what the screen offers a transaction (the plan keeps them only once
	// they are changed).
	Categories []Category `json:"categories"`
	// Found are payees the ledger shows paid on a rhythm that no planned
	// payment covers, offered as payments.
	Found []Found `json:"found,omitempty"`
	// Budgets are each budget this month or pay period, from the ledger.
	Budgets []BudgetNow `json:"budgets,omitempty"`
	// Unbudgeted is this month's spending in what no budget covers, with
	// budgets set (Budgets' Everything else).
	Unbudgeted *BudgetRest `json:"unbudgeted,omitempty"`
	// BudgetMonths are this month and those before it, back to the ledger's
	// first or a year, as the budgets are now.
	BudgetMonths []BudgetMonth `json:"budgetMonths,omitempty"`
	// BudgetIdeas are budgets made from what was spent: each spending
	// group's average a month lately, rounded up to ten (budgetIdeas).
	BudgetIdeas []Budget `json:"budgetIdeas,omitempty"`
	// Goals are each goal today: saved, left, needed, and its pace.
	Goals []GoalNow `json:"goals,omitempty"`
	// Loans are each loan read to zero at its rate and payments.
	Loans []Payoff `json:"loans,omitempty"`
	// Holidays are the bank holidays in the plan's calendar on the chart's
	// Days, by day (YYYY-MM-DD): the money calendar marks them, since a
	// payday moves before one.
	Holidays map[string]string `json:"holidays,omitempty"`
	// ReadOnly: read for a phone allowed only to look, so the screen offers
	// no Edit or Add.
	ReadOnly bool `json:"readOnly,omitempty"`
	// CheckingNow is how checking at the start of today was reached: from
	// its balance as typed in, each thing since. AfterPay is checking once
	// the next paycheck into it lands, from now: the bills before it, then
	// the paycheck (that day's bills come out of it after, so are not in
	// it). Nil without a checking account, or AfterPay with no paycheck ahead.
	CheckingNow *Working `json:"checkingNow,omitempty"`
	AfterPay    *Working `json:"afterPay,omitempty"`
}

// Working is how a checking figure was reached, row by row, so it can be
// held next to the household's own sums: Start on From, each Step, and
// Result on Date.
type Working struct {
	Date   string  `json:"date"`
	From   string  `json:"from"`
	Start  float64 `json:"start"`
	Steps  []Step  `json:"steps"`
	Result float64 `json:"result"`
}

// Step is one change to checking: a paycheck (its People), a planned
// payment (Payment, money out a minus, moved in a plus), a transaction in
// the ledger (its ID and payee), or a stretch of interest. After is
// checking once it is in.
type Step struct {
	Date        string   `json:"date"`
	People      []string `json:"people,omitempty"`
	Payment     string   `json:"payment,omitempty"`
	Transaction string   `json:"transaction,omitempty"`
	Name        string   `json:"name,omitempty"`
	Interest    bool     `json:"interest,omitempty"`
	Amount      float64  `json:"amount"`
	After       float64  `json:"after"`
}

// Paid is a planned payment's day that a transaction paid.
type Paid struct {
	Payment     string  `json:"payment"`
	Due         string  `json:"due"`  // its planned day
	Date        string  `json:"date"` // the transaction's
	Amount      float64 `json:"amount"`
	Planned     float64 `json:"planned"`
	Transaction string  `json:"transaction"`
}

// Past is a paycheck or payment dated on or before today that is taken to
// be in the balances: on the day one it touches was typed in (Typed), or
// after that and before today, so it has happened since.
type Past struct {
	// Key names it in Plan.Waiting: "pay:<person>:<date>" or "payment:<payment>:<date>".
	Key     string  `json:"key"`
	Date    string  `json:"date"`
	Person  string  `json:"person,omitempty"`
	Payment string  `json:"payment,omitempty"`
	Amount  float64 `json:"amount"`
	// In is money into checking; Outside one between other accounts.
	In      bool `json:"in,omitempty"`
	Outside bool `json:"outside,omitempty"`
	// Typed marks one dated the day its balance was typed in: a paycheck
	// that day is taken to be in it, and a payment comes out that day
	// unless InBalance.
	Typed bool `json:"typed,omitempty"`
	// Waiting is one the household said is not in the balances yet: it comes today.
	Waiting bool `json:"waiting,omitempty"`
	// InBalance is a payment on the day its balance was typed in that the
	// household said the balance has already (Plan.InBalance).
	InBalance bool `json:"inBalance,omitempty"`
}

// Period is from a paycheck into checking until the day before the next
// one (or from today, for the first).
type Period struct {
	// Now marks the first: from today, with no paycheck of its own.
	Now   bool    `json:"now"`
	Start string  `json:"start"`
	Last  string  `json:"last"`
	Pay   *Payday `json:"pay,omitempty"`
	// Carried is checking at the start, before the paycheck.
	Carried float64 `json:"carried"`
	// In is what came into checking: the paycheck, and money moved in from
	// another account. Out is what the payments took, Saved the part of it
	// that went into savings, an investment, or retirement.
	In    float64 `json:"in"`
	Out   float64 `json:"out"`
	Saved float64 `json:"saved"`
	// Left is checking on the last day: the post-pay balance.
	Left float64 `json:"left"`
	Rows []Row   `json:"rows"`
	// Accounts is each account on the last day, by ID (what a card or loan owes).
	Accounts map[string]float64 `json:"accounts"`
}

// Payday is one day's paychecks: one person's, or two on the same day.
type Payday struct {
	Date   string   `json:"date"`
	People []string `json:"people"` // earners' IDs
	Amount float64  `json:"amount"` // into checking
	// Total is every check's take-home, wherever it lands.
	Total float64 `json:"total"`
	// Moved says when a check comes early: its day was a weekend or holiday.
	Moved []Moved `json:"moved,omitempty"`
}

// Moved is a paycheck paid the business day before its day.
type Moved struct {
	Person string `json:"person"`
	From   string `json:"from"`
	Why    string `json:"why"` // "the weekend", a holiday, or both: "the weekend and Christmas"
}

// Row is one payment in a period.
type Row struct {
	Date     string  `json:"date"`
	Payment  string  `json:"payment"` // its ID
	Amount   float64 `json:"amount"`
	Estimate bool    `json:"estimate,omitempty"`
	// After is checking once it is paid; set only for payments out of or into checking.
	After   float64 `json:"after"`
	Outside bool    `json:"outside,omitempty"` // between other accounts: checking is not in it
	// Into marks money moved into checking from another account (savings to checking).
	Into bool `json:"into,omitempty"`
	// Late marks one dated before today that is waiting (Plan.Waiting): it comes today.
	Late bool `json:"late,omitempty"`
	// Saved marks one into savings, an investment, or retirement: kept, not spent.
	Saved bool `json:"saved,omitempty"`
}

// Saving reports whether money into an account of this kind is kept, not spent.
func Saving(kind string) bool { return kind == Savings || kind == Investment || kind == Retirement }

// Day is checking at the end of one day, and what came in or went out.
// MonthAhead is a month of checking ahead: what comes into it (paychecks,
// money in), what goes out (Saved of that into savings, retirement or an
// investment), checking at the month's end, and its lowest day.
type MonthAhead struct {
	Month     string  `json:"month"` // YYYY-MM
	In        float64 `json:"in"`
	Out       float64 `json:"out"`
	Saved     float64 `json:"saved"`
	End       float64 `json:"end"`
	Low       float64 `json:"low"`
	LowDate   string  `json:"lowDate"`
	Paychecks int     `json:"paychecks"`
	// Accounts is each account at the month's end, by ID, as a Period's is.
	Accounts map[string]float64 `json:"accounts,omitempty"`
}

type Day struct {
	Date    string  `json:"date"`
	Balance float64 `json:"balance"`
	Events  []Event `json:"events,omitempty"`
	// Charges are the bills charged to a card that day (a payment From a
	// card): no checking money moves, so they are apart from Events, each
	// with its card and the day the card is next paid.
	Charges []Event `json:"charges,omitempty"`
}

// Event is a paycheck (its people, a positive amount), a payment (its ID,
// a negative amount), or money moved into checking (its ID, a positive
// amount) on a day.
type Event struct {
	Payment string   `json:"payment,omitempty"`
	People  []string `json:"people,omitempty"`
	Amount  float64  `json:"amount"`
	// Card is the card a charge goes on (Day.Charges), and Due the day
	// that card is next paid from then (YYYY-MM-DD), when the plan pays it.
	Card string `json:"card,omitempty"`
	Due  string `json:"due,omitempty"`
}
