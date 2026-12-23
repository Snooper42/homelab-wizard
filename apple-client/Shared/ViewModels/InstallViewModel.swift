import Foundation
import Observation

/// Adding one app: its plan, read again as a setting is filled in, then the install, followed to its end. What's typed
/// goes with the call and is kept nowhere.
@MainActor
@Observable
final class InstallViewModel {
    enum Phase: Equatable {
        case planning
        case ready
        case installing(InstallStep?)
        case done([StartedApp])
        /// The link was lost: the computer carries on by itself.
        case carryingOn
    }

    let app: String
    private(set) var phase = Phase.planning
    private(set) var plan: InstallPlan?
    private(set) var error: String?
    /// The settings asked for, kept while they're typed.
    private(set) var asks: [String] = []
    var typed: [String: String] = [:]
    private(set) var successCount = 0
    private(set) var failureCount = 0

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private let authorize: @MainActor (String) async -> Bool
    @ObservationIgnored private let didFinish: @MainActor () async -> Void
    @ObservationIgnored private var asked = 0

    init(app: String, api: APIClient, authorize: @escaping @MainActor (String) async -> Bool, didFinish: @escaping @MainActor () async -> Void) {
        self.app = app
        self.api = api
        self.authorize = authorize
        self.didFinish = didFinish
    }

    private var arguments: [JSONValue] {
        let set = typed.filter { !$0.value.isEmpty }.mapValues { JSONValue.string($0) }
        return [.array([.string(app)]), .object(set)]
    }

    var canInstall: Bool { phase == .ready && plan?.starts(app) == true }
    var isInstalling: Bool { if case .installing = phase { true } else { false } }

    /// What adding it would do; nothing changes.
    func read() async {
        guard !isInstalling else { return }
        asked += 1
        let mine = asked
        phase = .planning
        error = nil
        do {
            let p = try await api.call("Plan", arguments, as: InstallPlan.self)
            guard mine == asked else { return }
            plan = p
            for key in p.asks where !asks.contains(key) { asks.append(key) }
            phase = .ready
        } catch {
            guard mine == asked else { return }
            fail(error)
            phase = .ready
        }
    }

    func install(name: String) async {
        guard canInstall, await authorize("Install \(name)."), canInstall else { return }
        phase = .installing(nil)
        error = nil
        do {
            for try await line in try await api.job("Install", arguments) {
                switch line {
                case .event("progress", let v): if let step = v.read(InstallStep.self) { phase = .installing(step) }
                case .event: break
                case .result(let v): finish(v.read([StartedApp].self) ?? [])
                case .failed(let message): throw APIError.actionFailed(message: APIError.sanitize(message) ?? "", log: [])
                }
            }
        } catch {
            let apiError = APIError.from(error)
            if case .transport = apiError {
                phase = .carryingOn
                typed = [:]
            } else {
                fail(apiError)
                phase = .ready
            }
        }
        await didFinish()
    }

    private func finish(_ started: [StartedApp]) {
        typed = [:]
        phase = .done(started)
        successCount += 1
    }

    private func fail(_ error: Error) {
        let apiError = APIError.from(error)
        Log.ui.error("Adding an app failed: \(apiError.logName, privacy: .public)")
        self.error = apiError.errorDescription
        failureCount += 1
    }
}
