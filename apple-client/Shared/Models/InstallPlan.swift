import Foundation

// Adding an app from the phone, as an app's page to add on the computer: what it would do (`Plan`), then `Install`.

/// What an install will do (`api.Plan`), the parts the phone says.
struct InstallPlan: Decodable, Sendable, Equatable {
    struct Skip: Decodable, Sendable, Equatable {
        let app: String
        let reason: String
    }

    struct Memory: Decodable, Sendable, Equatable {
        /// MB in use after it, and the room this computer has for apps (0: unknown).
        let use: Int
        let room: Int
    }

    let ready: Bool
    /// What comes with it, and the app that needs it.
    let added: [String: String]
    let start: [String]
    let skips: [Skip]
    let warnings: [String]
    let problems: [String]
    let memory: Memory

    enum CodingKeys: String, CodingKey { case ready, added, start, skips, warnings, problems, memory }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        ready = try c.decodeIfPresent(Bool.self, forKey: .ready) ?? false
        added = try c.decodeIfPresent([String: String].self, forKey: .added) ?? [:]
        start = try c.decodeIfPresent([String].self, forKey: .start) ?? []
        skips = try c.decodeIfPresent([Skip].self, forKey: .skips) ?? []
        warnings = try c.decodeIfPresent([String].self, forKey: .warnings) ?? []
        problems = try c.decodeIfPresent([String].self, forKey: .problems) ?? []
        memory = try c.decodeIfPresent(Memory.self, forKey: .memory) ?? Memory(use: 0, room: 0)
    }

    /// Whether Install would start `app`.
    func starts(_ app: String) -> Bool { ready && start.contains(app) }

    /// The settings to fill in first, from the reasons apps wait ("set A, B in .env first"), in order, once each.
    var asks: [String] {
        var out: [String] = []
        for skip in skips where skip.reason.contains("in .env first") {
            for key in Self.keys(in: skip.reason) where !out.contains(key) { out.append(key) }
        }
        return out
    }

    /// Why it can't be added yet for anything but a setting to fill in, in words.
    func why(label: (String) -> String) -> [String] {
        // An app that only waits for another's setting ("needs Gluetun") goes with it: the setting says it.
        let waits = skips.map(\.reason).filter { !$0.contains("in .env first") && !(!asks.isEmpty && $0.hasPrefix("needs ")) }
        return (problems + waits).map { ConnectSummary.plain($0, label: label) }
    }

    /// Too little memory for it: "Uses 14 GB of the 12 GB this computer has for apps".
    var tight: String? {
        guard memory.room > 0, memory.use > memory.room else { return nil }
        func gb(_ mb: Int) -> String { (Double(mb) / 1024).formatted(.number.precision(.fractionLength(0...1)).locale(Locale(identifier: "en_US"))) + " GB" }
        return "Your apps would use \(gb(memory.use)) of the \(gb(memory.room)) there is for them"
    }

    static func keys(in text: String) -> [String] {
        text.split { !($0.isLetter || $0.isNumber || $0 == "_") }.map(String.init)
            .filter { $0.range(of: #"^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$"#, options: .regularExpression) != nil && $0.count > 1 }
    }

    /// Typed out of sight: a password, a key, a token.
    static func isSecret(_ key: String) -> Bool {
        key.split(separator: "_").contains { ["PASSWORD", "PASSPHRASE", "SECRET", "TOKEN", "KEY", "AUTHKEY"].contains($0) }
    }
}

/// An app that was started, where it opens and what to do next (`api.Started`).
struct StartedApp: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
    let url: String?
    let next: String?
}

/// A step of an install (`install.Event`), in words.
struct InstallStep: Decodable, Sendable, Equatable {
    let step: Int
    let steps: Int
    let name: String
    let apps: [String]?
    let error: String?

    func words(_ appName: (String) -> String) -> String {
        switch name {
        case "env": "Saving your settings"
        case "folders": "Making the folders"
        case "networks": "Getting the network ready"
        case "start": "Starting " + (apps ?? []).map(appName).joined(separator: ", ")
        default: "Installing"
        }
    }

    /// How far, 0 to 1: never full before the computer says it's done.
    var fraction: Double { steps > 0 ? min(0.95, max(0, Double(step) / Double(steps + 1))) : 0 }
}
