import Foundation
import Observation

/// Connect apps (`Wire`, `WireSeerr`): the links come in as each is made, and what it answers whole is what counts.
@MainActor
@Observable
final class ConnectAppsViewModel {
    private(set) var links: [WireLink] = []
    private(set) var isRunning = false
    /// Whether it has run to its end since the page opened.
    private(set) var hasRun = false
    private(set) var error: String?
    private(set) var successCount = 0
    private(set) var failureCount = 0

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private let device: @MainActor () -> DeviceInfo?
    @ObservationIgnored private let authorize: @MainActor (String) async -> Bool

    init(api: APIClient, device: @escaping @MainActor () -> DeviceInfo?, authorize: @escaping @MainActor (String) async -> Bool) {
        self.api = api
        self.device = device
        self.authorize = authorize
    }

    /// This device may make changes, and the computer connects apps for it.
    var canConnect: Bool { device()?.canChange == true && device()?.computer?.answers("Wire") == true }

    /// The links' fixes this page can do: the rest are said, and done on the computer.
    static let fixes = ["inbox-arrive": "File Downloads as They Arrive", "qbit-password": "Give qBittorrent Its Password"]

    func connect() async {
        await run("Wire", [], reason: "Connect your apps to each other.")
    }

    /// Signs Seerr in with a Jellyfin administrator's name and password: used for this run, kept nowhere.
    func signSeerrIn(user: String, password: String) async {
        let user = user.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !user.isEmpty else { return }
        await run("WireSeerr", [.string(user), .string(password)], reason: "Sign Seerr in.")
    }

    /// Does a link's fix, then connects again.
    func fix(_ name: String) async {
        guard !isRunning, canConnect, let title = Self.fixes[name] else { return }
        guard await authorize("\(title).") else { return }
        isRunning = true
        do {
            switch name {
            case "inbox-arrive": _ = try await api.saveSettings(["TIDY_INBOX_WHEN": "arrive"])
            default: try await api.fixQbitPassword()
            }
            isRunning = false
            await connect()
        } catch {
            isRunning = false
            fail(error)
        }
    }

    private func run(_ method: String, _ arguments: [JSONValue], reason: String) async {
        guard !isRunning, canConnect, await authorize(reason), !isRunning else { return }
        isRunning = true
        defer { isRunning = false }
        links = []
        error = nil
        do {
            for try await line in try await api.job(method, arguments) {
                switch line {
                case .event("link", let v): if let l = v.read(WireLink.self) { links.append(l) }
                case .event: break
                case .result(let v): links = v.read([WireLink].self) ?? links
                case .failed(let message): throw APIError.actionFailed(message: APIError.sanitize(message) ?? "", log: [])
                }
            }
            hasRun = true
            successCount += 1
        } catch {
            fail(error)
        }
    }

    private func fail(_ error: Error) {
        let apiError = APIError.from(error)
        Log.ui.error("Connect apps failed: \(apiError.logName, privacy: .public)")
        self.error = apiError.errorDescription
        failureCount += 1
    }
}
