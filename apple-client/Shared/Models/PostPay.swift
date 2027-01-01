import Foundation

/// Checking once so many paychecks are in, as the computer adds it up
/// (finance.PostPay): what is there now, the paychecks, less the bills due by
/// then, less what every card owes today. Never added up again here, so the
/// web page and this app can't say two numbers.
struct PostPay: Decodable, Sendable, Equatable {
    struct Part: Decodable, Sendable, Equatable, Identifiable {
        let id: String
        let name: String
        let times: Int
        let amount: Double
    }

    struct Savings: Decodable, Sendable, Equatable {
        let now: Double
        let then: Double
    }

    /// The last paycheck's payday.
    let date: Date?
    let checks: Int
    let now: Double
    let pay: [Part]
    let other: [Part]
    let bills: [Part]
    let saved: [Part]
    let cards: [Part]
    let left: Double
    let savings: Savings?

    private enum CodingKeys: String, CodingKey { case date, checks, now, pay, other, bills, saved, cards, left, savings }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        date = LocalDay.parse(try c.decodeIfPresent(String.self, forKey: .date))
        checks = try c.decode(Int.self, forKey: .checks)
        now = try c.decode(Double.self, forKey: .now)
        pay = try c.decodeIfPresent([Part].self, forKey: .pay) ?? []
        other = try c.decodeIfPresent([Part].self, forKey: .other) ?? []
        bills = try c.decodeIfPresent([Part].self, forKey: .bills) ?? []
        saved = try c.decodeIfPresent([Part].self, forKey: .saved) ?? []
        cards = try c.decodeIfPresent([Part].self, forKey: .cards) ?? []
        left = try c.decode(Double.self, forKey: .left)
        savings = try c.decodeIfPresent(Savings.self, forKey: .savings)
    }

    /// A line of the sum: its parts added, and how many payments they are.
    static func sum(_ parts: [Part]) -> Double { parts.reduce(0) { $0 + $1.amount } }
    static func times(_ parts: [Part]) -> Int { parts.reduce(0) { $0 + $1.times } }
    static func paychecks(_ n: Int) -> String { n == 1 ? "1 paycheck" : "\(n) paychecks" }
}
