import Foundation
import Observation

/// Settings › Alerts on this device: each switch is shown changed at once,
/// sent to the computer in turn, and put back when the computer refuses.
@MainActor
@Observable
final class AlertSettingsViewModel {
    private(set) var settings: AlertSettings?
    private(set) var problem: String?

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private let authorize: @MainActor (String) async -> Bool
    /// Face ID was asked for this visit: a page of switches asks once.
    @ObservationIgnored private var isAuthorized = false
    @ObservationIgnored private var waiting = 0
    @ObservationIgnored private var last: Task<Void, Never>?

    init(api: APIClient, authorize: @escaping @MainActor (String) async -> Bool) {
        self.api = api
        self.authorize = authorize
    }

    func load() async {
        guard waiting == 0 else { return }
        do {
            let read = try await api.alertSettings()
            // A switch tapped while it was read is newer.
            guard waiting == 0 else { return }
            settings = read
            problem = nil
        } catch {
            problem = APIError.from(error).errorDescription
        }
    }

    func setKind(_ id: String, _ edit: (inout AlertChoice) -> Void) {
        guard var next = settings, let i = next.kinds.firstIndex(where: { $0.id == id }) else { return }
        edit(&next.kinds[i].choice)
        send(next, ["kind": .string(id), "choice": next.kinds[i].choice.json])
    }

    func setDevice(_ id: String, _ edit: (inout AlertDevice) -> Void) {
        guard var next = settings, let i = next.devices.firstIndex(where: { $0.id == id }) else { return }
        edit(&next.devices[i])
        send(next, ["device": .string(id), "alerts": next.devices[i].json])
    }

    func setScreen(_ on: Bool) { change(["screen": .bool(on)]) { $0.screen = on } }
    func setScreenSound(_ on: Bool) { change(["screenSound": .bool(on)]) { $0.screenSound = on } }
    func setSummaryHour(_ hour: Int) { change(["summaryHour": .number(Double(hour))]) { $0.summaryHour = hour } }
    func setQuiet(_ quiet: QuietHours) { change(["quiet": .string(quiet.text)]) { $0.quiet = quiet } }
    /// The computer says until when.
    func pause(_ pause: AlertPause) { change(["pause": .number(Double(pause.rawValue))]) { _ in } }
    func resume() { change(["pause": .number(0)]) { $0.pausedUntil = nil } }

    private func change(_ sent: [String: JSONValue], _ edit: (inout AlertSettings) -> Void) {
        guard var next = settings else { return }
        edit(&next)
        send(next, sent)
    }

    private func send(_ next: AlertSettings, _ sent: [String: JSONValue]) {
        settings = next
        problem = nil
        waiting += 1
        let before = last
        last = Task {
            await before?.value
            var refused: String?
            if !isAuthorized { isAuthorized = await authorize("Change the homelab's alerts.") }
            if isAuthorized {
                do {
                    let answer = try await api.setAlerts(sent)
                    if waiting == 1 { settings = answer }
                } catch {
                    let apiError = APIError.from(error)
                    Log.ui.error("SetAlerts failed: \(apiError.logName, privacy: .public)")
                    refused = apiError.errorDescription
                }
            }
            waiting -= 1
            // Not changed: what is so now is read again, and why stays said.
            if refused != nil || !isAuthorized {
                await load()
                if let refused { problem = refused }
            }
        }
    }
}
