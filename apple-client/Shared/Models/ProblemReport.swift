import Foundation

/// What went wrong with an app over the last day (the `LogProblems` call, `homelab problems`). The computer took
/// passwords, tokens and addresses out, and no screen shows a problem's own line.
struct ProblemReport: Decodable, Sendable, Equatable {
    let problems: [Problem]
    /// The text to copy for whoever helps.
    let help: String

    enum CodingKeys: String, CodingKey { case problems, help }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        problems = try c.decodeIfPresent([Problem].self, forKey: .problems) ?? []
        help = try c.decodeIfPresent(String.self, forKey: .help) ?? ""
    }

    struct Problem: Decodable, Sendable, Equatable {
        /// The plain name of one the homelab knows; empty for any other.
        let title: String
        /// What puts it right, in the computer's button's words.
        let fix: String
        let count: Int
        let last: Date?
        /// It keeps coming back, not one bad moment.
        let repeating: Bool

        enum CodingKeys: String, CodingKey { case title, fix, count, last, repeating }
        private struct Fix: Decodable { let label: String }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
            fix = try c.decodeIfPresent(Fix.self, forKey: .fix)?.label ?? ""
            count = try c.decodeIfPresent(Int.self, forKey: .count) ?? 1
            last = try c.decodeIfPresent(Date.self, forKey: .last)
            repeating = try c.decodeIfPresent(Bool.self, forKey: .repeating) ?? false
        }
    }

    /// One row, as the computer's Problems card has them.
    struct Row: Identifiable, Equatable {
        let id: Int
        let title: String
        let says: String
        let fix: String
    }

    /// The known ones by name, then each that keeps coming back, then the odd ones as one row.
    var rows: [Row] {
        var out: [Row] = []
        for p in problems where !p.title.isEmpty {
            out.append(Row(id: out.count, title: p.title, says: Self.often(p), fix: p.fix))
        }
        for p in problems where p.title.isEmpty && p.repeating {
            out.append(Row(id: out.count, title: "A Repeating Error", says: Self.often(p), fix: ""))
        }
        let odd = problems.count { $0.title.isEmpty && !$0.repeating }
        if odd > 0 {
            out.append(Row(id: out.count, title: odd == 1 ? "One Other Error" : "\(odd) Other Errors", says: "None that keeps coming back", fix: ""))
        }
        return out
    }

    private static func often(_ p: Problem) -> String {
        let last = p.last.map { $0.formatted(date: Calendar.current.isDateInToday($0) ? .omitted : .abbreviated, time: .shortened) }
        if p.count > 1 { return last.map { "\(p.count) times, last \($0)" } ?? "\(p.count) times" }
        return last ?? "Once"
    }
}
