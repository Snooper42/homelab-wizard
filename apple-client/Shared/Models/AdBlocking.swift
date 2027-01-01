import Foundation

/// Whether AdGuard Home blocks ads now (`AdBlocking`, core.Blocking): on,
/// paused until a moment, off with no end, or why it can't be read.
struct AdBlocking: Decodable, Equatable, Sendable {
    enum State: Equatable, Sendable {
        case on
        /// AdGuard Home turns it back on by itself then.
        case paused(until: Date)
        /// Turned off in AdGuard Home, with no end.
        case off
        case refusedSignIn
        case silent
    }

    let state: State

    private enum CodingKeys: String, CodingKey { case on, until, problem }

    init(state: State) { self.state = state }

    init(from decoder: Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        let until = try values.decodeIfPresent(String.self, forKey: .until) ?? ""
        switch try values.decodeIfPresent(String.self, forKey: .problem) ?? "" {
        case "": break
        case "signin": state = .refusedSignIn; return
        default: state = .silent; return
        }
        if try values.decode(Bool.self, forKey: .on) {
            state = .on
        } else if until.isEmpty {
            state = .off
        } else if let end = ISO8601DateFormatter().date(from: until) {
            state = .paused(until: end)
        } else {
            throw DecodingError.dataCorruptedError(forKey: .until, in: values, debugDescription: "not a moment")
        }
    }

    /// The state in a word, nil while it can't be read.
    var word: String? {
        switch state {
        case .on: "On"
        case .paused: "Paused"
        case .off: "Off"
        case .refusedSignIn, .silent: nil
        }
    }
}

/// How long ad blocking may be paused for (core.Pauses): every pause ends by itself.
enum AdPause: Int, CaseIterable, Identifiable, Sendable {
    case five = 5, thirty = 30, hour = 60

    var id: Int { rawValue }

    /// A button's words.
    var title: String { self == .hour ? "1 hour" : "\(rawValue) min" }
    /// As it's said aloud, and in the Face ID question.
    var spoken: String { self == .hour ? "1 hour" : "\(rawValue) minutes" }
}
