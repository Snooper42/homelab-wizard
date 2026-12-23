import CoreGraphics
import Foundation
import ImageIO
import SwiftUI
import Testing
@testable import HomelabClient

@Suite("Finances")
struct FinancesTests {
    @Test func levels() {
        #expect(FinancesLevel(nil) == .none)
        #expect(FinancesLevel("") == .none)
        #expect(FinancesLevel("card") >= .card)
        #expect(FinancesLevel("VIEW") == .view)
        #expect(FinancesLevel("edit") > .view)
        #expect(FinancesLevel("admin") == .none) // unknown: nothing
    }

    @Test func moneyCard() throws {
        let card = try JSONDecoder.homelab().decode(MoneyCard.self, from: Data(#"""
        {"payday":"2026-11-13","who":["Sam",""],"left":412.5,"bills":[{"name":"Rent","date":"2026-11-15","amount":1200}],"currency":"eur"}
        """#.utf8))
        #expect(card.payday != nil)
        #expect(card.who == ["Sam"])
        #expect(card.bills.first?.amount == 1200)
        #expect(card.currency == "EUR")
        #expect(!card.hidden)
    }

    @Test func hiddenAndNoPayday() throws {
        let card = try JSONDecoder.homelab().decode(MoneyCard.self, from: Data(#"{"left":0,"bills":[],"hidden":true,"currency":"€"}"#.utf8))
        #expect(card.payday == nil && card.hidden)
        #expect(card.currency == "USD")
    }

    @Test func localDays() {
        #expect(LocalDay.parse("2026-11-05") != nil)
        #expect(LocalDay.parse("2026-13-01") == nil)
        #expect(LocalDay.parse("soon") == nil)
        #expect(LocalDay.parse(nil) == nil)
    }
}

@Suite("Finances plan")
struct FinancesPlanTests {
    private let json = #"""
    {"today":"2026-11-05","checking":"chk","typed":"2026-11-01",
     "start":{"chk":2400,"sav":10000,"visa":350,"car":8000},
     "since":[],"paydays":[],"days":[],"worth":[],"next":{},"categories":[],
     "plan":{"people":[{"id":"p1","name":"Sam","schedule":{},"net":3000}],
             "accounts":[{"id":"chk","name":"Everyday","kind":"checking","balance":2400},
                         {"id":"sav","name":"Rainy day","kind":"savings","balance":10000},
                         {"id":"visa","name":"Visa","kind":"card","balance":350},
                         {"id":"car","name":"Car loan","kind":"loan","balance":8000}],
             "payments":[{"id":"rent","name":"Rent","amount":1200,"schedule":{}}],
             "cushion":500,"currency":"usd","hideAmounts":true,"logos":{"x":"data:image/png;base64,AAAA"}},
     "periods":[{"now":true,"start":"2026-11-05","last":"2026-11-12","carried":2400,"in":0,"out":1200,"saved":0,"left":400,
                 "rows":[{"date":"2026-11-10","payment":"rent","amount":1200,"after":1200,"estimate":true}],"accounts":{}},
                {"now":false,"start":"2026-11-13","last":"2026-11-26","pay":{"date":"2026-11-13","people":["p1"],"amount":3000},
                 "carried":400,"in":3000,"out":0,"saved":0,"left":3400,"rows":[],"accounts":{}}],
     "readOnly":true}
    """#

    @Test func decodesTheViewTheComputerSends() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        #expect(view.readOnly)
        #expect(view.plan.hideAmounts)
        #expect(view.plan.currency == "USD")
        #expect(view.periods.count == 2)
        #expect(view.periods[0].now && view.periods[0].left == 400)
        #expect(view.periods[0].rows.first?.estimate == true)
        #expect(view.periods[1].moneyIn == 3000)
        #expect(view.person("p1") == "Sam")
        #expect(view.payment("rent")?.name == "Rent")
    }

    /// A card paid off with each paycheck is a payment "card:<its account>" in
    /// the computer's view, made from the card (money.ts's allPayments), not
    /// one in the plan's list: named for the card, with its logo, as the
    /// computer shows it.
    @Test func aCardPaidOffIsNamedForTheCard() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        let payoff = try #require(view.payment("card:visa"))
        #expect(payoff.name == "Visa" && payoff.card == "visa" && payoff.kind == "cards")
        #expect(!payoff.canChangeAmount)
        #expect(view.paymentTitle("card:visa") == "Visa")
        // Only a card: not checking, not an account that isn't there.
        #expect(view.payment("card:chk") == nil && view.payment("card:nope") == nil)
    }

    /// A payment that ends (a lease, Jan 2024 to Jan 2027), as the computer's
    /// Schedule.Until: said on Recurring, and nothing a month once it has.
    @Test func aPaymentThatEnds() throws {
        let lease = try JSONDecoder.homelab().decode(FinanceSchedule.self, from: Data(#"{"every":"month","start":"2024-01-15","until":"2027-01-15"}"#.utf8))
        #expect(lease.until == "2027-01-15")
        #expect(lease.endWords(today: "2026-11-16") == "until Jan 15, 2027")
        #expect(lease.timesAMonth(today: "2026-11-16") == 1)
        #expect(lease.endWords(today: "2027-02-01") == "ended Jan 15, 2027")
        #expect(lease.timesAMonth(today: "2027-02-01") == 0)
        let goesOn = FinanceSchedule(every: "month", start: "2024-01-15")
        #expect(goesOn.endWords(today: "2026-11-16") == nil && goesOn.timesAMonth(today: "2026-11-16") == 1)
    }

    /// Track from: the days the computer worked
    /// back before the first balance kept (View.WorthEstimated) come first
    /// in net worth's line, marked so the chart draws them dashed.
    @Test func netWorthWorkedBackComesFirst() throws {
        let json = #"""
        {"today":"2026-06-01","checking":"chk","start":{"chk":1200},"periods":[],
         "plan":{"accounts":[{"id":"chk","name":"Checking","kind":"checking","balance":1200,
                              "history":[{"date":"2026-05-20","amount":1100}]}],"payments":[],"people":[]},
         "worthEstimated":[{"date":"2026-05-18","amount":900},{"date":"2026-05-19","amount":1000},{"date":"2026-05-21","amount":5}]}
        """#
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        let line = view.netWorthSeries(days: 30)
        // Worked back on the 18th and 19th; the kept balance on the 20th; today. One dated after the first kept isn't.
        #expect(line.map(\.value) == [900, 1000, 1100, 1200])
        #expect(line.map(\.estimated) == [true, true, false, false])
        // Before the range picked: none.
        #expect(view.netWorthSeries(days: 12).allSatisfy { !$0.estimated })
    }

    /// Track from: the charts count no
    /// transaction dated before it, and draw no month before its, though
    /// the ledger keeps every row. Made-up figures.
    @Test func trackFromLeavesOutWhatCameBefore() throws {
        let plan = try JSONDecoder.homelab().decode(FinancePlan.self, from: Data(#"{"accounts":[],"payments":[],"people":[],"trackFrom":"2026-01-01"}"#.utf8))
        #expect(plan.trackFrom == "2026-01-01")
        let ledger = try JSONDecoder.homelab().decode(FinanceLedger.self, from: Data(#"""
        {"transactions":[{"id":"a","date":"2025-12-31","account":"card","amount":-80,"payee":"Groceries"},
                         {"id":"b","date":"2026-01-01","account":"card","amount":-20,"payee":"Coffee"},
                         {"id":"c","date":"2026-01-15","account":"chk","amount":2000,"payee":"Paycheck"}]}
        """#.utf8))
        #expect(FinanceLedger.counted(ledger.transactions, from: plan.trackFrom).map(\.id) == ["b", "c"])
        #expect(FinanceLedger.counted(ledger.transactions, from: nil).count == 3)
        #expect(ledger.transactions.count == 3)
        let december = try #require(LocalDay.parse("2025-12-01")), january = try #require(LocalDay.parse("2026-01-01"))
        #expect(!FinanceLedger.tracked(december, from: plan.trackFrom) && FinanceLedger.tracked(january, from: plan.trackFrom))
        #expect(FinanceLedger.tracked(december, from: nil))
        // Cash Flow from it: January only has money in and out; December none.
        let months = CashFlow.months(FinanceLedger.counted(ledger.transactions, from: plan.trackFrom), ending: january, count: 2, categories: [])
        #expect(months.map(\.spent) == [0, 20] && months.map(\.income) == [0, 2000])
        // A day that isn't one counts everything.
        let odd = try JSONDecoder.homelab().decode(FinancePlan.self, from: Data(#"{"trackFrom":"soon"}"#.utf8))
        #expect(odd.trackFrom == nil)
    }

    /// Cash Flow's Each Month draws its bars by month name, one category a
    /// month, so every month, the last too, has its name (main's pictures,
    /// Nov 16: October, the month shown, had none on a date axis).
    @Test func eachMonthIsNamedByItsKey() throws {
        let calendar = Calendar(identifier: .gregorian)
        let oct = try #require(calendar.date(from: DateComponents(year: 2026, month: 10, day: 1, hour: 12)))
        let jan = try #require(calendar.date(from: DateComponents(year: 2027, month: 1, day: 1, hour: 12)))
        #expect(CashFlow.key(oct, calendar: calendar) == "2026-10")
        #expect(CashFlow.key(jan, calendar: calendar) == "2027-01")
        #expect(CashFlow.label("2026-10") == "Oct")
        #expect(CashFlow.label("soon") == "soon")
    }

    @Test func netWorthSubtractsWhatIsOwed() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        // 2400 + 10000 − 350 (card) − 8000 (loan)
        #expect(view.netWorth == 4050)
    }
}

@Suite("Ledger")
struct LedgerTests {
    private let json = #"""
    {"transactions":[
      {"id":"a","date":"2026-10-30","account":"chk","amount":-12.99,"payee":"Netflix","category":"Streaming","tags":["tv"]},
      {"id":"c","date":"2026-11-02","account":"chk","amount":3000,"payee":"Sam's paycheck","category":"Paycheck"},
      {"id":"b","date":"2026-11-02","account":"chk","amount":-500,"to":"sav","payee":"","note":"rainy day","receipt":"0123456789abcdef0123456789abcdef.jpg"},
      {"id":"d","date":"2026-10-01","account":"chk","amount":-1,"payee":"Odd","receipt":"../../.env"}
    ],"rev":"x"}
    """#

    @Test func newestFirstStable() throws {
        let ledger = try JSONDecoder.homelab().decode(FinanceLedger.self, from: Data(json.utf8))
        #expect(ledger.newestFirst.map(\.id) == ["c", "b", "a", "d"])
        // Named as the computer names them (internal/finance/receipts.go): 32 hex characters.
        #expect(ledger.transactions.first { $0.id == "b" }?.hasReceipt == true)
        // Any other name reads as no receipt, so it's never asked for.
        #expect(ledger.transactions.first { $0.id == "d" }?.hasReceipt == false)
        #expect(ledger.transactions.first { $0.id == "b" }?.to == "sav")
    }

    @Test func search() throws {
        let ledger = try JSONDecoder.homelab().decode(FinanceLedger.self, from: Data(json.utf8))
        #expect(ledger.transactions.filter { $0.matches("TV") }.map(\.id) == ["a"])
        #expect(ledger.transactions.filter { $0.matches("rainy") }.map(\.id) == ["b"])
        // A blank search matches every transaction.
        #expect(ledger.transactions.filter { $0.matches(" ") }.count == ledger.transactions.count)
    }

    @Test func nullTransactions() throws {
        let ledger = try JSONDecoder.homelab().decode(FinanceLedger.self, from: Data(#"{"transactions":null}"#.utf8))
        #expect(ledger.transactions.isEmpty)
    }
}

@Suite("Budgets, goals, loans")
struct FinanceExtrasTests {
    @Test func decodeExtras() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"today":"2026-11-05","plan":{"people":[],"accounts":[],"payments":[],"cushion":0},"periods":[],
         "budgets":[{"category":"Groceries","per":"month","start":"2026-11-01","last":"2026-11-30","amount":600,"spent":250,"left":350,"pace":100}],
         "unbudgeted":{"start":"2026-11-01","last":"2026-11-30","spent":42.5,"categories":[{"category":"Pets","spent":40},{"category":"","spent":2.5}]},
         "goals":[{"id":"g","name":"Holiday","target":2000,"date":"2027-06-01","saved":500,"left":1500,"needsMonth":214.29,"reaches":"2027-04"}],
         "loans":[{"account":"car","balance":8000,"rate":4.9,"monthly":250,"months":36,"date":"2029-11","interest":600,"path":[1,2]}]}
        """#.utf8))
        #expect(view.budgets.first?.isAhead == true)
        #expect(view.budgets.first?.share == 250.0 / 600.0)
        // What no budget covers, and one of its categories' transactions this month.
        let rest = try #require(view.unbudgeted)
        #expect(rest.isWorthShowing && rest.categories.map(\.category) == ["Pets", ""])
        #expect(rest.transactionsFilter("Pets").category == "Pets" && rest.transactionsFilter("Pets").month != nil)
        #expect(view.goals.first?.reaches != nil && view.goals.first?.isReached == false)
        #expect(view.loans.first?.paidOff != nil && view.loans.first?.never == false)
    }

    @Test func aBadExtraCostsOnlyItself() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"plan":{"people":[],"accounts":[],"payments":[],"cushion":0},"periods":[],"goals":[{"name":"no id"}]}
        """#.utf8))
        #expect(view.goals.isEmpty)
    }

    @Test func months() {
        #expect(LocalDay.parseMonth("2027-04") != nil)
        #expect(LocalDay.parseMonth("2027") == nil)
        #expect(LocalDay.parseMonth(nil) == nil)
    }
}

@Suite("Editing the Finances plan")
struct FinancePlanEditTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"abc123","updated":"2026-10-01","cushion":500,"logos":{"chase":"data:image/png;base64,AAAA"},
     "accounts":[{"id":"chk","name":"Everyday","kind":"checking","balance":2400,"updated":"2026-10-01","history":[{"date":"2026-10-01","annual":2400}]},
                 {"id":"visa","name":"Visa","kind":"card","balance":350,"pending":20,"paidEach":true}],
     "payments":[{"id":"rent","name":"Rent","amount":1200,"schedule":{"every":"month","day":1}}]}
    """#.utf8))

    @Test func setsOnlyTheBalanceAndTheDays() throws {
        let edited = try #require(FinancePlanEdit.settingBalance(of: "visa", to: 412.346, today: "2026-11-05", in: plan))
        guard case .array(let accounts)? = edited["accounts"] else { Issue.record("no accounts"); return }
        #expect(accounts[1]["balance"] == .number(412.35))
        #expect(accounts[1]["updated"] == .string("2026-11-05"))
        #expect(accounts[1]["pending"] == .number(20))      // untouched
        #expect(accounts[1]["paidEach"] == .bool(true))     // untouched
        #expect(accounts[0] == plan["accounts"].flatMap { if case .array(let a) = $0 { return a[0] } else { return nil } })
        #expect(edited["updated"] == .string("2026-11-05"))
        // Everything the phone doesn't show goes back as it came, the rev included.
        #expect(edited["rev"] == .string("abc123"))
        #expect(edited["logos"] == plan["logos"])
        #expect(edited["payments"] == plan["payments"])
        #expect(edited["cushion"] == plan["cushion"])
    }

    @Test func refusesWhatItCannotSave() {
        #expect(FinancePlanEdit.settingBalance(of: "nope", to: 1, today: "2026-11-05", in: plan) == nil)
        #expect(FinancePlanEdit.settingBalance(of: "chk", to: .infinity, today: "2026-11-05", in: plan) == nil)
        #expect(FinancePlanEdit.settingBalance(of: "chk", to: .nan, today: "2026-11-05", in: plan) == nil)
        #expect(FinancePlanEdit.settingBalance(of: "chk", to: 2e12, today: "2026-11-05", in: plan) == nil)
        #expect(FinancePlanEdit.settingBalance(of: "chk", to: 1, today: "today", in: plan) == nil)
        #expect(FinancePlanEdit.settingBalance(of: "chk", to: 1, today: "2026-11-05", in: .array([])) == nil)
    }

    @Test func parsesAmountsAsTyped() {
        let us = Locale(identifier: "en_US")
        #expect(FinancePlanEdit.parseAmount("1,234.56", locale: us) == 1234.56)
        #expect(FinancePlanEdit.parseAmount("$1,200", locale: us) == 1200)
        #expect(FinancePlanEdit.parseAmount("-35.10", locale: us) == -35.1)
        #expect(FinancePlanEdit.parseAmount("abc", locale: us) == nil)
        #expect(FinancePlanEdit.parseAmount("", locale: us) == nil)
        #expect(FinancePlanEdit.parseAmount("1.234,56", locale: Locale(identifier: "de_DE")) == 1234.56)
    }

    @Test func today() {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        #expect(FinancePlanEdit.todayString(GoTime.parse("2026-11-05T23:30:00Z")!, calendar: calendar) == "2026-11-05")
    }

    @Test func rawPlanRoundTripsThroughJSON() throws {
        let encoded = try JSONEncoder().encode(plan)
        let back = try JSONDecoder().decode(JSONValue.self, from: encoded)
        #expect(back == plan)
    }
}

@Suite("Adding a transaction")
struct LedgerEditTests {
    private let ledger = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r9","transactions":[{"id":"t1","date":"2026-11-01","account":"chk","amount":-5,"payee":"Café","bank":"FITID1","splits":[{"category":"Food","amount":-5}]}]}
    """#.utf8))
    private var utc: Calendar {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }

    private func draft(_ amount: Double, moneyIn: Bool = false, payee: String = " Grocer ", account: String = "chk") -> NewTransaction {
        NewTransaction(date: GoTime.parse("2026-11-05T12:00:00Z")!, account: account, isMoneyIn: moneyIn, amount: amount, payee: payee, category: " Groceries ", note: "")
    }

    @Test func appendsSignedAndTrimmed() throws {
        let edited = try #require(LedgerEdit.appending(draft(42.199), accounts: ["chk"], calendar: utc, to: ledger))
        guard case .array(let all)? = edited["transactions"] else { Issue.record("no transactions"); return }
        #expect(all.count == 2)
        #expect(all[0] == (ledger["transactions"].flatMap { if case .array(let a) = $0 { return a[0] } else { return nil } })) // untouched
        let added = all[1]
        #expect(added["amount"] == .number(-42.2))
        #expect(added["date"] == .string("2026-11-05"))
        #expect(added["payee"] == .string("Grocer"))
        #expect(added["category"] == .string("Groceries"))
        #expect(added["note"] == nil)
        #expect(added["id"] == nil) // the computer gives it one
        #expect(edited["rev"] == .string("r9"))
    }

    @Test func moneyInIsPositive() throws {
        let edited = try #require(LedgerEdit.appending(draft(10, moneyIn: true), accounts: ["chk"], calendar: utc, to: ledger))
        guard case .array(let all)? = edited["transactions"] else { return }
        #expect(all.last?["amount"] == .number(10))
    }

    @Test func refusesWhatTheComputerWould() {
        #expect(LedgerEdit.problem(with: draft(0), accounts: ["chk"]) != nil)
        #expect(LedgerEdit.problem(with: draft(0.004), accounts: ["chk"]) != nil) // rounds to nothing
        #expect(LedgerEdit.problem(with: draft(5, account: "gone"), accounts: ["chk"]) != nil)
        #expect(LedgerEdit.problem(with: draft(5, payee: "  "), accounts: ["chk"]) != nil)
        #expect(LedgerEdit.problem(with: draft(.nan), accounts: ["chk"]) != nil)
        #expect(LedgerEdit.problem(with: draft(5), accounts: ["chk"]) == nil)
    }

    @Test func emptyLedgersTakeOne() throws {
        let fromNull = try #require(LedgerEdit.appending(draft(5), accounts: ["chk"], calendar: utc, to: .null))
        guard case .array(let all)? = fromNull["transactions"] else { Issue.record("no transactions"); return }
        #expect(all.count == 1)
        let fromNullList = try #require(LedgerEdit.appending(draft(5), accounts: ["chk"], calendar: utc, to: .object(["transactions": .null])))
        #expect(fromNullList["transactions"] != nil)
    }
}

@Suite("Receipts")
struct ReceiptTests {
    private let png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

    @Test func names() {
        #expect(ReceiptCodec.isValidName("0123456789abcdef0123456789abcdef.jpg"))
        #expect(ReceiptCodec.isValidName("0123456789abcdef0123456789abcdef.pdf"))
        #expect(!ReceiptCodec.isValidName("0123456789ABCDEF0123456789ABCDEF.jpg"))
        #expect(!ReceiptCodec.isValidName("../etc/passwd"))
        #expect(!ReceiptCodec.isValidName("0123456789abcdef0123456789abcdef.svg"))
        #expect(!ReceiptCodec.isValidName("short.jpg"))
        // A member's private receipt, as the computer names a sealed one.
        #expect(ReceiptCodec.isValidName("0123456789abcdef0123456789abcdef.sealed"))
        #expect(!ReceiptCodec.isValidName("0123456789abcdef.sealed"))
    }

    @Test func showsImagesAndPDFs() {
        if case .image? = ReceiptCodec.content(fromDataURL: "data:image/png;base64,\(png)") {} else { Issue.record("png not shown") }
        let pdf = Data("%PDF-1.4\n%%EOF".utf8).base64EncodedString()
        if case .pdf? = ReceiptCodec.content(fromDataURL: "data:application/pdf;base64,\(pdf)") {} else { Issue.record("pdf not shown") }
        // The declared type must match the bytes.
        #expect(ReceiptCodec.content(fromDataURL: "data:application/pdf;base64,\(png)") == nil)
        #expect(ReceiptCodec.content(fromDataURL: "data:text/html;base64,\(Data("<b>".utf8).base64EncodedString())") == nil)
    }

    @Test func photosAreReencodedWithoutMetadata() throws {
        let url = try #require(ReceiptCodec.preparePhoto(Data(base64Encoded: png)!))
        #expect(url.hasPrefix("data:image/jpeg;base64,"))
        let jpeg = try #require(Data(base64Encoded: String(url.dropFirst("data:image/jpeg;base64,".count))))
        let source = try #require(CGImageSourceCreateWithData(jpeg as CFData, nil))
        let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any] ?? [:]
        #expect(props[kCGImagePropertyGPSDictionary] == nil)
        #expect(props[kCGImagePropertyExifDictionary] == nil || (props[kCGImagePropertyExifDictionary] as? [CFString: Any])?[kCGImagePropertyExifDateTimeOriginal] == nil)
    }

    @Test func transactionsCarryAValidReceiptOnly() throws {
        let good = NewTransaction(date: Date(), account: "chk", isMoneyIn: false, amount: 5, payee: "Shop", category: "", note: "", receipt: "0123456789abcdef0123456789abcdef.jpg")
        #expect(LedgerEdit.appending(good, accounts: ["chk"], to: .null) != nil)
        var bad = good
        bad.receipt = "../../.env"
        #expect(LedgerEdit.appending(bad, accounts: ["chk"], to: .null) == nil)
    }
}

@Suite("Changing a transaction")
struct LedgerChangeTests {
    private let ledger = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r1","transactions":[
      {"id":"a","date":"2026-11-01","account":"chk","amount":-5,"payee":"Café","bank":"FITID1","tags":["coffee"],"receipt":"0123456789abcdef0123456789abcdef.jpg","category":"Food"},
      {"id":"b","date":"2026-11-02","account":"chk","amount":-500,"to":"sav","payee":"Savings"},
      {"id":"c","date":"2026-11-03","account":"chk","amount":-60,"payee":"Shop","splits":[{"category":"Food","amount":-40},{"category":"Home","amount":-20}]}
    ]}
    """#.utf8))

    private func draft() -> NewTransaction {
        NewTransaction(date: GoTime.parse("2026-11-04T12:00:00Z")!, account: "chk", isMoneyIn: false, amount: 6.5, payee: "Café Bleu", category: "", note: "oat milk")
    }

    @Test func updatesAndKeepsTheRest() throws {
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        let edited = try #require(LedgerEdit.updating(id: "a", with: draft(), accounts: ["chk"], calendar: utc, in: ledger))
        guard case .array(let all)? = edited["transactions"] else { Issue.record("no transactions"); return }
        let a = all[0]
        #expect(a["amount"] == .number(-6.5))
        #expect(a["payee"] == .string("Café Bleu"))
        #expect(a["date"] == .string("2026-11-04"))
        #expect(a["category"] == nil)                       // cleared
        #expect(a["note"] == .string("oat milk"))
        #expect(a["bank"] == .string("FITID1"))              // kept
        #expect(a["tags"] == .array([.string("coffee")]))    // kept
        #expect(a["receipt"] == .string("0123456789abcdef0123456789abcdef.jpg")) // kept
        #expect(a["id"] == .string("a"))
        #expect(edited["rev"] == .string("r1"))
    }

    @Test func transfersAndSplitsStayOnTheComputer() {
        #expect(LedgerEdit.updating(id: "b", with: draft(), accounts: ["chk"], in: ledger) == nil)
        #expect(LedgerEdit.updating(id: "c", with: draft(), accounts: ["chk"], in: ledger) == nil)
        #expect(LedgerEdit.updating(id: "zzz", with: draft(), accounts: ["chk"], in: ledger) == nil)
    }

    @Test func removesExactlyOne() throws {
        let edited = try #require(LedgerEdit.removing(id: "b", from: ledger))
        guard case .array(let all)? = edited["transactions"] else { Issue.record("no transactions"); return }
        #expect(all.map { $0["id"] } == [.string("a"), .string("c")])
        #expect(LedgerEdit.removing(id: "nope", from: ledger) == nil)
        #expect(LedgerEdit.removing(id: "", from: ledger) == nil)
    }
}

@Suite("Changing a budget")
struct BudgetEditTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r2","budgets":[{"category":"Groceries","amount":600,"rollover":true},{"category":"Fun","amount":100,"per":"paycheck"}],"accounts":[]}
    """#.utf8))

    @Test func setsOnlyTheAmount() throws {
        let edited = try #require(FinancePlanEdit.settingBudget(category: "groceries", to: 650.004, in: plan))
        guard case .array(let budgets)? = edited["budgets"] else { Issue.record("no budgets"); return }
        #expect(budgets[0]["amount"] == .number(650))
        #expect(budgets[0]["rollover"] == .bool(true))   // kept
        #expect(budgets[0]["category"] == .string("Groceries"))
        #expect(budgets[1] == (plan["budgets"].flatMap { if case .array(let a) = $0 { return a[1] } else { return nil } }))
        #expect(edited["rev"] == .string("r2"))
    }

    @Test func refusesNothingAndUnknown() {
        #expect(FinancePlanEdit.settingBudget(category: "Groceries", to: 0, in: plan) == nil)
        #expect(FinancePlanEdit.settingBudget(category: "Groceries", to: -5, in: plan) == nil)
        #expect(FinancePlanEdit.settingBudget(category: "Rent", to: 5, in: plan) == nil)
        #expect(FinancePlanEdit.settingBudget(category: "Groceries", to: .infinity, in: plan) == nil)
    }
}

@Suite("Taken as done")
struct WaitingTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r3","waiting":["pay:p1:2026-11-01"],"notYet":"2026-10-15","accounts":[]}
    """#.utf8))

    @Test func marksAndUnmarksAsTheComputerDoes() throws {
        let marked = try #require(FinancePlanEdit.settingWaiting("payment:rent:2026-11-01", waiting: true, current: ["pay:p1:2026-11-01"], in: plan))
        #expect(marked["waiting"] == .array([.string("pay:p1:2026-11-01"), .string("payment:rent:2026-11-01")]))
        #expect(marked["notYet"] == nil)          // folded into waiting, as on the computer
        #expect(marked["rev"] == .string("r3"))

        let unmarked = try #require(FinancePlanEdit.settingWaiting("pay:p1:2026-11-01", waiting: false, current: ["pay:p1:2026-11-01"], in: plan))
        #expect(unmarked["waiting"] == nil)       // none left: omitted
    }

    @Test func keysMustHaveTheComputersShape() {
        #expect(FinancePast.isValidKey("pay:p1:2026-11-01"))
        #expect(FinancePast.isValidKey("payment:rent:2026-11-01"))
        #expect(!FinancePast.isValidKey("pay::2026-11-01"))
        #expect(!FinancePast.isValidKey("evil:x:2026-11-01"))
        #expect(!FinancePast.isValidKey("pay:p1:yesterday"))
        #expect(FinancePlanEdit.settingWaiting("nope", waiting: true, current: [], in: plan) == nil)
    }

    @Test func decodesSince() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"plan":{"people":[],"accounts":[],"payments":[],"cushion":0},"periods":[],
         "since":[{"key":"pay:p1:2026-11-01","date":"2026-11-01","person":"p1","amount":3000,"in":true,"typed":true},
                  {"key":"payment:rent:2026-11-01","date":"2026-11-01","payment":"rent","amount":1200,"waiting":true}]}
        """#.utf8))
        #expect(view.since.count == 2)
        #expect(view.since[0].moneyIn && view.since[0].typed)
        #expect(view.waitingKeys == ["payment:rent:2026-11-01"])
    }
}

@Suite("Changing a goal")
struct GoalEditTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r4","goals":[{"id":"g1","name":"Holiday","target":2000,"date":"2027-06-01","shares":[{"account":"sav","percent":50}]}],"accounts":[]}
    """#.utf8))

    @Test func setsOnlyTheTarget() throws {
        let edited = try #require(FinancePlanEdit.settingGoal(id: "g1", target: 2500.499, in: plan))
        guard case .array(let goals)? = edited["goals"] else { Issue.record("no goals"); return }
        #expect(goals[0]["target"] == .number(2500.5))
        #expect(goals[0]["date"] == .string("2027-06-01"))
        #expect(goals[0]["shares"] == .array([.object(["account": .string("sav"), "percent": .number(50)])]))
        #expect(edited["rev"] == .string("r4"))
    }

    @Test func refusesNothingAndUnknown() {
        #expect(FinancePlanEdit.settingGoal(id: "g1", target: 0, in: plan) == nil)
        #expect(FinancePlanEdit.settingGoal(id: "nope", target: 10, in: plan) == nil)
        #expect(FinancePlanEdit.settingGoal(id: "", target: 10, in: plan) == nil)
        #expect(FinancePlanEdit.settingGoal(id: "g1", target: .nan, in: plan) == nil)
    }
}

@Suite("Receipt photos lose their metadata")
struct ReceiptPrivacyTests {
    /// A 3000 × 2000 JPEG carrying a GPS position and EXIF details, as a phone photo would.
    private func photoWithLocation() throws -> Data {
        let width = 3000, height = 2000
        let space = CGColorSpaceCreateDeviceRGB()
        let context = try #require(CGContext(data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
                                             space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue))
        context.setFillColor(CGColor(red: 0.9, green: 0.4, blue: 0.1, alpha: 1))
        context.fill(CGRect(x: 0, y: 0, width: width, height: height))
        let image = try #require(context.makeImage())

        let out = NSMutableData()
        let destination = try #require(CGImageDestinationCreateWithData(out, "public.jpeg" as CFString, 1, nil))
        let properties: [CFString: Any] = [
            kCGImagePropertyGPSDictionary: [
                kCGImagePropertyGPSLatitude: 51.5007, kCGImagePropertyGPSLatitudeRef: "N",
                kCGImagePropertyGPSLongitude: 0.1246, kCGImagePropertyGPSLongitudeRef: "W",
            ],
            kCGImagePropertyExifDictionary: [kCGImagePropertyExifDateTimeOriginal: "2026:11:05 08:00:00"],
            kCGImagePropertyTIFFDictionary: [kCGImagePropertyTIFFModel: "Test Phone"],
        ]
        CGImageDestinationAddImage(destination, image, properties as CFDictionary)
        #expect(CGImageDestinationFinalize(destination))
        return out as Data
    }

    @Test func theOriginalReallyHasALocation() throws {
        let data = try photoWithLocation()
        let source = try #require(CGImageSourceCreateWithData(data as CFData, nil))
        let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any] ?? [:]
        #expect(props[kCGImagePropertyGPSDictionary] != nil) // so the next test proves something
    }

    @Test func thePreparedPhotoIsSmallerAndCarriesNone() throws {
        let url = try #require(ReceiptCodec.preparePhoto(try photoWithLocation()))
        let jpeg = try #require(Data(base64Encoded: String(url.dropFirst("data:image/jpeg;base64,".count))))
        #expect(jpeg.count <= ReceiptCodec.maxBytes)
        let source = try #require(CGImageSourceCreateWithData(jpeg as CFData, nil))
        let props = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any] ?? [:]
        #expect(props[kCGImagePropertyGPSDictionary] == nil)
        let exif = props[kCGImagePropertyExifDictionary] as? [CFString: Any]
        #expect(exif?[kCGImagePropertyExifDateTimeOriginal] == nil)
        let tiff = props[kCGImagePropertyTIFFDictionary] as? [CFString: Any]
        #expect(tiff?[kCGImagePropertyTIFFModel] == nil)
        let width = props[kCGImagePropertyPixelWidth] as? Int ?? 0
        let height = props[kCGImagePropertyPixelHeight] as? Int ?? 0
        #expect(max(width, height) <= ReceiptCodec.uploadPixels)
        #expect(max(width, height) >= ReceiptCodec.uploadPixels - 1)
    }
}

@Suite("Hide amounts on every device")
struct HideAmountsTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"{"rev":"r5","accounts":[]}"#.utf8))

    @Test func onAndOffAsTheComputerWritesIt() throws {
        let on = try #require(FinancePlanEdit.settingHideAmounts(true, in: plan))
        #expect(on["hideAmounts"] == .bool(true))
        #expect(on["rev"] == .string("r5"))
        let off = try #require(FinancePlanEdit.settingHideAmounts(false, in: on))
        #expect(off["hideAmounts"] == nil) // omitted, not false
        #expect(FinancePlanEdit.settingHideAmounts(true, in: .array([])) == nil)
    }
}

@Suite("Changing what a payment costs")
struct PaymentEditTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r9","payments":[
      {"id":"netflix","name":"Netflix","amount":15.49,"kind":"subscriptions","institution":"netflix","schedule":{"every":"month","day":12},"from":"chk","type":"streaming"},
      {"id":"visa-payoff","name":"Visa","amount":300,"card":"visa","schedule":{"every":"month","day":1}}
    ],"accounts":[]}
    """#.utf8))

    @Test func setsOnlyTheAmount() throws {
        let edited = try #require(FinancePlanEdit.settingPayment(id: "netflix", to: 17.994, in: plan))
        guard case .array(let payments)? = edited["payments"] else { Issue.record("no payments"); return }
        #expect(payments[0]["amount"] == .number(17.99))
        #expect(payments[0]["schedule"] == .object(["every": .string("month"), "day": .number(12)]))
        #expect(payments[0]["from"] == .string("chk"))
        #expect(payments[0]["type"] == .string("streaming"))
        #expect(payments[1]["amount"] == .number(300))
        #expect(payments[1]["card"] == .string("visa"))
        #expect(edited["rev"] == .string("r9"))
    }

    @Test func refusesCardPayoffsNothingAndUnknown() {
        #expect(FinancePlanEdit.settingPayment(id: "visa-payoff", to: 400, in: plan) == nil)
        #expect(FinancePlanEdit.settingPayment(id: "netflix", to: 0, in: plan) == nil)
        #expect(FinancePlanEdit.settingPayment(id: "netflix", to: -5, in: plan) == nil)
        #expect(FinancePlanEdit.settingPayment(id: "netflix", to: .infinity, in: plan) == nil)
        #expect(FinancePlanEdit.settingPayment(id: "nope", to: 10, in: plan) == nil)
        #expect(FinancePlanEdit.settingPayment(id: "", to: 10, in: plan) == nil)
    }

    @Test func decodesWhetherThePhoneMayChangeIt() throws {
        let payments = try JSONDecoder().decode([FinancePayment].self, from: Data(#"""
        [{"id":"a","name":"Electric","amount":80,"estimate":true},{"id":"b","name":"Visa","card":"visa"},{"id":"c","name":"Old"}]
        """#.utf8))
        #expect(payments[0].canChangeAmount && payments[0].estimate == true && payments[0].amount == 80)
        #expect(!payments[1].canChangeAmount)
        #expect(payments[2].canChangeAmount && payments[2].amount == nil)
    }
}

@Suite("Changing the cushion")
struct CushionEditTests {
    private let plan = try! JSONDecoder().decode(JSONValue.self, from: Data(#"""
    {"rev":"r2","cushion":500,"accounts":[{"id":"chk","name":"Checking","kind":"checking","balance":1200}]}
    """#.utf8))

    @Test func setsTheCushionAndKeepsTheRest() throws {
        let edited = try #require(FinancePlanEdit.settingCushion(750.004, in: plan))
        #expect(edited["cushion"] == .number(750))
        #expect(edited["accounts"] == plan["accounts"])
        #expect(edited["rev"] == .string("r2"))
    }

    @Test func nothingTurnsItOff() throws {
        let edited = try #require(FinancePlanEdit.settingCushion(-0.001, in: plan))
        #expect(edited["cushion"] == .number(0))
    }

    @Test func refusesNegativeAndNonsense() {
        #expect(FinancePlanEdit.settingCushion(-10, in: plan) == nil)
        #expect(FinancePlanEdit.settingCushion(.nan, in: plan) == nil)
        #expect(FinancePlanEdit.settingCushion(FinancePlanEdit.maxBalance * 2, in: plan) == nil)
        #expect(FinancePlanEdit.settingCushion(10, in: .array([])) == nil)
    }
}

@Suite("Checking now and after payday")
struct FinanceWorkingTests {
    // As the computer sends it (finance.Working and finance.Step):
    // typed in on the 3rd, a transaction and interest since; then the bills
    // before Sam's paycheck, Jamie's share, and the paycheck.
    let json = #"""
    {"today":"2026-11-07","checking":"chk",
     "plan":{"people":[{"id":"p1","name":"Sam"},{"id":"p2","name":"Alex"}],
             "accounts":[{"id":"chk","name":"Checking","kind":"checking"}],
             "payments":[{"id":"rent","name":"Rent","amount":1200},
                         {"id":"share","name":"Mortgage share","amount":400,"payer":"Jamie"}],
             "cushion":0},
     "periods":[{"now":true,"start":"2026-11-07","last":"2026-11-13","rows":[]},
                {"start":"2026-11-14","last":"2026-11-27","pay":{"date":"2026-11-14","people":["p1","p2"],"amount":3000},
                 "rows":[{"date":"2026-11-14","payment":"rent","amount":1200},
                         {"date":"2026-11-14","payment":"move","amount":100,"outside":true},
                         {"date":"2026-11-20","payment":"rent","amount":5}]}],
     "checkingNow":{"date":"2026-11-07","from":"2026-11-03","start":2000,
       "steps":[{"date":"2026-11-04","transaction":"t1","name":"Corner Shop","amount":-12.5,"after":1987.5},
                {"date":"2026-11-06","interest":true,"amount":0.12,"after":1987.62}],
       "result":1987.62},
     "afterPay":{"date":"2026-11-14","from":"2026-11-07","start":1987.62,
       "steps":[{"date":"2026-11-10","payment":"share","amount":400,"after":2387.62},
                {"date":"2026-11-12","payment":"gone","amount":-50,"after":2337.62},
                {"date":"2026-11-13","amount":-10,"after":2327.62},
                {"date":"2026-11-14","people":["p1","p2"],"amount":3000,"after":5327.62}],
       "result":5327.62}}
    """#

    @Test func readsBothFigures() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        let now = try #require(view.checkingNow)
        #expect(now.result == 1987.62 && now.start == 2000 && now.steps.count == 2)
        #expect(!now.typedSameDay && now.from != nil)
        #expect(now.steps[0].transaction == "t1")
        let pay = try #require(view.afterPay)
        #expect(pay.result == 5327.62 && pay.steps.count == 4)
        #expect(view.payment("share")?.payer == "Jamie")
    }

    @Test func eachStepInTheComputersWords() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        let now = try #require(view.checkingNow), pay = try #require(view.afterPay)
        #expect(view.stepName(now.steps[0]) == "Corner Shop")
        #expect(view.stepName(now.steps[1]) == "Interest")
        #expect(view.stepName(pay.steps[0]) == "Mortgage share, from Jamie")
        #expect(view.stepName(pay.steps[1]) == "gone") // a payment no longer in the plan: its id
        #expect(view.stepName(pay.steps[2]) == "A transaction")
        #expect(view.stepName(pay.steps[3]) == "Sam and Alex's paycheck")
    }

    @Test func whosePaycheckAndWhatComesOutOfIt() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        #expect(view.nextPay.map { view.names($0.people) } == "Sam and Alex")
        // Rent on payday counts; the move between other accounts and the 20th's don't.
        #expect(view.paydayPayments == 1)
    }

    @Test func withoutThemOrWithABadOneTheRestStillReads() throws {
        let none = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"plan":{"people":[],"accounts":[],"payments":[],"cushion":0},"periods":[]}
        """#.utf8))
        #expect(none.checkingNow == nil && none.afterPay == nil && none.nextPay == nil && none.paydayPayments == 0)
        let bad = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"plan":{"people":[],"accounts":[],"payments":[],"cushion":0},"periods":[],
         "checkingNow":{"date":"2026-11-07","steps":"nope"},"afterPay":{"date":"2026-11-14","from":"2026-11-14","steps":[]}}
        """#.utf8))
        #expect(bad.checkingNow == nil)
        #expect(bad.afterPay?.typedSameDay == true && bad.afterPay?.steps.isEmpty == true)
    }
}

@Suite("Investments from Ghostfolio")
struct FinanceInvestmentsTests {
    // As the plan keeps them: a brokerage with two holdings and
    // $50 of cash, and an IRA with one; checking has none.
    let json = #"""
    {"today":"2026-11-08","checking":"chk",
     "start":{"chk":1000,"brk":10050,"ira":3000},
     "plan":{"people":[],"payments":[],"cushion":0,"holdingsRead":"2026-11-08T07:02:00.123456789-05:00",
       "accounts":[
         {"id":"chk","name":"Checking","kind":"checking","balance":1000},
         {"id":"ira","name":"IRA","kind":"retirement","balance":3000,
          "history":[{"date":"2026-10-15","amount":2700},{"date":"2026-11-08","amount":3000}],
          "holdings":[{"symbol":"VTI","name":"Vanguard Total Stock Market","shares":10,"paid":2500,"value":3000}]},
         {"id":"brk","name":"Brokerage","kind":"investment","balance":10050,
          "history":[{"date":"2026-11-03","amount":9000},{"date":"2026-11-08","amount":10050}],
          "holdings":[{"symbol":"AAPL","shares":20,"paid":3000,"value":4000,"history":[{"date":"2026-11-03","amount":3500},{"date":"2026-11-08","amount":4000}]},
                      {"symbol":"MSFT","name":"Microsoft","shares":12.5,"paid":5000,"value":6000}]}]},
     "periods":[]}
    """#

    @Test func theFourFiguresAsTheComputerWorksThemOut() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        let i = try #require(view.investments)
        #expect(view.plan.holdingsRead != nil)
        // Largest account first.
        #expect(i.accounts.map { $0.account.id } == ["brk", "ira"])
        #expect(i.total == 13050)
        // What went in: each holding's, and the brokerage's cash as it is.
        #expect(i.paid == 3000 + 5000 + 50 + 2500)
        #expect(i.gain == 13050 - 10550)
        // Since the 1st: the IRA from its balance kept Oct 15, the
        // brokerage (nothing kept before the 1st) from its first.
        #expect(i.month == (10050 - 9000) + (3000 - 2700))
        #expect(i.holdingCount == 3)
    }

    @Test func aLineAHoldingLargestFirstThenTheCash() throws {
        let view = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
        let lines = try #require(view.investments).lines
        #expect(lines.map { $0.holding?.symbol ?? "cash:" + $0.account.id } == ["MSFT", "AAPL", "cash:brk", "VTI"])
        #expect(lines[2].cash == 50)
        #expect(lines[1].holding?.title == "AAPL" && lines[0].holding?.title == "Microsoft")
        #expect(lines[1].holding?.history.count == 2)
    }

    @Test func sharesAsTheComputerWritesThem() {
        #expect(FinanceInvestments.share(2500, of: 10550) == "+23.7%")
        #expect(FinanceInvestments.share(-31, of: 1000) == "−3.1%")
        #expect(FinanceInvestments.share(5, of: 0) == nil)
    }

    @Test func nothingReadNoCardAndABadHoldingCostsOnlyItself() throws {
        let none = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"plan":{"people":[],"payments":[],"cushion":0,"accounts":[{"id":"a","name":"A","kind":"investment","balance":5}]},"periods":[]}
        """#.utf8))
        #expect(none.investments == nil && none.plan.holdingsRead == nil)
        let bad = try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(#"""
        {"plan":{"people":[],"payments":[],"cushion":0,"holdingsRead":"not a time",
          "accounts":[{"id":"a","name":"A","kind":"investment","balance":5,"holdings":[{"name":"no symbol"}]}]},"periods":[]}
        """#.utf8))
        #expect(bad.plan.accounts.count == 1 && bad.plan.accounts[0].balance == 5)
        #expect(bad.investments == nil && bad.plan.holdingsRead == nil)
    }
}
