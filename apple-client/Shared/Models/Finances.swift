import Foundation

/// What a device may do with Finances (`companion.Finances*`). It's set per
/// device on the computer, apart from `canChange`, and the computer checks
/// it on every call. Finances also need the encrypted link, which is the
/// only kind this client uses.
enum FinancesLevel: String, Sendable, Comparable {
    case none = ""
    /// A wall screen: the next payday, what's left after it, the next bills.
    case card
    case view
    case edit

    init(_ raw: String?) {
        self = FinancesLevel(rawValue: (raw ?? "").lowercased()) ?? .none
    }

    private var rank: Int {
        switch self {
        case .none: 0
        case .card: 1
        case .view: 2
        case .edit: 3
        }
    }

    static func < (a: FinancesLevel, b: FinancesLevel) -> Bool { a.rank < b.rank }
}

/// The money card (`finance.Wall`, the `FinancesWall` call). It holds a
/// few facts and never the plan. With Hide amounts on, the computer
/// zeroes every amount before sending.
struct MoneyCard: Decodable, Sendable, Equatable {
    /// The next paycheck's day, nil with none ahead.
    let payday: Date?
    /// Who is paid that day.
    let who: [String]
    /// What's left in checking once that paycheck's stretch has paid its bills.
    let left: Double
    /// The next bills, soonest first.
    let bills: [MoneyBill]
    /// Hide amounts is on: every amount here is 0, so show none.
    let hidden: Bool
    /// ISO 4217; USD when the plan has none.
    let currency: String

    enum CodingKeys: String, CodingKey { case payday, who, left, bills, hidden, currency }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        payday = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .payday))
        who = (try c.decodeIfPresent([String].self, forKey: .who) ?? []).filter { !$0.isEmpty }
        left = try c.decodeIfPresent(Double.self, forKey: .left) ?? 0
        bills = try c.decodeIfPresent([MoneyBill].self, forKey: .bills) ?? []
        hidden = try c.decodeIfPresent(Bool.self, forKey: .hidden) ?? false
        currency = Self.currencyCode(try c.decodeIfPresent(String.self, forKey: .currency))
    }

    /// A three-letter code, as the computer keeps it, or USD.
    static func currencyCode(_ raw: String?) -> String {
        let code = (raw ?? "").trimmingCharacters(in: .whitespaces).uppercased()
        guard code.count == 3, code.unicodeScalars.allSatisfy({ $0.value >= 65 && $0.value <= 90 }) else { return "USD" }
        return code
    }
}

struct MoneyBill: Decodable, Sendable, Equatable, Identifiable {
    let name: String
    let institution: String?
    let date: Date?
    let amount: Double

    var id: String { "\(name)|\(date?.timeIntervalSince1970 ?? 0)" }

    enum CodingKeys: String, CodingKey { case name, institution, date, amount }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        institution = try c.decodeIfPresent(String.self, forKey: .institution)
        date = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .date))
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
    }
}

/// One read of the ledger: what the screens show, and the ledger exactly
/// as sent.
struct LedgerRead: Sendable {
    let ledger: FinanceLedger
    let raw: JSONValue
    /// The computer's answer as it came, kept for offline (`OfflineFinances`).
    var answer: Data? = nil
}

/// One read of Finances: what the screens show, and the plan exactly as
/// sent, for an edit to send back (see `FinancePlanEdit`).
struct FinancesRead: Sendable {
    let view: FinancesPlanView
    let rawPlan: JSONValue
    /// The computer's answer as it came, kept for offline (`OfflineFinances`).
    var answer: Data? = nil
}

// MARK: - The plan, read forward (`finance.View`, the `Finances` call)

/// The parts of the computer's Finances view the phone shows: the
/// accounts as of today, and each pay period ahead with its payments.
/// Budgets, goals, loans and the ledger aren't shown here yet, and Codable
/// ignores them.
struct FinancesPlanView: Decodable, Sendable, Equatable {
    let today: Date?
    /// Today as the computer wrote it (YYYY-MM-DD).
    let todayText: String
    /// The checking account's id ("" before there's one).
    let checking: String
    /// Each account at the start of today, by id. For a card or a loan,
    /// what it owes.
    let start: [String: Double]
    let periods: [FinancePeriod]
    /// After payday's sum for one paycheck, two, and so on; empty from an older computer.
    let postPay: [PostPay]
    let plan: FinancePlan
    /// The computer marks this for a device allowed only to look.
    let readOnly: Bool
    let budgets: [FinanceBudget]
    /// This month's spending no budget covers, with budgets set.
    let unbudgeted: FinanceBudgetRest?
    /// Budgets from what was spent: each spending group's typical month, for those without one yet.
    let budgetIdeas: [FinanceBudgetIdea]
    let goals: [FinanceGoal]
    let loans: [FinancePayoff]
    /// The plan's categories, or the defaults while it has none.
    let categories: [FinanceCategory]
    /// Paychecks and payments taken to be in the balances, or waiting, oldest first.
    let since: [FinancePast]
    /// How checking at the start of today was reached, from its balance as
    /// typed in; and checking once the next paycheck into it lands (main
    /// #482). Nil without a checking account, or no paycheck ahead.
    let checkingNow: FinanceWorking?
    let afterPay: FinanceWorking?
    /// Net worth each day before the first balance kept, worked back from it
    /// through the transactions (Track from, `View.WorthEstimated`).
    let worthEstimated: [FinancePoint]
    /// Each payment's due days (YYYY-MM-DD), from 120 days back (`View.Dues`):
    /// Recurring's calendar marks a month's earlier bills with them.
    let dues: [String: [String]]
    /// Checking at the end of each day read ahead, by day (YYYY-MM-DD, `View.Days`):
    /// Bills' *On payday, once its own payments are out*.
    var dayBalances: [String: Double] = [:]
    /// The paydays before this period, newest first (`View.Before`): Last paycheck's days.
    var before: [FinancePayday] = []

    private struct DayBalance: Decodable {
        let date: String
        let balance: Double
    }

    enum CodingKeys: String, CodingKey {
        case today, checking, start, periods, postPay, plan, readOnly, budgets, unbudgeted, budgetIdeas, goals, loans, categories, since, checkingNow, afterPay, worthEstimated, dues, days, before
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        todayText = try c.decodeIfPresent(String.self, forKey: .today) ?? ""
        today = LocalDay.parse(todayText)
        checking = try c.decodeIfPresent(String.self, forKey: .checking) ?? ""
        start = try c.decodeIfPresent([String: Double].self, forKey: .start) ?? [:]
        periods = try c.decodeIfPresent([FinancePeriod].self, forKey: .periods) ?? []
        postPay = (try? c.decodeIfPresent([PostPay].self, forKey: .postPay)) ?? []
        plan = try c.decode(FinancePlan.self, forKey: .plan)
        readOnly = try c.decodeIfPresent(Bool.self, forKey: .readOnly) ?? false
        // These are extras: one that doesn't read costs only itself.
        budgets = ((try? c.decodeIfPresent([FinanceBudget].self, forKey: .budgets)) ?? nil) ?? []
        unbudgeted = (try? c.decodeIfPresent(FinanceBudgetRest.self, forKey: .unbudgeted)) ?? nil
        budgetIdeas = ((try? c.decodeIfPresent([FinanceBudgetIdea].self, forKey: .budgetIdeas)) ?? nil) ?? []
        goals = ((try? c.decodeIfPresent([FinanceGoal].self, forKey: .goals)) ?? nil) ?? []
        loans = ((try? c.decodeIfPresent([FinancePayoff].self, forKey: .loans)) ?? nil) ?? []
        categories = ((try? c.decodeIfPresent([FinanceCategory].self, forKey: .categories)) ?? nil) ?? []
        since = ((try? c.decodeIfPresent([FinancePast].self, forKey: .since)) ?? nil) ?? []
        checkingNow = (try? c.decodeIfPresent(FinanceWorking.self, forKey: .checkingNow)) ?? nil
        afterPay = (try? c.decodeIfPresent(FinanceWorking.self, forKey: .afterPay)) ?? nil
        worthEstimated = ((try? c.decodeIfPresent([FinancePoint].self, forKey: .worthEstimated)) ?? nil) ?? []
        dues = ((try? c.decodeIfPresent([String: [String]].self, forKey: .dues)) ?? nil) ?? [:]
        let days = ((try? c.decodeIfPresent([DayBalance].self, forKey: .days)) ?? nil) ?? []
        dayBalances = Dictionary(days.map { ($0.date, $0.balance) }, uniquingKeysWith: { first, _ in first })
        before = ((try? c.decodeIfPresent([FinancePayday].self, forKey: .before)) ?? nil) ?? []
    }

    /// The ideas for a group with no budget of its own, nor for any category in it.
    var openIdeas: [FinanceBudgetIdea] {
        let parents = Dictionary(categories.map { ($0.name.lowercased(), ($0.parent ?? "").lowercased()) }, uniquingKeysWith: { a, _ in a })
        let taken = Set(budgets.flatMap { [$0.category.lowercased(), parents[$0.category.lowercased()] ?? ""] })
        return budgetIdeas.filter { !taken.contains($0.category.lowercased()) }
    }

    /// The keys waiting now: what `Plan.waiting` should hold, as the computer reads it.
    var waitingKeys: [String] { since.filter(\.waiting).map(\.key) }

    /// A payment of the plan, or a card paid off with each paycheck
    /// ("card:<its account>", made from the card as the computer's
    /// allPayments does: named for it, with its logo).
    func payment(_ id: String) -> FinancePayment? {
        if let p = plan.payments.first(where: { $0.id == id }) { return p }
        guard id.hasPrefix("card:"), let card = plan.accounts.first(where: { "card:" + $0.id == id && $0.kind == "card" }) else { return nil }
        return FinancePayment(id: id, name: card.name, kind: "cards", institution: card.institution, card: card.id)
    }
    func person(_ id: String) -> String? { plan.people.first { $0.id == id }?.name }

    /// A payment's name as rows show it: "Mortgage share, from Jamie" for
    /// money from someone outside the household.
    func paymentTitle(_ id: String) -> String? {
        guard let payment = payment(id) else { return nil }
        if let payer = payment.payer, !payer.isEmpty { return "\(payment.name), from \(payer)" }
        return payment.name
    }

    /// "Sam and Alex", from people's ids, as the computer joins them.
    func names(_ people: [String]) -> String {
        people.map { person($0).flatMap { $0.isEmpty ? nil : $0 } ?? $0 }.joined(separator: " and ")
    }

    /// What one step of a working was, in the words its row uses elsewhere
    /// (the computer's `stepName`).
    func stepName(_ step: FinanceStep) -> String {
        if !step.people.isEmpty { return "\(names(step.people))'s paycheck" }
        if let id = step.payment, !id.isEmpty { return paymentTitle(id) ?? id }
        if step.interest { return "Interest" }
        if let name = step.name, !name.isEmpty { return name }
        return "A transaction"
    }

    /// The paycheck `afterPay` waits for, from the pay period it starts.
    var nextPay: FinancePayday? {
        guard let date = afterPay?.dateText else { return nil }
        return periods.first { $0.pay?.dateText == date }?.pay
    }

    /// How many payments due on payday come out of that paycheck after it
    /// lands, so aren't in `afterPay` (as the computer counts them).
    var paydayPayments: Int {
        guard let date = afterPay?.dateText,
              let period = periods.first(where: { $0.pay?.dateText == date })
        else { return 0 }
        return period.rows.filter { $0.dateText == date && !$0.outside && !$0.into }.count
    }

    /// What's there less what's owed, today.
    var netWorth: Double {
        plan.accounts.reduce(0) { sum, account in
            let value = start[account.id] ?? 0
            return account.isOwed ? sum - value : sum + value
        }
    }
}

struct FinancePlan: Decodable, Sendable, Equatable {
    let people: [FinancePerson]
    let accounts: [FinanceAccount]
    let payments: [FinancePayment]
    /// The least checking should hold. A period that leaves less is flagged.
    let cushion: Double
    let currency: String
    /// Every device follows this: no amounts are shown at all while it's on.
    let hideAmounts: Bool
    /// When the investments were last read from Ghostfolio.
    let holdingsRead: Date?
    /// The household's own pictures for a logo (finance.Plan's Logos): a
    /// small PNG, JPEG or WebP as a data URL, by a brand's key ("chase") or
    /// "name:" and a name. They're drawn before any other mark (OwnLogos).
    let logos: [String: String]
    /// The tickers followed without owning them (Investments' Watchlist):
    /// priced by Ghostfolio at each read, never in the worth.
    let watch: [FinanceWatched]
    /// The cards the household keeps (the Collection), each in a collectible account.
    let collection: [FinanceCollected]
    /// The day the household tracks its money from (YYYY-MM-DD, "Track
    /// from", set on the computer): no chart or total counts a transaction
    /// dated before it, though Transactions lists them all. Nil: all count.
    let trackFrom: String?

    enum CodingKeys: String, CodingKey { case people, accounts, payments, cushion, currency, hideAmounts, holdingsRead, logos, watch, collection, trackFrom }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        people = try c.decodeIfPresent([FinancePerson].self, forKey: .people) ?? []
        accounts = try c.decodeIfPresent([FinanceAccount].self, forKey: .accounts) ?? []
        payments = try c.decodeIfPresent([FinancePayment].self, forKey: .payments) ?? []
        cushion = try c.decodeIfPresent(Double.self, forKey: .cushion) ?? 0
        currency = MoneyCard.currencyCode(try c.decodeIfPresent(String.self, forKey: .currency))
        hideAmounts = try c.decodeIfPresent(Bool.self, forKey: .hideAmounts) ?? false
        holdingsRead = ((try? c.decodeIfPresent(String.self, forKey: .holdingsRead)) ?? nil).flatMap(GoTime.parse)
        logos = (try? c.decodeIfPresent([String: String].self, forKey: .logos)) ?? [:]
        watch = Array((((try? c.decodeIfPresent([FinanceWatched].self, forKey: .watch)) ?? nil) ?? []).prefix(50))
        collection = Array((((try? c.decodeIfPresent([FinanceCollected].self, forKey: .collection)) ?? nil) ?? []).prefix(2000))
        trackFrom = ((try? c.decodeIfPresent(String.self, forKey: .trackFrom)) ?? nil).flatMap { LocalDay.parse($0) == nil ? nil : $0 }
    }
}

/// A paycheck or payment dated on or before today, taken to be in the
/// balances, or waiting (`finance.Past`).
struct FinancePast: Decodable, Sendable, Equatable, Identifiable {
    /// "pay:<person>:<date>" or "payment:<payment>:<date>", its name in `Plan.waiting`.
    let key: String
    let date: Date?
    let person: String?
    let payment: String?
    let amount: Double
    /// Money into checking.
    let moneyIn: Bool
    /// Between other accounts.
    let outside: Bool
    /// Dated the day its balance was typed in.
    let typed: Bool
    /// The household said it isn't in the balances yet: it comes today.
    let waiting: Bool

    var id: String { key }

    enum CodingKeys: String, CodingKey {
        case key, date, person, payment, amount, outside, typed, waiting
        case moneyIn = "in"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        key = try c.decode(String.self, forKey: .key)
        date = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .date))
        person = try c.decodeIfPresent(String.self, forKey: .person)
        payment = try c.decodeIfPresent(String.self, forKey: .payment)
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
        moneyIn = try c.decodeIfPresent(Bool.self, forKey: .moneyIn) ?? false
        outside = try c.decodeIfPresent(Bool.self, forKey: .outside) ?? false
        typed = try c.decodeIfPresent(Bool.self, forKey: .typed) ?? false
        waiting = try c.decodeIfPresent(Bool.self, forKey: .waiting) ?? false
    }

    /// The key's shape, as the computer writes it.
    static func isValidKey(_ key: String) -> Bool {
        let parts = key.split(separator: ":", omittingEmptySubsequences: false)
        return parts.count == 3 && (parts[0] == "pay" || parts[0] == "payment")
            && !parts[1].isEmpty && LocalDay.parse(String(parts[2])) != nil && key.count <= 200
    }
}

struct FinanceCategory: Decodable, Sendable, Equatable, Identifiable {
    let name: String
    let parent: String?
    /// What it shows by: one of Mark.tsx's glyphs ("food", "home", "car"…).
    let icon: String?
    /// Money in: a paycheck, interest, a refund.
    let income: Bool?

    var id: String { name }
}

struct FinancePerson: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
}

struct FinanceAccount: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
    /// checking, savings, card, investment, retirement, loan, home, car, collectible, other.
    let kind: String
    let institution: String?
    /// Its own currency, when it isn't the plan's.
    let currency: String?
    /// Its balance as typed in (or as Ghostfolio read it).
    let balance: Double?
    /// Its balance on each day it was kept, oldest first.
    let history: [FinancePoint]
    /// What an investment account holds, as Ghostfolio last read it.
    let holdings: [FinanceHolding]
    /// The day its balance was typed in (local midnight), for its page's
    /// balance after each day (AccountBalance).
    let updated: Date?

    enum CodingKeys: String, CodingKey { case id, name, kind, institution, currency, balance, history, holdings, updated }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        kind = try c.decode(String.self, forKey: .kind)
        institution = try c.decodeIfPresent(String.self, forKey: .institution)
        currency = try c.decodeIfPresent(String.self, forKey: .currency)
        // Extras: one that doesn't read costs only itself, never the account.
        balance = (try? c.decodeIfPresent(Double.self, forKey: .balance)) ?? nil
        history = ((try? c.decodeIfPresent([FinancePoint].self, forKey: .history)) ?? nil) ?? []
        holdings = Array((((try? c.decodeIfPresent([FinanceHolding].self, forKey: .holdings)) ?? nil) ?? []).prefix(500))
        updated = LocalDay.parse(((try? c.decodeIfPresent(String.self, forKey: .updated)) ?? nil))
    }

    /// A card or a loan: its balance is what it owes.
    var isOwed: Bool { kind == "card" || kind == "loan" }

    /// The order the screen lists kinds in.
    var kindOrder: Int {
        ["checking", "savings", "card", "investment", "retirement", "loan", "home", "car", "collectible", "other"].firstIndex(of: kind) ?? 99
    }

    var kindTitle: String {
        switch kind {
        case "checking": "Checking"
        case "savings": "Savings"
        case "card": "Card"
        case "investment": "Investment"
        case "retirement": "Retirement"
        case "loan": "Loan"
        case "home": "Home"
        case "car": "Car"
        case "collectible": "Collectible"
        default: "Other"
        }
    }
}

struct FinancePayment: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
    let kind: String?
    let institution: String?
    /// What it costs each time. For a card payoff, the card's other spending instead.
    let amount: Double?
    /// The amount changes (electric): about this much.
    let estimate: Bool?
    /// A card whose whole balance it pays (`Payment.Card`).
    let card: String?
    /// Someone outside the household who sends it ("Jamie", for a share of
    /// the mortgage): money in, from none of the household's accounts.
    let payer: String?
    /// How often it comes (`finance.Schedule`).
    var schedule: FinanceSchedule? = nil
    /// The household's own account it moves money into (savings, a Roth IRA).
    var to: String? = nil
    /// The account it comes out of, when not checking (a card it's charged to, savings).
    var from: String? = nil

    enum CodingKeys: String, CodingKey { case id, name, kind, institution, amount, estimate, card, payer, schedule, to, from }

    /// One made here: a card paid off with each paycheck (`FinancesPlanView.payment`).
    init(id: String, name: String, kind: String?, institution: String?, amount: Double? = nil, estimate: Bool? = nil,
         card: String? = nil, payer: String? = nil) {
        (self.id, self.name, self.kind, self.institution) = (id, name, kind, institution)
        (self.amount, self.estimate, self.card, self.payer) = (amount, estimate, card, payer)
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        kind = try c.decodeIfPresent(String.self, forKey: .kind)
        institution = try c.decodeIfPresent(String.self, forKey: .institution)
        amount = try c.decodeIfPresent(Double.self, forKey: .amount)
        estimate = try c.decodeIfPresent(Bool.self, forKey: .estimate)
        card = try c.decodeIfPresent(String.self, forKey: .card)
        payer = try c.decodeIfPresent(String.self, forKey: .payer)
        // Extras: one that doesn't read costs only itself, never the payment.
        schedule = (try? c.decodeIfPresent(FinanceSchedule.self, forKey: .schedule)) ?? nil
        to = (try? c.decodeIfPresent(String.self, forKey: .to)) ?? nil
        from = (try? c.decodeIfPresent(String.self, forKey: .from)) ?? nil
    }

    /// Whether the phone can change its amount. A card payoff's amount
    /// isn't what the rows show (they show what the card owes), so it's
    /// changed on the computer.
    var canChangeAmount: Bool { (card ?? "").isEmpty }
}

/// From a paycheck until the day before the next one, or from today for
/// the first (`finance.Period`).
struct FinancePeriod: Decodable, Sendable, Equatable, Identifiable {
    let now: Bool
    let start: Date?
    let last: Date?
    let pay: FinancePayday?
    /// Checking at the start, before the paycheck.
    let carried: Double
    let moneyIn: Double
    let out: Double
    let saved: Double
    /// Checking on the last day.
    let left: Double
    let rows: [FinanceRow]
    /// Each account on the last day, by id (what a card or loan owes):
    /// Bills' accounts after the period, as the computer's Accounts, paycheck by paycheck.
    var accounts: [String: Double] = [:]

    var id: String { "\(start?.timeIntervalSince1970 ?? 0)|\(now)" }

    enum CodingKeys: String, CodingKey {
        case now, start, last, pay, carried, out, saved, left, rows, accounts
        case moneyIn = "in"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        now = try c.decodeIfPresent(Bool.self, forKey: .now) ?? false
        start = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .start))
        last = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .last))
        pay = try c.decodeIfPresent(FinancePayday.self, forKey: .pay)
        carried = try c.decodeIfPresent(Double.self, forKey: .carried) ?? 0
        moneyIn = try c.decodeIfPresent(Double.self, forKey: .moneyIn) ?? 0
        out = try c.decodeIfPresent(Double.self, forKey: .out) ?? 0
        saved = try c.decodeIfPresent(Double.self, forKey: .saved) ?? 0
        left = try c.decodeIfPresent(Double.self, forKey: .left) ?? 0
        rows = try c.decodeIfPresent([FinanceRow].self, forKey: .rows) ?? []
        accounts = ((try? c.decodeIfPresent([String: Double].self, forKey: .accounts)) ?? nil) ?? [:]
    }
}

struct FinancePayday: Decodable, Sendable, Equatable {
    let date: Date?
    /// The day as the computer wrote it (YYYY-MM-DD), to match it exactly.
    let dateText: String?
    /// The earners' ids.
    let people: [String]
    /// Into checking.
    let amount: Double

    enum CodingKeys: String, CodingKey { case date, people, amount }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        dateText = try c.decodeIfPresent(String.self, forKey: .date)
        date = LocalDay.parse(dateText)
        people = try c.decodeIfPresent([String].self, forKey: .people) ?? []
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
    }
}

/// One payment on its day (`finance.Row`).
struct FinanceRow: Decodable, Sendable, Equatable, Identifiable {
    let date: Date?
    /// The day as the computer wrote it (YYYY-MM-DD).
    let dateText: String?
    let payment: String
    let amount: Double
    let estimate: Bool
    /// Between other accounts; checking isn't in it.
    let outside: Bool
    /// Money moved into checking from another account.
    let into: Bool
    /// Dated before today and still waiting: it comes today.
    let late: Bool
    /// Into savings, an investment or retirement: kept, not spent.
    let saved: Bool

    var id: String { "\(payment)|\(date?.timeIntervalSince1970 ?? 0)" }

    enum CodingKeys: String, CodingKey { case date, payment, amount, estimate, outside, into, late, saved }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        dateText = try c.decodeIfPresent(String.self, forKey: .date)
        date = LocalDay.parse(dateText)
        payment = try c.decodeIfPresent(String.self, forKey: .payment) ?? ""
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
        estimate = try c.decodeIfPresent(Bool.self, forKey: .estimate) ?? false
        outside = try c.decodeIfPresent(Bool.self, forKey: .outside) ?? false
        into = try c.decodeIfPresent(Bool.self, forKey: .into) ?? false
        late = try c.decodeIfPresent(Bool.self, forKey: .late) ?? false
        saved = try c.decodeIfPresent(Bool.self, forKey: .saved) ?? false
    }
}

/// How a checking figure was reached, row by row (`finance.Working`):
/// `start` on `from`, each step, and `result` on `date`. It's the
/// computer's own sum, so the phone shows it and adds nothing up itself.
struct FinanceWorking: Decodable, Sendable, Equatable {
    /// The day of the result, and the day the start is from (YYYY-MM-DD).
    let dateText: String
    let fromText: String
    let start: Double
    let steps: [FinanceStep]
    let result: Double

    var date: Date? { LocalDay.parse(dateText) }
    var from: Date? { LocalDay.parse(fromText) }
    /// The balance was typed in on the day of the result.
    var typedSameDay: Bool { !fromText.isEmpty && fromText == dateText }

    enum CodingKeys: String, CodingKey { case date, from, start, steps, result }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        dateText = try c.decodeIfPresent(String.self, forKey: .date) ?? ""
        fromText = try c.decodeIfPresent(String.self, forKey: .from) ?? ""
        start = try c.decodeIfPresent(Double.self, forKey: .start) ?? 0
        // At most a year of steps; a longer list is cut, never refused.
        steps = Array((try c.decodeIfPresent([FinanceStep].self, forKey: .steps) ?? []).prefix(2000))
        result = try c.decodeIfPresent(Double.self, forKey: .result) ?? 0
    }
}

/// One change to checking (`finance.Step`): a paycheck, a planned payment,
/// a transaction, or a stretch of interest, and checking after it.
struct FinanceStep: Decodable, Sendable, Equatable {
    let date: Date?
    let people: [String]
    let payment: String?
    let transaction: String?
    let name: String?
    let interest: Bool
    let amount: Double
    let after: Double

    enum CodingKeys: String, CodingKey { case date, people, payment, transaction, name, interest, amount, after }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        date = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .date))
        people = try c.decodeIfPresent([String].self, forKey: .people) ?? []
        payment = try c.decodeIfPresent(String.self, forKey: .payment)
        transaction = try c.decodeIfPresent(String.self, forKey: .transaction)
        name = try c.decodeIfPresent(String.self, forKey: .name)
        interest = try c.decodeIfPresent(Bool.self, forKey: .interest) ?? false
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
        after = try c.decodeIfPresent(Double.self, forKey: .after) ?? 0
    }
}

/// An amount on a day (`finance.Point`).
struct FinancePoint: Decodable, Sendable, Equatable {
    /// YYYY-MM-DD, as the computer wrote it.
    let dateText: String
    let amount: Double

    var date: Date? { LocalDay.parse(dateText) }

    enum CodingKeys: String, CodingKey { case date, amount }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        dateText = try c.decodeIfPresent(String.self, forKey: .date) ?? ""
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
    }
}

/// A fund or a company's shares an account holds (`finance.Holding`): how
/// many, what went in, and what they were worth when read, with that worth
/// on each day it was read.
struct FinanceHolding: Decodable, Sendable, Equatable {
    let symbol: String
    let name: String?
    let shares: Double
    let paid: Double
    let value: Double
    let history: [FinancePoint]

    var gain: Double { value - paid }
    var title: String {
        if let name, !name.isEmpty { return name }
        return symbol
    }

    enum CodingKeys: String, CodingKey { case symbol, name, shares, paid, value, history }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        symbol = try c.decode(String.self, forKey: .symbol)
        name = try c.decodeIfPresent(String.self, forKey: .name)
        shares = try c.decodeIfPresent(Double.self, forKey: .shares) ?? 0
        paid = try c.decodeIfPresent(Double.self, forKey: .paid) ?? 0
        value = try c.decodeIfPresent(Double.self, forKey: .value) ?? 0
        history = Array((((try? c.decodeIfPresent([FinancePoint].self, forKey: .history)) ?? nil) ?? []).suffix(800))
    }
}

/// The Investments card's figures, as the computer works them out
/// (web/src/finances/widgets/Investments.tsx): what's held, what went in,
/// the gain, and this month's change, with a line a holding and each
/// account's cash besides.
struct FinanceInvestments: Sendable {
    struct Line: Sendable, Equatable {
        let account: FinanceAccount
        /// Nil for the account's cash: what it holds besides its holdings.
        let holding: FinanceHolding?
        let cash: Double
    }

    /// Largest first, with their worth today.
    let accounts: [(account: FinanceAccount, worth: Double)]
    let lines: [Line]
    let total: Double
    let paid: Double
    let month: Double
    /// The first of this month, which `month` is counted from.
    let since: Date?

    var gain: Double { total - paid }
    var holdingCount: Int { lines.filter { $0.holding != nil }.count }

    /// "+24.4%", "−3.1%"; nil without what went in.
    static func share(_ gain: Double, of paid: Double) -> String? {
        guard abs(paid) >= 0.005 else { return nil }
        let percent = abs(gain / abs(paid) * 100)
        return "\(gain < 0 ? "−" : "+")\(percent.formatted(.number.precision(.fractionLength(1))))%"
    }
}

extension FinancesPlanView {
    /// An account's worth today, as the computer reads it for Net worth.
    func worth(of account: FinanceAccount) -> Double {
        let today = start[account.id] ?? account.balance ?? 0
        return account.isOwed ? -today : today
    }

    /// Its worth on a day: its last kept balance on or before it, else its first, else today's.
    func worth(of account: FinanceAccount, on day: String) -> Double {
        var at: Double?
        for point in account.history where point.dateText <= day { at = point.amount }
        guard let kept = at ?? account.history.first?.amount else { return worth(of: account) }
        return account.isOwed ? -kept : kept
    }

    /// The Investments card, or nil when no account holds anything read from Ghostfolio.
    var investments: FinanceInvestments? {
        let held = plan.accounts.filter { !$0.holdings.isEmpty }
            .map { (account: $0, worth: worth(of: $0)) }
            .sorted { $0.worth > $1.worth }
        guard !held.isEmpty else { return nil }
        var lines: [FinanceInvestments.Line] = []
        for (account, _) in held {
            let holdings = account.holdings.sorted { $0.value > $1.value }
            lines += holdings.map { FinanceInvestments.Line(account: account, holding: $0, cash: 0) }
            let cash = ((account.balance ?? 0) - holdings.reduce(0) { $0 + $1.value }) * 100
            let rounded = cash.rounded() / 100
            if rounded >= 0.01 { lines.append(FinanceInvestments.Line(account: account, holding: nil, cash: rounded)) }
        }
        let total = held.reduce(0) { $0 + $1.worth }
        let paid = lines.reduce(0) { $0 + ($1.holding?.paid ?? $1.cash) }
        // This month: from the first, by each account's kept balances.
        let first = todayText.count == 10 ? String(todayText.prefix(8)) + "01" : nil
        let month = first.map { day in held.reduce(0) { $0 + $1.worth - worth(of: $1.account, on: day) } } ?? 0
        return FinanceInvestments(accounts: held, lines: lines, total: total, paid: paid, month: month,
                                  since: first.flatMap(LocalDay.parse))
    }
}

// MARK: - The ledger (`finance.Ledger`, the `FinancesLedger` call)

/// What actually happened, as the household recorded it or brought it in.
struct FinanceLedger: Decodable, Sendable, Equatable {
    let transactions: [FinanceTransaction]

    enum CodingKeys: String, CodingKey { case transactions }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        transactions = try c.decodeIfPresent([FinanceTransaction].self, forKey: .transactions) ?? []
    }

    /// What a chart or total counts (Track from, `FinancePlan.trackFrom`): the
    /// transactions on or after that day, and any with no day. The ledger
    /// keeps every row; Transactions lists them all.
    static func counted(_ transactions: [FinanceTransaction], from day: String?) -> [FinanceTransaction] {
        guard let start = LocalDay.parse(day) else { return transactions }
        return transactions.filter { t in t.date.map { $0 >= start } ?? true }
    }

    /// Whether a chart draws the month holding `month`: none before Track from's.
    static func tracked(_ month: Date, from day: String?, calendar: Calendar = .current) -> Bool {
        guard let start = LocalDay.parse(day), let first = calendar.dateInterval(of: .month, for: start)?.start else { return true }
        return month >= first
    }

    /// A month's heading on Transactions: "No date", "March 2026", or, for a
    /// month before Track from's, "December 2025 · Not counted".
    static func sectionTitle(_ month: Date, trackFrom: String?, calendar: Calendar = .current) -> String {
        if month == .distantPast { return "No date" }
        let name = month.formatted(.dateTime.month(.wide).year())
        return tracked(month, from: trackFrom, calendar: calendar) ? name : name + " · Not counted"
    }

    /// Newest first, and by id when two share a day, so the order holds still.
    var newestFirst: [FinanceTransaction] {
        transactions.sorted { a, b in
            switch (a.date, b.date) {
            case let (x?, y?) where x != y: return x > y
            case (nil, _?): return false
            case (_?, nil): return true
            default: return a.id > b.id
            }
        }
    }
}

struct FinanceTransaction: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let date: Date?
    /// The plan's account it happened on, by id.
    let account: String
    /// Signed as the account sees it: money in is plus, money out minus.
    let amount: Double
    let payee: String
    /// The payee's logo picked by hand: a brand's key, or "none" for none.
    let institution: String?
    /// The planned payment it paid, by id.
    let payment: String?
    /// Said to pay no planned payment, though it looked like one.
    let notPlanned: Bool
    /// Paid more than its planned payment, and said to count all of it (a loan's extra).
    let extra: Bool
    let category: String
    let note: String
    /// For a transfer, the account the money went into.
    let to: String?
    let tags: [String]
    /// The receipt kept with it on the computer, by its file's name.
    let receipt: String?
    /// Divided across categories (changed only on the computer).
    let isSplit: Bool
    /// The first part's category, when it's divided: what its mark is coloured by.
    let splitCategory: String?
    /// Its parts, when it's divided: each part's category and amount, signed
    /// as the transaction is.
    let splits: [FinanceSplit]
    var hasReceipt: Bool { receipt != nil }
    /// Brought in from a bank's file and not looked over yet, by anyone (the computer's To review).
    let review: Bool

    enum CodingKeys: String, CodingKey { case id, date, account, amount, payee, institution, payment, notPlanned, extra, category, note, to, tags, receipt, splits, review }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        date = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .date))
        account = try c.decodeIfPresent(String.self, forKey: .account) ?? ""
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
        payee = try c.decodeIfPresent(String.self, forKey: .payee) ?? ""
        institution = try c.decodeIfPresent(String.self, forKey: .institution)
        payment = try c.decodeIfPresent(String.self, forKey: .payment).flatMap { $0.isEmpty ? nil : $0 }
        notPlanned = ((try? c.decodeIfPresent(Bool.self, forKey: .notPlanned)) ?? nil) ?? false
        extra = ((try? c.decodeIfPresent(Bool.self, forKey: .extra)) ?? nil) ?? false
        category = try c.decodeIfPresent(String.self, forKey: .category) ?? ""
        note = try c.decodeIfPresent(String.self, forKey: .note) ?? ""
        to = try c.decodeIfPresent(String.self, forKey: .to)
        tags = try c.decodeIfPresent([String].self, forKey: .tags) ?? []
        let name = try c.decodeIfPresent(String.self, forKey: .receipt) ?? ""
        receipt = ReceiptCodec.isValidName(name) ? name : nil
        review = ((try? c.decodeIfPresent(Bool.self, forKey: .review)) ?? nil) ?? false
        let splits = ((try? c.decodeIfPresent([JSONValue].self, forKey: .splits)) ?? nil) ?? []
        isSplit = !splits.isEmpty
        if case .string(let first)? = splits.first?["category"] { splitCategory = first } else { splitCategory = nil }
        self.splits = splits.compactMap { part in
            guard case .number(let amount)? = part["amount"] else { return nil }
            if case .string(let category)? = part["category"] { return FinanceSplit(category: category, amount: amount) }
            return FinanceSplit(category: "", amount: amount)
        }
    }

    /// Whether `text` is in the payee, the category, the note or a tag.
    func matches(_ text: String) -> Bool {
        let needle = text.trimmingCharacters(in: .whitespaces)
        guard !needle.isEmpty else { return true }
        return ([payee, category, note] + tags).contains { $0.localizedCaseInsensitiveContains(needle) }
    }
}

// MARK: - Budgets, goals and loans (parts of `finance.View`)

/// A budget made from what was spent (`finance.budgetIdeas`): its group's average a month lately, rounded up to ten.
struct FinanceBudgetIdea: Decodable, Sendable, Equatable, Identifiable {
    let category: String
    let amount: Double
    var id: String { category }
}

/// This month's spending no budget covers (`finance.BudgetRest`): Budgets' Everything else.
struct FinanceBudgetRest: Decodable, Sendable, Equatable {
    struct Spend: Decodable, Sendable, Equatable, Identifiable {
        /// "" for what has none.
        let category: String
        let spent: Double
        var id: String { category }
    }

    let start: Date?
    let spent: Double
    let categories: [Spend]

    enum CodingKeys: String, CodingKey { case start, spent, categories }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        start = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .start))
        spent = try c.decodeIfPresent(Double.self, forKey: .spent) ?? 0
        categories = try c.decodeIfPresent([Spend].self, forKey: .categories) ?? []
    }

    /// Whether there's anything to say.
    var isWorthShowing: Bool { spent > 0.005 }

    /// The transactions of one of its categories, this month.
    func transactionsFilter(_ category: String, calendar: Calendar = .current) -> TransactionFilter {
        var f = TransactionFilter()
        f.category = category
        if let start { f.month = calendar.dateInterval(of: .month, for: start)?.start }
        return f
    }
}

/// One budget this month or pay period (`finance.BudgetNow`).
struct FinanceBudget: Decodable, Sendable, Equatable, Identifiable {
    let category: String
    /// "month" or "paycheck".
    let per: String
    /// What it may take this time, including what rolled over.
    let amount: Double
    let spent: Double
    let left: Double
    /// What would be spent by today at an even pace.
    let pace: Double
    /// Its first and last day.
    let start: Date?
    let last: Date?
    /// What rolled over from last time, in the amount: plus what was left,
    /// minus how far over; 0 for a budget that doesn't roll over.
    let rolled: Double

    enum CodingKeys: String, CodingKey { case category, per, amount, spent, left, pace, start, last, rolled }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        category = try c.decode(String.self, forKey: .category)
        per = try c.decodeIfPresent(String.self, forKey: .per) ?? "month"
        amount = try c.decodeIfPresent(Double.self, forKey: .amount) ?? 0
        spent = try c.decodeIfPresent(Double.self, forKey: .spent) ?? 0
        left = try c.decodeIfPresent(Double.self, forKey: .left) ?? 0
        pace = try c.decodeIfPresent(Double.self, forKey: .pace) ?? 0
        start = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .start))
        last = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .last))
        rolled = try c.decodeIfPresent(Double.self, forKey: .rolled) ?? 0
    }

    var id: String { category }
    var isOver: Bool { spent > amount }
    var isAhead: Bool { spent > pace && !isOver }
    /// Spent, as a share of the budget, 0 to 1.
    var share: Double { amount > 0 ? min(max(spent / amount, 0), 1) : 0 }
    /// Where an even pace would be by today, as a share of the budget, 0 to 1
    /// (the line on its bar).
    var paceShare: Double { amount > 0 ? min(max(pace / amount, 0), 1) : 0 }

    /// "This month, to Nov 30", "This pay period, to Dec 3" (Budgets.tsx's line under the name).
    var periodWords: String {
        let period = per == "paycheck" ? "This pay period" : "This month"
        guard let last else { return period }
        return "\(period), to \(last.formatted(.dateTime.month(.abbreviated).day()))"
    }

    /// The transactions it counts, for Transactions: its category (or, for a
    /// group, its own categories), in its month; a pay period's in every
    /// month, as the computer's `show`.
    func transactionsFilter(calendar: Calendar = .current) -> TransactionFilter {
        var f = TransactionFilter()
        f.category = category
        if per != "paycheck", let start {
            f.month = calendar.dateInterval(of: .month, for: start)?.start
        }
        return f
    }

    /// What's left spread over its days to the end, today's included, and
    /// how many days that is (Budgets.tsx's `daily`); nil when nothing's
    /// left or it has ended.
    func perDay(today: Date?, calendar: Calendar = .current) -> (amount: Double, days: Int)? {
        guard left > 0.005, let today, let last else { return nil }
        let days = (calendar.dateComponents([.day], from: calendar.startOfDay(for: today), to: calendar.startOfDay(for: last)).day ?? -1) + 1
        guard days >= 1 else { return nil }
        return (left / Double(days), days)
    }
}

/// One goal today (`finance.GoalNow`).
struct FinanceGoal: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
    let target: Double
    let date: Date?
    let saved: Double
    let left: Double
    let needsMonth: Double
    let needsPaycheck: Double
    /// The month the pace reaches the target, nil when reached or at no pace.
    let reaches: Date?

    enum CodingKeys: String, CodingKey { case id, name, target, date, saved, left, needsMonth, needsPaycheck, reaches }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        target = try c.decodeIfPresent(Double.self, forKey: .target) ?? 0
        date = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .date))
        saved = try c.decodeIfPresent(Double.self, forKey: .saved) ?? 0
        left = try c.decodeIfPresent(Double.self, forKey: .left) ?? 0
        needsMonth = try c.decodeIfPresent(Double.self, forKey: .needsMonth) ?? 0
        needsPaycheck = try c.decodeIfPresent(Double.self, forKey: .needsPaycheck) ?? 0
        reaches = LocalDay.parseMonth(try c.decodeIfPresent(String.self, forKey: .reaches))
    }

    var share: Double { target > 0 ? min(max(saved / target, 0), 1) : 0 }
    var isReached: Bool { target > 0 && saved >= target }
}

/// A loan read down to zero at its rate and payments (`finance.Payoff`).
struct FinancePayoff: Decodable, Sendable, Equatable, Identifiable {
    let account: String
    let balance: Double
    /// The yearly rate, as a percentage.
    let rate: Double
    let monthly: Double
    let months: Int
    /// The month it's paid off.
    let paidOff: Date?
    /// Interest still to pay, at its rate, as paid.
    let interest: Double
    /// The payment doesn't keep up with the interest: never paid off at this pace.
    let never: Bool

    var id: String { account }

    enum CodingKeys: String, CodingKey { case account, balance, rate, monthly, months, date, interest, never }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        account = try c.decodeIfPresent(String.self, forKey: .account) ?? ""
        balance = try c.decodeIfPresent(Double.self, forKey: .balance) ?? 0
        rate = try c.decodeIfPresent(Double.self, forKey: .rate) ?? 0
        monthly = try c.decodeIfPresent(Double.self, forKey: .monthly) ?? 0
        months = try c.decodeIfPresent(Int.self, forKey: .months) ?? 0
        paidOff = LocalDay.parseMonth(try c.decodeIfPresent(String.self, forKey: .date))
        interest = try c.decodeIfPresent(Double.self, forKey: .interest) ?? 0
        never = try c.decodeIfPresent(Bool.self, forKey: .never) ?? false
    }
}

// MARK: - Net worth over time (Finances' home)

/// Net worth on a day, for the chart on Finances' home.
struct NetWorthPoint: Hashable, Sendable {
    let date: Date
    let value: Double
    /// Worked back before the first balance kept (Track from), not kept: drawn dashed.
    var estimated = false
}

extension FinancesPlanView {
    /// Net worth on each day an account's balance was kept, over the last
    /// `days` days, then today, oldest first; from each account's kept
    /// balances, as the computer draws its line.
    func netWorthSeries(days: Int) -> [NetWorthPoint] {
        worthSeries(days: days, of: plan.accounts)
    }

    /// What some accounts were worth together on each day one of their
    /// balances was kept, over the last `days`, then today.
    func worthSeries(days: Int, of accounts: [FinanceAccount]) -> [NetWorthPoint] {
        guard let today else { return [] }
        let from = today.addingTimeInterval(-Double(days) * 86_400)
        let kept = Set(accounts.flatMap { $0.history.map(\.dateText) })
            .filter { $0 < todayText }
            .compactMap { text -> (String, Date)? in
                guard let date = LocalDay.parse(text), date >= from else { return nil }
                return (text, date)
            }
            .sorted { $0.0 < $1.0 }
        var out = kept.map { pair in
            NetWorthPoint(date: pair.1, value: accounts.reduce(0) { $0 + worth(of: $1, on: pair.0) })
        }
        out.append(NetWorthPoint(date: today, value: accounts.reduce(0) { $0 + worth(of: $1) }))
        // Every account's (net worth), the days worked back before the first kept come first, dashed.
        if accounts.count == plan.accounts.count, !worthEstimated.isEmpty {
            let firstKept = kept.first?.0 ?? todayText
            let back = worthEstimated.compactMap { p -> NetWorthPoint? in
                guard p.dateText < firstKept, let date = p.date, date >= from else { return nil }
                return NetWorthPoint(date: date, value: p.amount, estimated: true)
            }
            out = back + out
        }
        return out
    }

    /// How net worth moved since the first of this month, or nil when no
    /// account has kept balances to tell.
    var netWorthThisMonth: Double? {
        guard todayText.count == 10, plan.accounts.contains(where: { !$0.history.isEmpty }) else { return nil }
        let first = String(todayText.prefix(8)) + "01"
        return plan.accounts.reduce(0) { $0 + worth(of: $1) - worth(of: $1, on: first) }
    }
}

// MARK: - Investments from Ghostfolio, read or added from the phone

/// A ticker Ghostfolio found for what was typed (`ghostfolio.Symbol`).
struct InvestmentSymbol: Decodable, Sendable, Hashable, Identifiable {
    let symbol: String
    let name: String
    let currency: String
    let dataSource: String

    var id: String { dataSource + ":" + symbol }
}

/// A ticker followed without owning it (finance.Watched): its price as last
/// read, and the day and price it was followed at.
struct FinanceWatched: Decodable, Sendable, Equatable, Identifiable {
    let symbol: String
    let name: String
    let currency: String?
    /// YYYY-MM-DD, as the computer wrote it.
    let sinceText: String
    let from: Double
    let price: Double
    let history: [FinancePoint]

    var id: String { symbol }
    var since: Date? { LocalDay.parse(sinceText) }

    /// How far its price has moved since it was followed (0.06 is 6% up); nil without a price then.
    var changeSince: Double? { from > 0 ? price / from - 1 : nil }

    enum CodingKeys: String, CodingKey { case symbol, name, currency, since, from, price, history }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        symbol = try c.decode(String.self, forKey: .symbol)
        name = ((try? c.decodeIfPresent(String.self, forKey: .name)) ?? nil) ?? ""
        currency = (try? c.decodeIfPresent(String.self, forKey: .currency)) ?? nil
        sinceText = ((try? c.decodeIfPresent(String.self, forKey: .since)) ?? nil) ?? ""
        from = ((try? c.decodeIfPresent(Double.self, forKey: .from)) ?? nil) ?? 0
        price = ((try? c.decodeIfPresent(Double.self, forKey: .price)) ?? nil) ?? 0
        history = Array((((try? c.decodeIfPresent([FinancePoint].self, forKey: .history)) ?? nil) ?? []).suffix(400))
    }
}

/// A buy or a sale to put into Ghostfolio (`ghostfolio.Add`).
struct InvestmentAdd: Sendable, Equatable {
    /// The plan's investment or retirement account, by id; or the name of a new one.
    var account: String?
    var newName: String?
    var symbol: InvestmentSymbol?
    var shares: Double
    var total: Double
    var date: Date
    var sold: Bool

    private var trimmedName: String { (newName ?? "").trimmingCharacters(in: .whitespacesAndNewlines) }

    /// What's wrong, as the computer would say it, before asking it; nil when it can be sent.
    func problem(now: Date = Date(), calendar: Calendar = .current) -> String? {
        if (account ?? "").isEmpty && trimmedName.isEmpty { return "Pick the account it's in, or name a new one." }
        guard let symbol, !symbol.symbol.isEmpty, !symbol.dataSource.isEmpty, !symbol.currency.isEmpty else {
            return "Pick what was bought from the list Ghostfolio finds."
        }
        if !(shares > 0) || !shares.isFinite { return "How many shares: more than 0." }
        if !(total >= 0) || !total.isFinite { return "What was paid: type it without a minus." }
        if calendar.startOfDay(for: date) > calendar.startOfDay(for: now) { return "The day is still to come: pick the day it was bought." }
        return nil
    }

    /// As the computer reads it, the day as YYYY-MM-DD here; nil without a symbol.
    func json(calendar: Calendar = .current) -> JSONValue? {
        guard let symbol else { return nil }
        let c = calendar.dateComponents([.year, .month, .day], from: date)
        let day = String(format: "%04d-%02d-%02d", c.year ?? 0, c.month ?? 0, c.day ?? 0)
        var o: [String: JSONValue] = [
            "symbol": .string(symbol.symbol), "dataSource": .string(symbol.dataSource), "currency": .string(symbol.currency),
            "shares": .number(shares), "total": .number(total), "date": .string(day),
        ]
        if !trimmedName.isEmpty {
            o["newName"] = .string(trimmedName)
        } else if let account {
            o["account"] = .string(account)
        }
        if sold { o["sold"] = .bool(true) }
        return .object(o)
    }
}

/// Ghostfolio read again (Read Now, or after a buy or sale is added): the
/// plan with what each account holds, and how much Ghostfolio has.
struct InvestmentsReadResult: Sendable {
    let read: FinancesRead
    /// Ghostfolio's accounts no account here matched.
    let unmatched: [String]
    /// How many accounts and holdings Ghostfolio has, matched or not.
    let accounts: Int
    let holdings: Int

    /// What it says, as the computer's Finances says it.
    func words(at time: Date = Date()) -> String {
        let t = time.formatted(date: .omitted, time: .shortened)
        func n(_ k: Int, _ one: String, _ many: String) -> String { "\(k) \(k == 1 ? one : many)" }
        let held = read.view.plan.accounts.filter { !$0.holdings.isEmpty }
        let count = held.reduce(0) { $0 + $1.holdings.count }
        if accounts == 0 {
            return "Signed in to Ghostfolio at \(t): it has no accounts yet. Add yours there, named as they are here, then Read Now."
        }
        if holdings == 0 {
            return "Signed in to Ghostfolio at \(t): its \(n(accounts, "account holds", "accounts hold")) nothing yet. Add a buy for each holding there, then Read Now."
        }
        return "Read from Ghostfolio at \(t): \(n(count, "holding", "holdings")) in \(n(held.count, "account", "accounts"))."
    }
}

// MARK: - Budgets in all (the top of the Budgets page)

/// The budgets together: what they may take, what's spent, and what's left.
struct BudgetsTotal: Equatable, Sendable {
    let amount: Double
    let spent: Double
    let left: Double
    /// About how much a day what's left allows until the month ends; nil
    /// when a budget goes by pay period (its days differ), or none is left.
    let perDay: Double?

    init(_ budgets: [FinanceBudget], today: Date?, calendar: Calendar = .current) {
        amount = budgets.reduce(0) { $0 + $1.amount }
        spent = budgets.reduce(0) { $0 + $1.spent }
        left = budgets.reduce(0) { $0 + $1.left }
        if let today, !budgets.isEmpty, budgets.allSatisfy({ $0.per == "month" }), left > 0,
           let days = calendar.range(of: .day, in: .month, for: today) {
            let remaining = days.count - calendar.component(.day, from: today) + 1
            perDay = remaining > 0 ? left / Double(remaining) : nil
        } else {
            perDay = nil
        }
    }

    /// Spent, as a share of all the budgets, 0 to 1.
    var share: Double { amount > 0 ? min(max(spent / amount, 0), 1) : 0 }
    var isOver: Bool { spent > amount }
}

// MARK: - Accounts by kind (the Accounts page)

/// Accounts of one sort together, with what they hold (or owe) in all.
struct AccountGroup: Identifiable, Sendable, Equatable {
    let title: String
    let accounts: [FinanceAccount]
    /// What they hold, or for cards and loans what they owe, as a positive amount.
    let total: Double
    let owed: Bool
    var id: String { title }
}

extension FinancesPlanView {
    /// Cash, cards, investments, loans, then property and the rest, each
    /// sorted by name; a sort with no accounts is left out.
    var accountGroups: [AccountGroup] {
        let sorts: [(String, Set<String>, Bool)] = [
            ("Cash", ["checking", "savings"], false),
            ("Credit Cards", ["card"], true),
            ("Investments", ["investment", "retirement"], false),
            ("Loans", ["loan"], true),
            ("Property and Other", ["home", "car", "collectible", "other"], false),
        ]
        let known = sorts.reduce(into: Set<String>()) { $0.formUnion($1.1) }
        return sorts.compactMap { title, kinds, owed in
            let accounts = plan.accounts
                .filter { kinds.contains($0.kind) || (title == "Property and Other" && !known.contains($0.kind)) }
                .sorted { ($0.kindOrder, $0.name.localizedLowercase) < ($1.kindOrder, $1.name.localizedLowercase) }
            guard !accounts.isEmpty else { return nil }
            return AccountGroup(title: title, accounts: accounts, total: accounts.reduce(0) { $0 + (start[$1.id] ?? 0) }, owed: owed)
        }
    }

    /// What the household has, before what it owes.
    var assets: Double { plan.accounts.filter { !$0.isOwed }.reduce(0) { $0 + (start[$1.id] ?? 0) } }
    /// What it owes on cards and loans.
    var liabilities: Double { plan.accounts.filter(\.isOwed).reduce(0) { $0 + (start[$1.id] ?? 0) } }
}

// MARK: - Recurring (the Recurring page)

/// How often a payment comes (`finance.Schedule`).
struct FinanceSchedule: Decodable, Sendable, Equatable {
    /// once, week, 2 weeks, twice a month, month, 3 months, year, paycheck.
    let every: String
    let start: String?
    /// Its last day, for one that ends (a lease): none after it (`Schedule.Until`).
    var until: String? = nil
    /// Twice a month: its second day of the month.
    var day2: Int? = nil
    /// With each paycheck: whose (an earner's id); none for every one into checking.
    var person: String? = nil

    /// "until Jan 15, 2027", or "ended Jan 15, 2027" once it has; nil for one that goes on.
    func endWords(today: String) -> String? {
        guard let until, !until.isEmpty, every != "once", let day = LocalDay.parse(until) else { return nil }
        let words = day.formatted(.dateTime.month(.abbreviated).day().year())
        return (until < today ? "ended " : "until ") + words
    }

    /// How many times a month it comes now: none once it has ended.
    func timesAMonth(today: String) -> Double? {
        if let until, !until.isEmpty, until < today { return 0 }
        return perMonth
    }

    /// "Monthly", "Every 2 weeks", "Each paycheck".
    var words: String {
        switch every {
        case "week": "Weekly"
        case "2 weeks": "Every 2 weeks"
        case "twice a month": "Twice a month"
        case "month": "Monthly"
        case "2 months", "3 months", "4 months", "6 months", "2 years": "Every \(every)"
        case "year": "Yearly"
        case "paycheck": "Each paycheck"
        case "once": "Once"
        default: every.capitalized
        }
    }

    /// How many times a month it comes, on average; nil when it can't be
    /// said (once, or with each paycheck, whose count varies).
    var perMonth: Double? {
        switch every {
        case "week": 52.0 / 12
        case "2 weeks": 26.0 / 12
        case "twice a month": 2
        case "month": 1
        case "2 months": 1.0 / 2
        case "3 months": 1.0 / 3
        case "4 months": 1.0 / 4
        case "6 months": 1.0 / 6
        case "year": 1.0 / 12
        case "2 years": 1.0 / 24
        default: nil
        }
    }
}

/// A payment that repeats, with when it next comes and about what it costs a month.
struct RecurringItem: Identifiable, Sendable, Equatable {
    enum Sort: Int, Sendable, CaseIterable {
        case moneyIn, subscriptions, bills, cards, savings

        var title: String {
            switch self {
            case .moneyIn: "Coming In"
            case .subscriptions: "Subscriptions"
            case .bills: "Bills"
            case .cards: "Card Payments"
            case .savings: "Savings and Transfers"
            }
        }
    }

    let payment: FinancePayment
    let sort: Sort
    /// When it next comes, from the pay periods ahead; nil past them.
    let next: Date?
    /// About what it costs (or brings in) a month; nil when that can't be said.
    let monthly: Double?
    var id: String { payment.id }
}

extension FinancesPlanView {
    /// Every payment that repeats (not one-offs), in sorts: money in,
    /// subscriptions, bills, card payments, then savings and transfers,
    /// each soonest first.
    var recurring: [RecurringItem] {
        let today = todayText
        var nextOf: [String: Date] = [:]
        for period in periods {
            for row in period.rows where (row.dateText ?? "") >= today && nextOf[row.payment] == nil {
                if let date = row.date { nextOf[row.payment] = date }
            }
        }
        let items = plan.payments.compactMap { p -> RecurringItem? in
            guard let schedule = p.schedule, schedule.every != "once" else { return nil }
            let sort: RecurringItem.Sort =
                !(p.payer ?? "").isEmpty ? .moneyIn
                : !(p.card ?? "").isEmpty ? .cards
                : !(p.to ?? "").isEmpty ? .savings
                : (p.kind == "subscriptions" || p.kind == "subscription") ? .subscriptions
                : .bills
            let monthly: Double? = (p.card ?? "").isEmpty ? schedule.timesAMonth(today: today).flatMap { f in p.amount.map { $0 * f } } : nil
            return RecurringItem(payment: p, sort: sort, next: nextOf[p.id], monthly: monthly)
        }
        return items.sorted {
            if $0.sort != $1.sort { return $0.sort.rawValue < $1.sort.rawValue }
            switch ($0.next, $1.next) {
            case let (a?, b?) where a != b: return a < b
            case (_?, nil): return true
            case (nil, _?): return false
            default: return $0.payment.name.localizedLowercase < $1.payment.name.localizedLowercase
            }
        }
    }

    /// About what the bills and subscriptions cost a month, all told (not
    /// money in, card payoffs, or moving money to the household's own accounts).
    var recurringPerMonth: Double {
        recurring.filter { $0.sort == .bills || $0.sort == .subscriptions }.reduce(0) { $0 + ($1.monthly ?? 0) }
    }
}

// MARK: - Spending (the Spending page)

/// One part of a divided transaction.
struct FinanceSplit: Sendable, Equatable {
    let category: String
    let amount: Double
}

/// What went to one category in a month.
struct SpendingCategory: Identifiable, Sendable, Equatable {
    /// The category, or its parent when it has one: "Uncategorized" for none.
    let name: String
    let spent: Double
    var id: String { name }
}

/// All that was spent in one month.
struct SpendingMonth: Identifiable, Sendable, Equatable {
    /// The month's first day.
    let month: Date
    let total: Double
    var id: Date { month }
}

/// What was spent, from the ledger as it is: money out by category,
/// refunds netted against their category, never money moved between the
/// household's own accounts nor money coming in (an income category, or a
/// category that only took money in).
enum Spending {
    static let uncategorized = "Uncategorized"

    /// What each category took in the month holding `month`, largest first.
    static func byCategory(_ transactions: [FinanceTransaction], in month: Date, categories: [FinanceCategory],
                           calendar: Calendar = .current) -> [SpendingCategory] {
        guard let range = calendar.dateInterval(of: .month, for: month) else { return [] }
        var net: [String: Double] = [:]
        for t in transactions where (t.to ?? "").isEmpty {
            guard let date = t.date, range.contains(date) else { continue }
            let parts = t.splits.isEmpty ? [FinanceSplit(category: t.category, amount: t.amount)] : t.splits
            for part in parts {
                let name = top(part.category, in: categories)
                if isIncome(name, in: categories) { continue }
                net[name, default: 0] -= part.amount
            }
        }
        return net.filter { $0.value >= 0.005 }
            .map { SpendingCategory(name: $0.key, spent: $0.value) }
            .sorted { $0.spent != $1.spent ? $0.spent > $1.spent : $0.name < $1.name }
    }

    /// The `count` months up to the one holding `month`, oldest first.
    static func months(_ transactions: [FinanceTransaction], ending month: Date, count: Int, categories: [FinanceCategory],
                       calendar: Calendar = .current) -> [SpendingMonth] {
        guard let last = calendar.dateInterval(of: .month, for: month)?.start else { return [] }
        return (0..<max(count, 0)).reversed().compactMap { back in
            guard let start = calendar.date(byAdding: .month, value: -back, to: last) else { return nil }
            let total = byCategory(transactions, in: start, categories: categories, calendar: calendar).reduce(0) { $0 + $1.spent }
            return SpendingMonth(month: start, total: total)
        }
    }

    /// The transactions that went to `category` (or one under it) in the month holding `month`, newest first.
    static func transactions(_ transactions: [FinanceTransaction], in category: String, month: Date, categories: [FinanceCategory],
                             calendar: Calendar = .current) -> [FinanceTransaction] {
        guard let range = calendar.dateInterval(of: .month, for: month) else { return [] }
        return transactions.filter { t in
            guard (t.to ?? "").isEmpty, let date = t.date, range.contains(date) else { return false }
            let names = t.splits.isEmpty ? [t.category] : t.splits.map(\.category)
            return names.contains { top($0, in: categories) == category }
        }
        .sorted { ($0.date ?? .distantPast) > ($1.date ?? .distantPast) }
    }

    /// A category's top: its parent when it has one.
    static func top(_ name: String, in categories: [FinanceCategory]) -> String {
        let trimmed = name.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty else { return uncategorized }
        if let c = categories.first(where: { $0.name.lowercased() == trimmed.lowercased() }), let parent = c.parent, !parent.isEmpty {
            return parent
        }
        return trimmed
    }

    static func isIncome(_ name: String, in categories: [FinanceCategory]) -> Bool {
        if let c = categories.first(where: { $0.name.lowercased() == name.lowercased() }) { return c.income ?? false }
        return name.lowercased() == "income"
    }
}

/// A card of the Collection (`finance.Collected`): kept in a collectible
/// account whose worth is what its cards are, so it counts in net worth.
struct FinanceCollected: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let account: String
    let name: String
    let set: String?
    let number: String?
    let grade: String?
    /// How many are kept (1 when the computer leaves it out).
    let count: Int
    /// What one cost, and what one is worth now.
    let paid: Double
    let price: Double
    /// YYYY-MM-DD, as the computer wrote them.
    let paidOnText: String?
    let priceOnText: String?
    /// Kept at the household's own price: never looked up.
    let typed: Bool
    /// TCGdex's id for it, once Update Prices found it.
    let ref: String?
    /// Its picture's name on the computer (FinancesCardPicture).
    let picture: String?

    var worth: Double { price * Double(max(1, count)) }
    var paidTotal: Double { paid * Double(max(1, count)) }
    var priceOn: Date? { priceOnText.flatMap(LocalDay.parse) }

    /// Its printing, condition and how many, as one line: "Set A · 4/102 · Near Mint · ×2".
    var line: String {
        let parts = [set, number, grade, count > 1 ? "×\(count)" : nil].compactMap { part -> String? in
            guard let part, !part.isEmpty else { return nil }
            return part
        }
        return parts.isEmpty ? "A card" : parts.joined(separator: " · ")
    }

    enum CodingKeys: String, CodingKey { case id, account, name, set, number, grade, count, paid, price, paidOn, priceOn, typed, ref, picture }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        account = try c.decodeIfPresent(String.self, forKey: .account) ?? ""
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? ""
        set = try c.decodeIfPresent(String.self, forKey: .set)
        number = try c.decodeIfPresent(String.self, forKey: .number)
        grade = try c.decodeIfPresent(String.self, forKey: .grade)
        count = max(1, try c.decodeIfPresent(Int.self, forKey: .count) ?? 1)
        paid = try c.decodeIfPresent(Double.self, forKey: .paid) ?? 0
        price = try c.decodeIfPresent(Double.self, forKey: .price) ?? 0
        paidOnText = try c.decodeIfPresent(String.self, forKey: .paidOn)
        priceOnText = try c.decodeIfPresent(String.self, forKey: .priceOn)
        typed = try c.decodeIfPresent(Bool.self, forKey: .typed) ?? false
        ref = try c.decodeIfPresent(String.self, forKey: .ref)
        picture = try c.decodeIfPresent(String.self, forKey: .picture)
    }

    /// The gain on what was paid, as a share (0.94 is 94% up); nil when nothing was paid.
    static func gain(worth: Double, paid: Double) -> Double? { paid > 0.005 ? worth / paid - 1 : nil }

    /// A picture's bytes from the data URL the computer sends (a JPEG, PNG
    /// or WebP); nil for anything else.
    nonisolated static func pictureData(_ dataURL: String) -> Data? {
        for kind in ["jpeg", "png", "webp"] {
            let head = "data:image/\(kind);base64,"
            if dataURL.hasPrefix(head) { return Data(base64Encoded: String(dataURL.dropFirst(head.count))) }
        }
        return nil
    }
}

/// What Update Prices did (`cardprice.Result`), to say under the Collection.
struct CardPricesRead: Decodable, Sendable, Equatable {
    let updated: Int
    let kept: Int
    let notFound: [String]
    let unclear: [String]
    let unpriced: [String]

    enum CodingKeys: String, CodingKey { case updated, kept, notFound, unclear, unpriced }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        updated = try c.decodeIfPresent(Int.self, forKey: .updated) ?? 0
        kept = try c.decodeIfPresent(Int.self, forKey: .kept) ?? 0
        notFound = try c.decodeIfPresent([String].self, forKey: .notFound) ?? []
        unclear = try c.decodeIfPresent([String].self, forKey: .unclear) ?? []
        unpriced = try c.decodeIfPresent([String].self, forKey: .unpriced) ?? []
    }

    /// In words, as the computer says it.
    var words: String {
        [
            updated == 0 ? "No price changed." : "Updated \(updated == 1 ? "1 card" : "\(updated) cards") from TCGplayer's prices.",
            notFound.isEmpty ? nil : "Not found: \(notFound.joined(separator: ", ")) (check its name and number).",
            unclear.isEmpty ? nil : "More than one printing: \(unclear.joined(separator: ", ")) (add its set).",
            unpriced.isEmpty ? nil : "No TCGplayer price yet: \(unpriced.joined(separator: ", ")).",
            kept == 0 ? nil : "\(kept == 1 ? "1 card keeps" : "\(kept) cards keep") your own price.",
        ].compactMap { $0 }.joined(separator: " ")
    }
}
