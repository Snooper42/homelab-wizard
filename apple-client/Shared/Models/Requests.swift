import Foundation

/// Which film or show: Library's kind and its number at TMDB.
struct RequestKey: Hashable, Sendable {
    let kind: LibraryKind
    let id: Int
}

/// Where one stands (`internal/requests`).
enum RequestState: String, Sendable {
    case sending, approval, again, coming, looking, soon, arrived, refused, nothing

    /// Asked for, and neither here nor turned down.
    var isOpen: Bool { self != .arrived && self != .refused && self != .nothing }
}

/// One film or show asked for (`Requests`).
struct RequestRow: Decodable, Identifiable, Equatable, Sendable {
    let key: RequestKey
    let title: String
    let year: Int
    let poster: String
    let state: RequestState
    /// Why nothing was found yet: "none", "not-ready" and the like.
    let why: String
    /// The next look, when it comes out, when it arrived, and when it was asked for.
    let next: Date?
    let out: Date?
    let done: Date?
    let asked: Date?
    /// The device it was asked for on.
    let by: String
    let percent: Int
    /// Look Now was pressed, and hasn't been done yet.
    let look: Bool
    /// Seerr has no name for it.
    let unknown: Bool

    var id: RequestKey { key }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        key = try RequestKey(c)
        title = c.read("title", or: "")
        year = c.read("year", or: 0)
        poster = c.read("poster", or: "")
        // One newer than this app knows is still asked for.
        state = RequestState(rawValue: c.read("state", or: "")) ?? .looking
        why = c.read("why", or: "")
        next = c.read("next")
        out = c.read("out")
        done = c.read("done")
        asked = c.read("asked")
        by = c.read("by", or: "")
        percent = c.read("percent", or: 0)
        look = c.read("look", or: false)
        unknown = c.read("unknown", or: false)
    }

    /// Nil while the computer still looks it up.
    var name: String? {
        if !title.isEmpty { return title }
        return unknown ? (key.kind == .tv ? "Unknown show" : "Unknown film") : nil
    }
    var canLook: Bool { state == .looking || state == .again }
    /// One on its way still comes, so it isn't taken off the page.
    var canRemove: Bool { state != .coming && state != .arrived }
}

/// Everything asked for. With `same`, nothing changed since the version asked about, and the rest is empty.
struct RequestList: Decodable, Equatable, Sendable {
    /// Why Seerr can't take a request now.
    enum Trouble: String, Sendable {
        case missing, stopped, setup, silent

        var title: String {
            switch self {
            case .missing: "Seerr Isn’t Installed"
            case .stopped: "Seerr Is Stopped"
            case .setup: "Seerr Isn’t Set Up"
            case .silent: "Seerr Isn’t Answering"
            }
        }

        var help: String {
            switch self {
            case .missing: "Add it on the computer to request films and shows."
            case .stopped: "Start it from Status to request films and shows."
            case .setup: "Finish setting it up on the computer."
            case .silent: "Trying again."
            }
        }
    }

    let version: String
    let same: Bool
    let rows: [RequestRow]
    let trouble: Trouble?

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        version = c.read("version", or: "")
        same = c.read("same", or: false)
        rows = c.readList("rows")
        let word: String = c.read("trouble", or: "")
        trouble = word.isEmpty ? nil : Trouble(rawValue: word) ?? .silent
    }

    /// The page's parts, in its order. The computer sends the newest first; what's looked for soonest, and what's out
    /// soonest, lead theirs.
    enum Part: String, CaseIterable, Identifiable {
        case coming = "On the way", arrived = "Arrived", waiting = "Waiting for a copy", soon = "Not out yet"
        var id: String { rawValue }
        /// How many show before Show All.
        var first: Int { self == .arrived ? 3 : 6 }
    }

    func rows(in part: Part) -> [RequestRow] {
        switch part {
        case .coming: rows.filter { $0.state == .coming }
        case .arrived: rows.filter { $0.state == .arrived }
        case .soon: Self.sorted(rows.filter { $0.state == .soon }, by: \.out)
        case .waiting: Self.sorted(rows.filter { ![.coming, .arrived, .soon].contains($0.state) }, by: \.next)
        }
    }

    /// By time, those with none last, and otherwise as they came.
    private static func sorted(_ rows: [RequestRow], by time: KeyPath<RequestRow, Date?>) -> [RequestRow] {
        rows.enumerated().sorted { a, b in
            let x = a.element[keyPath: time] ?? .distantFuture, y = b.element[keyPath: time] ?? .distantFuture
            return x == y ? a.offset < b.offset : x < y
        }.map(\.element)
    }
}

/// A film or a show found (`RequestsFind`).
struct RequestHit: Decodable, Identifiable, Equatable, Sendable {
    let key: RequestKey
    let title: String
    let year: Int
    let poster: String
    /// "here", "part" (some seasons are), "blocked", where its request stands, or "" for one to ask for.
    let state: String

    var id: RequestKey { key }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        key = try RequestKey(c)
        title = c.read("title", or: "")
        year = c.read("year", or: 0)
        poster = c.read("poster", or: "")
        state = c.read("state", or: "")
    }

    /// As `RequestsAsk` takes it.
    var asking: JSONValue {
        .object(["kind": .string(key.kind.rawValue), "id": .number(Double(key.id)), "title": .string(title),
                 "year": .number(Double(year)), "poster": .string(poster)])
    }

    /// What its row offers or says.
    enum Offer: Equatable {
        case request
        case requestRest
        case said(String)
    }

    /// `row` is its request on the page, which is newer than the search: one removed since can be asked for again.
    func offer(_ row: RequestRow?) -> Offer {
        if let row, row.state.isOpen { return .said(row.state == .coming ? "On the way" : "Requested") }
        switch state {
        case "here": return .said("In Library")
        case "blocked": return .said("Blocked in Seerr")
        case "part": return .requestRest
        default: return row?.state == .arrived ? .said("In Library") : .request
        }
    }

    var line: String {
        var parts = [key.kind == .tv ? "Show" : "Film"]
        if year > 0 { parts.insert(String(year), at: 0) }
        if state == "part" { parts.append("Some seasons here") }
        return parts.joined(separator: " · ")
    }
}

/// What a search found (`RequestsFind`).
struct RequestsFound: Decodable, Sendable {
    let hits: [RequestHit]
    let trouble: RequestList.Trouble?

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        hits = c.readList("hits")
        let word: String = c.read("trouble", or: "")
        trouble = word.isEmpty ? nil : RequestList.Trouble(rawValue: word) ?? .silent
    }
}

private extension RequestKey {
    init(_ c: KeyedDecodingContainer<AnyKey>) throws {
        guard let kind = LibraryKind(rawValue: c.read("kind", or: "")), kind == .movies || kind == .tv,
              let id: Int = c.read("id"), id > 0
        else {
            throw DecodingError.dataCorrupted(.init(codingPath: c.codingPath, debugDescription: "neither a film nor a show"))
        }
        self.init(kind: kind, id: id)
    }
}

/// What the page says of a request, as the computer's page says it (web/src/tidy/Requests.tsx).
struct RequestWords {
    var now = Date()
    var calendar = Calendar.current
    var locale = Locale.current

    private var style: Date.FormatStyle { Date.FormatStyle(locale: locale, calendar: calendar, timeZone: calendar.timeZone) }

    private func days(to date: Date) -> Int {
        calendar.dateComponents([.day], from: calendar.startOfDay(for: now), to: calendar.startOfDay(for: date)).day ?? 0
    }

    /// Today, Yesterday, Tomorrow, Monday, Dec 12.
    func day(_ date: Date) -> String {
        let n = days(to: date)
        switch n {
        case 0: return "Today"
        case -1: return "Yesterday"
        case 1: return "Tomorrow"
        case -6 ..< -1: return date.formatted(style.weekday(.wide))
        default:
            let short = style.month(.abbreviated).day()
            return date.formatted(abs(n) < 180 ? short : short.year())
        }
    }

    /// The same inside a sentence.
    private func inside(_ date: Date) -> String {
        let said = day(date)
        return abs(days(to: date)) <= 1 ? said.lowercased() : said
    }

    /// ICU puts a narrow no-break space before AM and PM; a plain one reads the same and matches.
    private func clock(_ date: Date) -> String {
        date.formatted(style.hour().minute()).replacingOccurrences(of: "\u{202F}", with: " ")
    }

    /// Where it stands, in a word or two.
    func end(_ r: RequestRow) -> String {
        switch r.state {
        case .sending: return "Requested"
        case .approval: return "Needs approval"
        case .coming: return r.percent > 0 ? "\(r.percent)%" : "Ready soon"
        case .arrived: return r.done.map(day) ?? ""
        case .soon: return r.out.map(day) ?? "No date yet"
        case .again: return r.look ? "Looking" : "Trying again"
        case .refused: return "Not taken"
        case .nothing: return "Nothing to request"
        case .looking:
            // The computer looks every minute: one due by then is being looked for.
            guard !r.look, let next = r.next, next.timeIntervalSince(now) >= 60 else { return "Looking" }
            return "Again " + (days(to: next) == 0 ? "at \(clock(next))" : inside(next))
        }
    }

    /// Why nothing was found yet; "" for a reason this app doesn't know.
    static func why(_ r: RequestRow) -> String {
        guard r.state == .looking else { return "" }
        return switch r.why {
        case "none": "No copy yet"
        case "not-ready": "Not on TorBox yet"
        case "refused": "TorBox turned it down"
        case "resting": "A search site is resting"
        case "no-answer": "An app didn’t answer"
        case "drive-low": "No link, drive low"
        default: ""
        }
    }

    static func line(_ r: RequestRow) -> String {
        [r.year > 0 ? String(r.year) : "", why(r)].filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// What happened so far, the oldest first.
    func steps(_ r: RequestRow) -> [String] {
        var out: [String] = []
        if let asked = r.asked {
            let by = r.by.isEmpty || r.by == "this computer" ? "" : ", \(r.by)"
            out.append("Requested \(inside(asked)) at \(clock(asked))\(by)")
        }
        switch r.state {
        case .refused: out.append("Seerr blocks it, or its limit is reached")
        case .nothing: out.append("Every season is here or requested")
        case .again: out.append("Seerr couldn’t hand it on")
        case .approval: out.append("Approve it in Seerr")
        case .coming: out.append("Found a copy")
        case .arrived: if let done = r.done { out.append("Arrived \(inside(done)) at \(clock(done))") }
        case .sending, .looking, .soon: break
        }
        return out
    }
}
