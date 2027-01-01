import Foundation

/// Settings › Alerts, as the computer answers `AlertSettings` (internal/
/// alertset's View): each kind of alert with what was chosen for it, when
/// alerts come, and the devices that take them.
struct AlertSettings: Decodable, Sendable, Equatable {
    var kinds: [AlertKind]
    /// Alerts show on the homelab's own screen, and with a sound.
    var screen: Bool
    var screenSound: Bool
    var quiet: QuietHours
    /// The hour the daily summary comes, 0 to 23.
    var summaryHour: Int
    /// Every alert but the serious ones is held back until then.
    var pausedUntil: Date?
    var devices: [AlertDevice]
    /// This device may change what holds for everyone.
    let mayChange: Bool

    private enum CodingKeys: String, CodingKey { case kinds, screen, screenSound, quiet, summaryHour, pausedUntil, devices, mayChange }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        kinds = try c.decode([AlertKind].self, forKey: .kinds)
        screen = try c.decodeIfPresent(Bool.self, forKey: .screen) ?? true
        screenSound = try c.decodeIfPresent(Bool.self, forKey: .screenSound) ?? false
        quiet = QuietHours(try c.decodeIfPresent(String.self, forKey: .quiet) ?? "")
        summaryHour = try c.decodeIfPresent(Int.self, forKey: .summaryHour) ?? 18
        pausedUntil = try c.decodeIfPresent(String.self, forKey: .pausedUntil).flatMap(GoTime.parse)
        devices = try c.decodeIfPresent([AlertDevice].self, forKey: .devices) ?? []
        mayChange = try c.decodeIfPresent(Bool.self, forKey: .mayChange) ?? false
    }

    /// Something waits for the daily summary, so its hour matters.
    var usesSummary: Bool { kinds.contains { !$0.choice.off && $0.choice.summary } }
}

/// A kind of alert ("Backups"), and what was chosen for it.
struct AlertKind: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
    let says: String
    /// Some of its alerts are serious, and sound at any hour.
    let serious: Bool
    /// It may come in the daily summary.
    let canWait: Bool
    var choice: AlertChoice

    private enum CodingKeys: String, CodingKey { case id, name, says, serious, canWait, choice }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        says = try c.decodeIfPresent(String.self, forKey: .says) ?? ""
        serious = try c.decodeIfPresent(Bool.self, forKey: .serious) ?? false
        canWait = try c.decodeIfPresent(Bool.self, forKey: .canWait) ?? false
        choice = try c.decodeIfPresent(AlertChoice.self, forKey: .choice) ?? AlertChoice()
    }

    /// The row's end, as the web page says it.
    func chosen(screen: Bool) -> String {
        if choice.off || (choice.phonesOff && (choice.screenOff || !screen)) { return "Off" }
        if choice.summary { return "Daily Summary" }
        if choice.phonesOff { return "Computer Only" }
        return choice.soundOff ? "Silent" : "On"
    }
}

/// What was chosen for a kind. The computer leaves out what is false.
struct AlertChoice: Codable, Sendable, Equatable {
    var off = false
    var screenOff = false
    var phonesOff = false
    var soundOff = false
    /// A serious one keeps to the quiet hours too.
    var waitsOff = false
    var summary = false

    init() {}

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        off = try c.decodeIfPresent(Bool.self, forKey: .off) ?? false
        screenOff = try c.decodeIfPresent(Bool.self, forKey: .screenOff) ?? false
        phonesOff = try c.decodeIfPresent(Bool.self, forKey: .phonesOff) ?? false
        soundOff = try c.decodeIfPresent(Bool.self, forKey: .soundOff) ?? false
        waitsOff = try c.decodeIfPresent(Bool.self, forKey: .waitsOff) ?? false
        summary = try c.decodeIfPresent(Bool.self, forKey: .summary) ?? false
    }

    var json: JSONValue {
        .object(["off": .bool(off), "screenOff": .bool(screenOff), "phonesOff": .bool(phonesOff),
                 "soundOff": .bool(soundOff), "waitsOff": .bool(waitsOff), "summary": .bool(summary)])
    }
}

/// A paired device that can take alerts, and what it hears.
struct AlertDevice: Decodable, Sendable, Equatable, Identifiable {
    let id: String
    let name: String
    /// Notifications are turned on there.
    let on: Bool
    let isMe: Bool
    /// The kinds it doesn't hear.
    var muted: [String]
    /// Its alerts say only which kind they are.
    var hidesDetails: Bool
    var noBadge: Bool

    private enum CodingKeys: String, CodingKey {
        case id, name, on, muted, noBadge
        case isMe = "me"
        case hidesDetails = "private"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        on = try c.decodeIfPresent(Bool.self, forKey: .on) ?? false
        isMe = try c.decodeIfPresent(Bool.self, forKey: .isMe) ?? false
        muted = try c.decodeIfPresent([String].self, forKey: .muted) ?? []
        hidesDetails = try c.decodeIfPresent(Bool.self, forKey: .hidesDetails) ?? false
        noBadge = try c.decodeIfPresent(Bool.self, forKey: .noBadge) ?? false
    }

    var json: JSONValue {
        .object(["muted": .array(muted.map { .string($0) }), "private": .bool(hidesDetails), "noBadge": .bool(noBadge)])
    }
}

/// QUIET_HOURS: "22-7", or "off".
struct QuietHours: Sendable, Equatable {
    var isOn: Bool
    var from = 22
    var to = 7

    init(_ text: String) {
        let parts = text.split(separator: "-").compactMap { Int($0.trimmingCharacters(in: .whitespaces)) }
        isOn = text.trimmingCharacters(in: .whitespaces).lowercased() != "off"
        if parts.count == 2, parts.allSatisfy({ (0...23).contains($0) }), parts[0] != parts[1] {
            from = parts[0]
            to = parts[1]
        }
    }

    var text: String { isOn ? "\(from)-\(to)" : "off" }
}

/// Pause Alerts' choices: hours, or until morning (the computer's -1).
enum AlertPause: Int, CaseIterable, Identifiable, Sendable {
    case hour = 1
    case fourHours = 4
    case morning = -1
    case day = 24

    var id: Int { rawValue }

    var label: String {
        switch self {
        case .hour: "For an Hour"
        case .fourHours: "For 4 Hours"
        case .morning: "Until Morning"
        case .day: "For a Day"
        }
    }
}
