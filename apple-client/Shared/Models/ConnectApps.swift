import Foundation

// Connect apps, as the computer's sheet (web/src/choose/ConnectSheet.tsx): what needs you first, a row an app, the
// cause and the links it holds up; then what was connected, a row an app with its count.

/// One link between two apps (`wiring.Link`), as `Wire` answers it.
struct WireLink: Decodable, Sendable, Equatable {
    let text: String
    /// planned, done, already, manual, or failed.
    let state: String
    let detail: String
    /// A fix the screen can offer by name (`inbox-arrive`, `qbit-password`, `seerr-signin`); "" when there is none.
    let fix: String
    /// The app the link is made in; "" when no app starts it.
    let app: String
    let label: String
    /// It failed only because an earlier link of the same app did.
    let blocked: Bool
    /// The settings it needs put right, by name; never their values.
    let settings: [String]

    enum CodingKeys: String, CodingKey { case text, state, detail, fix, app, label, blocked, settings }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        text = try c.decodeIfPresent(String.self, forKey: .text) ?? ""
        state = try c.decodeIfPresent(String.self, forKey: .state) ?? ""
        detail = try c.decodeIfPresent(String.self, forKey: .detail) ?? ""
        fix = try c.decodeIfPresent(String.self, forKey: .fix) ?? ""
        app = try c.decodeIfPresent(String.self, forKey: .app) ?? ""
        label = try c.decodeIfPresent(String.self, forKey: .label) ?? ""
        blocked = try c.decodeIfPresent(Bool.self, forKey: .blocked) ?? false
        settings = try c.decodeIfPresent([String].self, forKey: .settings) ?? []
    }

    var isFine: Bool { state == "done" || state == "already" }
    var needsYou: Bool { state == "failed" || state == "manual" }
    var words: String { label.isEmpty ? text : label }
}

/// The links as the page shows them.
struct ConnectSummary: Equatable {
    /// An app with something wrong: the first link that failed or is left to do, and the rest under it.
    struct Trouble: Equatable, Identifiable {
        let app: String
        let cause: WireLink
        let blocked: [WireLink]
        let others: [WireLink]
        var id: String { app + cause.text }

        /// What went wrong and what it holds up, in two or three words.
        var words: String {
            let signIn = cause.label == "Sign-in"
            let what = cause.state == "manual" ? (signIn ? "Sign-in needed" : "To do by hand") : signIn ? "Sign in failed" : "Failed"
            if !blocked.isEmpty { return "\(what) · \(blocked.count) \(blocked.count == 1 ? "link" : "links") blocked" }
            return others.isEmpty ? what : "\(what) · \(others.count + 1) links"
        }
    }

    struct Group: Equatable, Identifiable {
        let app: String
        let links: [WireLink]
        var id: String { app + (links.first?.text ?? "") }
    }

    let troubles: [Trouble]
    let connected: [Group]
    let count: Int

    init(_ links: [WireLink]) {
        troubles = Self.byApp(links.filter(\.needsYou)).map { g in
            let at = g.links.firstIndex { !$0.blocked } ?? 0
            let rest = g.links.indices.filter { $0 != at }.map { g.links[$0] }
            return Trouble(app: g.app, cause: g.links[at], blocked: rest.filter(\.blocked), others: rest.filter { !$0.blocked })
        }
        connected = Self.byApp(links.filter(\.isFine))
        count = links.count(where: \.isFine)
    }

    /// By app, in the order each first came; a link no app starts stands alone.
    static func byApp(_ links: [WireLink]) -> [Group] {
        var out: [Group] = []
        for l in links {
            if let i = out.firstIndex(where: { $0.app == l.app && (!l.app.isEmpty || $0.links[0].text == l.text) }) {
                out[i] = Group(app: out[i].app, links: out[i].links + [l])
            } else {
                out.append(Group(app: l.app, links: [l]))
            }
        }
        return out
    }

    /// "12 connected · 1 needs attention".
    func title(running: Bool) -> String {
        if running { return "\(count) connected…" }
        return [count > 0 ? "\(count) connected" : "", troubles.isEmpty ? "" : "\(troubles.count) \(troubles.count == 1 ? "needs" : "need") attention"]
            .filter { !$0.isEmpty }.joined(separator: " · ")
    }

    /// A link's words with each setting named as Settings names it, never by its .env key, and as a sentence starts.
    static func plain(_ text: String, label: (String) -> String) -> String {
        var out = "", rest = text[...]
        while let r = rest.range(of: #"\b[A-Z][A-Z0-9]*(_[A-Z0-9]+)+\b"#, options: .regularExpression) {
            out += rest[..<r.lowerBound] + label(String(rest[r]))
            rest = rest[r.upperBound...]
        }
        out += rest
        return out.prefix(1).uppercased() + out.dropFirst()
    }
}

/// One line of a job that answers as it goes (`application/x-ndjson`): an event by its name, or how it ended.
enum JobLine: Decodable, Sendable, Equatable {
    case event(String, JSONValue)
    case result(JSONValue)
    case failed(String)

    enum CodingKeys: String, CodingKey { case event, data, result, error }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        if let message = try c.decodeIfPresent(String.self, forKey: .error) {
            self = .failed(message)
        } else if let name = try c.decodeIfPresent(String.self, forKey: .event) {
            self = .event(name, try c.decodeIfPresent(JSONValue.self, forKey: .data) ?? .null)
        } else {
            self = .result(try c.decodeIfPresent(JSONValue.self, forKey: .result) ?? .null)
        }
    }
}

extension JSONValue {
    /// The value read as `type`, for an answer whose lines carry different things.
    func read<T: Decodable>(_ type: T.Type) -> T? {
        guard let data = try? JSONEncoder().encode(self) else { return nil }
        return try? JSONDecoder.homelab().decode(type, from: data)
    }
}
