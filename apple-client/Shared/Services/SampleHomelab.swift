import Foundation

// A made-up homelab that isn't there: for looking around before pairing (Look Around on the pairing screen, and
// the App Store's reviewers), and for the app's pictures. Every answer is read from Resources/SampleHomelab.json
// (scripts/make-screenshot-data.mjs makes it); nothing goes over the network, and nothing can be changed.

/// Paired with the sample homelab.
struct SampleCredentials: CredentialStore {
    func saveCredential(_ credential: DeviceCredential) throws {}
    func loadCredential() throws -> DeviceCredential? {
        guard let endpoint = try? ServerEndpoint.parse("https://homelab.example.com").endpoint else { return nil }
        return DeviceCredential(endpoint: endpoint, token: "a-sample-not-a-token", deviceID: "sample",
                                deviceName: "iPhone", pairedAt: Date(timeIntervalSinceNow: -30 * 86_400))
    }
    func deleteCredential() throws {}
    func deleteAll() throws {}
    func saveAwayApps(_ apps: [AwayApp]) throws {}
    func loadAwayApps() throws -> [AwayApp] { [] }
}

/// Unlocks without asking.
struct SampleOwner: OwnerAuthenticator {
    func availableMethod() -> BiometricAuthManager.Method { .faceID }
    func authenticate(reason: String) async throws {
        #if SCREENSHOTS
        // The lock screen's picture: it stays locked.
        if ScreenshotMode.shot == "lock" { throw BiometricAuthManager.AuthError.cancelled }
        #endif
    }
}

/// The sample homelab's answers, by method.
enum SampleData {
    struct Loaded: Sendable {
        var me = Data("{}".utf8)
        var answers: [String: Data] = [:]
        var cards: [String: Data] = [:]
    }

    static let loaded: Loaded = load()

    private static func load() -> Loaded {
        guard let file = PayeeLogos.resourceBundle.url(forResource: "SampleHomelab", withExtension: "json"),
              var text = try? String(contentsOf: file, encoding: .utf8)
        else { return Loaded() }
        // "@ago:<seconds>" is that long before now.
        let formatter = ISO8601DateFormatter()
        if let re = try? NSRegularExpression(pattern: #"@ago:(-?\d+)"#) {
            let ns = text as NSString
            var out = ""
            var last = 0
            for m in re.matches(in: text, range: NSRange(location: 0, length: ns.length)) {
                out += ns.substring(with: NSRange(location: last, length: m.range.location - last))
                let seconds = Double(ns.substring(with: m.range(at: 1))) ?? 0
                out += formatter.string(from: Date(timeIntervalSinceNow: -seconds))
                last = m.range.location + m.range.length
            }
            out += ns.substring(from: last)
            text = out
        }
        guard let root = (try? JSONSerialization.jsonObject(with: Data(text.utf8))) as? [String: Any] else { return Loaded() }
        func data(_ value: Any) -> Data {
            (try? JSONSerialization.data(withJSONObject: value, options: [.fragmentsAllowed])) ?? Data("null".utf8)
        }
        var loaded = Loaded()
        if let me = root["me"] { loaded.me = data(me) }
        for (method, answer) in root["answers"] as? [String: Any] ?? [:] {
            loaded.answers[method] = data(["result": answer])
        }
        for (name, card) in root["cards"] as? [String: Any] ?? [:] {
            loaded.cards[name] = data(card)
        }
        return loaded
    }
}

/// Answers every request from the sample homelab, in place of the network.
final class SampleURLProtocol: URLProtocol, @unchecked Sendable {
    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        guard let url = request.url else { return }
        let path = url.path
        let data = SampleData.loaded
        var type = "application/json"
        var body = Data(#"{"error":"This is a sample, so it stops here. Pair your own homelab to do this."}"#.utf8)
        // A page's picture is drawn without what it hasn't; a person looking around is told.
        #if SCREENSHOTS
        let missing = 200
        #else
        let missing = 400
        #endif
        var status = missing
        var finishes = true
        if path == "/api/me" {
            body = data.me
            status = 200
        } else if path == "/api/events" {
            // Open, with nothing new: Status comes from the Status call.
            type = "text/event-stream"
            body = Data(": sample\n\n".utf8)
            finishes = false
            status = 200
        } else if path.hasPrefix("/api/call/") {
            let method = String(path.dropFirst("/api/call/".count))
            if method == "StatusBoard" {
                type = "application/x-ndjson"
                body = statusBoard(data)
                status = 200
            } else if let answer = data.answers[method] {
                body = answer
                status = 200
            }
        }
        guard let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": type]) else { return }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: body)
        if finishes { client?.urlProtocolDidFinishLoading(self) }
    }

    override func stopLoading() {}

    /// Status, then each card asked for, as `StatusBoard` answers in lines.
    private func statusBoard(_ data: SampleData.Loaded) -> Data {
        var board = 0
        var wanted: [String] = []
        if let args = (try? JSONSerialization.jsonObject(with: requestBody())) as? [Any] {
            board = (args.first as? NSNumber)?.intValue ?? 0
            wanted = args.dropFirst().first as? [String] ?? []
        }
        var out = Data()
        if let status = data.answers["Status"] { out += status + Data("\n".utf8) }
        for name in wanted {
            guard let card = data.cards[name], let value = try? JSONSerialization.jsonObject(with: card, options: [.fragmentsAllowed]),
                  let line = try? JSONSerialization.data(withJSONObject: ["event": "status:card", "data": ["board": board, "name": name, "data": value]] as [String: Any])
            else { continue }
            out += line + Data("\n".utf8)
        }
        return out
    }

    private func requestBody() -> Data {
        if let body = request.httpBody { return body }
        guard let stream = request.httpBodyStream else { return Data() }
        var body = Data()
        stream.open()
        defer { stream.close() }
        var buffer = [UInt8](repeating: 0, count: 4096)
        while stream.hasBytesAvailable {
            let n = stream.read(&buffer, maxLength: buffer.count)
            if n <= 0 { break }
            body.append(buffer, count: n)
        }
        return body
    }
}

#if SCREENSHOTS
// Only with the SCREENSHOTS flag (the "Apple client" workflow's screenshots job): the app opens on the sample, at
// the page asked for. Nothing below is in the app people run.

/// What to show: `-shot <name>` when the app is launched.
enum ScreenshotMode {
    /// A tab (status, backups, finances, setup, settings) or a page of
    /// Finances (transactions, transaction, budgets, bills, accounts, investments, goals).
    static let shot: String? = value(after: "-shot")
    /// Whether the shot is a page of Finances: on the iPad, on the right beside its home.
    static var isFinancePage: Bool {
        ["transactions", "transaction", "budgets", "bills", "accounts", "investments", "goals", "recurring",
         "spending", "inbox", "cashflow", "review", "calendar", "paychecks"].contains(shot ?? "")
    }
    /// Amounts kept hidden, as Finances opens.
    static let hidesAmounts = ProcessInfo.processInfo.arguments.contains("-hidden")

    private static func value(after flag: String) -> String? {
        let args = ProcessInfo.processInfo.arguments
        guard let i = args.firstIndex(of: flag), args.indices.contains(i + 1) else { return nil }
        return args[i + 1]
    }
}
#endif
