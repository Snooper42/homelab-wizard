import Foundation
import Observation

/// Start, Stop and Restart, run the way the computer runs them:
///
/// - A tap answers at once. The row says what it's doing ("Restarting…")
///   until Status is read again. A failure puts the row back and says why,
///   with Details for the command's output.
/// - Stop is confirmed first. Afterwards it offers Undo for 10 seconds,
///   30 with VoiceOver or Switch Control on.
/// - One change at a time, as on the computer: every button is disabled
///   while one runs.
/// - The owner authenticates for changes (`AppCoordinator.authorizeChange`).
///   A look-only device gets no buttons, only how to allow changes.
///
/// It belongs to the dashboard, so locking (which removes the dashboard)
/// drops every pending state and command output with it.
@MainActor
@Observable
final class AppActionsViewModel {
    struct Pending: Equatable {
        let action: AppAction
        /// Set when it failed. The row then says this, and the app is as before.
        var failure: String?
    }

    struct UndoOffer: Equatable, Identifiable {
        let id = UUID()
        /// The apps just stopped: one, or a group.
        let apps: [AppStatus]
        /// Set for Stop for a while.
        let until: StopChoice?
    }

    /// A group action under way: "Restarting 2 of 5…".
    struct GroupProgress: Equatable {
        let action: AppAction
        var at: Int
        let of: Int

        var label: String { "\(action.progressTitle.dropLast()) \(at + 1) of \(of)…" }
    }

    private(set) var pending: [AppStatus.ID: Pending] = [:]
    private(set) var isBusy = false
    private(set) var undo: UndoOffer?
    /// A Stop or Roll back waiting for confirmation, for one app or a group.
    struct Confirmation: Identifiable {
        let id = UUID()
        let action: AppAction
        let apps: [AppStatus]
        var until: StopChoice? = nil
        /// How many play something from it now: a Stop or Restart cuts them off.
        var playing = 0

        var title: String {
            apps.count == 1 ? action.confirmationTitle(for: apps[0]) : "\(action.title) \(apps.count) apps?"
        }

        var button: String {
            apps.count == 1 ? "\(action.title) \(apps[0].name)" : "\(action.title) All \(apps.count)"
        }

        var message: String {
            if apps.count == 1, playing > 0, action == .stop || action == .restart {
                let now = "\(playing) playing now: that stops."
                return action == .stop ? "\(now) \(apps[0].name) stays stopped until you start it again." : now
            }
            if apps.count == 1 { return action.confirmationMessage(for: apps[0]) }
            let names = apps.prefix(6).map(\.name).joined(separator: ", ") + (apps.count > 6 ? ", …" : "")
            return "\(names). Nothing starts them again by itself until you do. Anyone using them right now loses them."
        }
    }

    private(set) var group: GroupProgress?
    /// How many play something from the app whose page is open, once known.
    private(set) var playing: [AppStatus.ID: Int] = [:]

    var confirmation: Confirmation?
    /// A setting being saved, as the person set it, shown until Status agrees.
    private(set) var settingOverrides: [String: Bool] = [:]
    private(set) var settingErrors: [AppStatus.ID: String] = [:]
    /// These go up by one per outcome, to trigger haptics.
    private(set) var successCount = 0
    private(set) var failureCount = 0

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private let liveEvents: LiveEventManager
    @ObservationIgnored private let device: @MainActor () -> DeviceInfo?
    @ObservationIgnored private let authorize: @MainActor (String) async -> Bool
    @ObservationIgnored private var undoTask: Task<Void, Never>?

    static let undoFor: Duration = .seconds(10)
    /// With VoiceOver or Switch Control, reaching Undo takes longer.
    static let undoForAssistive: Duration = .seconds(30)

    init(
        api: APIClient,
        liveEvents: LiveEventManager,
        device: @escaping @MainActor () -> DeviceInfo?,
        authorize: @escaping @MainActor (String) async -> Bool
    ) {
        self.api = api
        self.liveEvents = liveEvents
        self.device = device
        self.authorize = authorize
    }

    // MARK: What to offer

    /// Whether this device may make changes. False until the computer says
    /// so (`/api/me`), so nothing shows before then.
    var canChange: Bool { device()?.canChange == true }

    func available(for app: AppStatus) -> [AppAction] {
        canChangeApps ? AppAction.available(for: app) : []
    }

    /// Whether the computer answers `method` (`/api/me`'s `computer`). True
    /// when it doesn't say: one older than that is asked everything.
    func computerAnswers(_ method: String) -> Bool { device()?.computer?.answers(method) ?? true }

    /// Start, Stop, Restart and Roll back: this device may, and the computer can.
    var canChangeApps: Bool { canChange && computerAnswers("AppAction") }

    /// Open on the Computer: a phone allowed to change
    /// things, on a computer that answers it; no Face ID, since it changes no data.
    var canOpenOnComputer: Bool { canChange && device()?.computer?.answers("OpenOnComputer") == true }
    /// What the last Open on the Computer said, under its button.
    private(set) var openedOnComputer: String?

    /// Asks the computer's window to show link (an app's page).
    func openOnComputer(_ link: String) async {
        do {
            try await api.openOnComputer(link)
            openedOnComputer = "Opened on the computer."
        } catch {
            openedOnComputer = APIError.from(error).errorDescription ?? "The computer didn't open it."
        }
    }

    /// Snooze… on a failing check: this device may, and the computer can.
    var canSnooze: Bool { canChange && computerAnswers("SnoozeCheck") }

    /// Stop for a while (StopUntil), where the computer can.
    var canStopForAWhile: Bool { computerAnswers("StopUntil") }

    /// Whether the computer says it serves `feature` (`/api/me`'s
    /// `computer.features`). False when it doesn't say.
    func computerHas(_ feature: String) -> Bool { device()?.computer?.features.contains(feature) == true }

    /// An app's settings (SetAppSetting), where the computer can. Its reach
    /// only where the computer takes "away".
    func settings(for app: AppStatus) -> [AppSetting] {
        guard computerAnswers("SetAppSetting") else { return [] }
        let all = AppSetting.available(for: app)
        return computerHas("away") ? all : all.filter { $0 != .away }
    }

    /// Update, behind what it brings: a running container app, on a device
    /// allowed changes whose computer answers both calls.
    func canUpdate(_ app: AppStatus) -> Bool {
        canChangeApps && computerAnswers("ReleaseNotes") && !app.isNative && app.isRunning && AppStatus.isValidID(app.id)
    }

    /// What updating `app` brings, for `UpdateNotesSheet`.
    func releaseNotes(for app: AppStatus) async throws -> ReleasePreview {
        try await api.releaseNotes(appID: app.id)
    }

    // MARK: Sign-in details

    /// An app's Sign-in details, to look at: the owner's phone or iPad, paired
    /// over https, from a computer that answers it (never a member's phone or a wall screen).
    var canSeeSignIns: Bool {
        guard let me = device(), !me.isMember, !me.unencrypted else { return false }
        return me.computer?.answers("SignInDetails") == true
    }

    /// Copy and the Saved tick: one that may also make changes.
    var canCopySignIns: Bool {
        canSeeSignIns && canChange && device()?.computer?.answers("CopySignIn") == true
            && device()?.computer?.answers("MarkSignInSaved") == true
    }

    func signIns(for app: AppStatus) async throws -> [SignInDetail] {
        try await api.signInDetails(appID: app.id)
    }

    /// Face ID first, then the value straight onto this device's clipboard
    /// (not Universal Clipboard), gone after 90 seconds; never shown or kept
    /// here. False when Face ID was cancelled; throws when the computer refused.
    func copySignIn(_ row: SignInDetail, appName: String) async throws -> Bool {
        guard canCopySignIns else { return false }
        guard await authorize("Copy one of \(appName)'s sign-in details") else { return false }
        let value = try await api.copySignIn(appID: row.app, key: row.key)
        Clipboard.copy(value, sensitive: true, for: Clipboard.secretLifetime)
        return true
    }

    func markSignIn(_ row: SignInDetail, saved: Bool) async throws {
        guard canCopySignIns else { return }
        try await api.markSignInSaved(appID: row.app, key: row.key, saved: saved)
    }

    /// Who uses an app: the owner's phone or iPad, paired over https, from a
    /// computer that answers it (a member's phone and a wall screen never ask).
    var canSeeAppPeople: Bool {
        guard let me = device(), !me.isMember, !me.unencrypted else { return false }
        return me.computer?.answers("AppPeople") == true
    }

    /// The apps that can say how many play from them, as the computer's `internal/playing`.
    static let playsMedia: Set<AppStatus.ID> = ["jellyfin", "navidrome", "decypharr"]

    /// Reads how many play from `app` now, every half minute while its page is
    /// open: the owner's device over https, from a computer that answers it.
    func watchPlaying(_ app: AppStatus) async {
        guard Self.playsMedia.contains(app.id), app.isRunning, let me = device(), !me.isMember, !me.unencrypted,
              me.computer?.answers("Playing") == true
        else { return }
        defer { playing[app.id] = nil }
        while !Task.isCancelled {
            await readPlaying(app)
            try? await Task.sleep(for: .seconds(30))
        }
    }

    /// Unanswered, it's not known, and nothing more is asked than before.
    func readPlaying(_ app: AppStatus) async {
        playing[app.id] = try? await api.playing(appID: app.id)
    }

    /// Ad Blocking on AdGuard Home's page: as Who Uses It, the owner's device over https.
    var canSeeAds: Bool {
        guard let me = device(), !me.isMember, !me.unencrypted else { return false }
        return me.computer?.answers("AdBlocking") == true
    }

    var canPauseAds: Bool { canSeeAds && canChange && computerAnswers("PauseAdBlocking") }

    func adBlocking() async throws -> AdBlocking { try await api.adBlocking() }

    /// Pauses ad blocking for the whole house, or turns it back on (nil), after
    /// Face ID. Nil when that was declined: nothing changed.
    func pauseAds(_ pause: AdPause?) async throws -> AdBlocking? {
        guard canPauseAds, await authorize(pause.map { "Pause ad blocking for \($0.spoken)." } ?? "Turn ad blocking back on.") else { return nil }
        do {
            let now = try await api.pauseAdBlocking(pause)
            successCount += 1
            return now
        } catch {
            Log.ui.error("PauseAdBlocking failed: \(APIError.from(error).logName, privacy: .public)")
            failureCount += 1
            throw error
        }
    }

    /// Who uses `app`, for its page's Who Uses It.
    func appPeople(for app: AppStatus) async throws -> AppPeople {
        try await api.appPeople(appID: app.id)
    }

    /// Updates `app` once its notes were shown: Face ID first, as every change.
    func update(_ app: AppStatus) async {
        guard canUpdate(app) else { return }
        await run(.update, on: app, checkAvailability: false)
    }

    /// For a device allowed changes whose computer can't make them yet:
    /// update it. Nil otherwise.
    func updateHint(for app: AppStatus) -> String? {
        guard canChange, !AppAction.available(for: app).isEmpty,
              let computer = device()?.computer, !computer.answers("AppAction")
        else { return nil }
        let line = "Update Homelab Wizard on the computer to start and stop apps from here"
        return computer.version.isEmpty ? line + "." : line + ": it has \(computer.version)."
    }

    /// What a stopped app offers on its row and page: Start, on a device
    /// allowed changes whose computer can start apps; on one that only looks,
    /// where to start it (`.lookonly` in web/src/status/AppList.tsx).
    enum StoppedOffer: Equatable {
        case start, fromComputer

        var words: String {
            switch self {
            case .start: AppAction.start.title
            case .fromComputer: "Start it from the computer"
            }
        }
    }

    /// Nil while it runs, for one Start isn't for (a native app), before the
    /// computer has said what this device may do, and where the computer
    /// can't start apps from here yet (`updateHint` says so on its page).
    func stoppedOffer(for app: AppStatus) -> StoppedOffer? {
        guard AppAction.available(for: app).contains(.start), let device = device() else { return nil }
        if !device.canChange { return .fromComputer }
        return canChangeApps ? .start : nil
    }

    /// For a look-only device, how to allow it changes. Nil when it already
    /// may, or when there's nothing to change on this app anyway.
    func lookOnlyHint(for app: AppStatus) -> String? {
        guard let device = device(), !device.canChange, !AppAction.available(for: app).isEmpty else { return nil }
        return "This device can only look. To let it start and stop apps, run this on the computer: homelab phone allow \(device.id)"
    }

    // MARK: Running

    /// From a button: Stop and Roll back ask for confirmation first, and so
    /// does Restart while somebody plays from it. The others run.
    func request(_ action: AppAction, on app: AppStatus) {
        let now = playing[app.id] ?? 0
        if action.needsConfirmation || (action == .restart && now > 0) {
            confirmation = Confirmation(action: action, apps: [app], playing: now)
        } else {
            Task { await run(action, on: app) }
        }
    }

    /// Stop for a while: no confirmation, because choosing a time is
    /// deliberate (as on the computer).
    func stop(_ app: AppStatus, until choice: StopChoice) {
        Task { await run(.stop, on: app, until: choice) }
    }

    func confirm() {
        guard let pending = confirmation else { return }
        confirmation = nil
        if pending.apps.count == 1 {
            Task { await run(pending.action, on: pending.apps[0], until: pending.until) }
        } else {
            Task { await runGroup(pending.action, on: pending.apps, until: pending.until) }
        }
    }

    /// From a group menu: Stop asks for confirmation first, Stop for a
    /// while (a time chosen) and the others run.
    func requestGroup(_ action: AppAction, on apps: [AppStatus], until: StopChoice? = nil) {
        let targets = AppAction.groupTargets(action, in: apps)
        guard !targets.isEmpty else { return }
        if action == .stop && until == nil {
            confirmation = Confirmation(action: action, apps: targets)
        } else {
            Task { await runGroup(action, on: targets, until: until) }
        }
    }

    /// Runs `action` on each app in turn, as the computer does: one change
    /// at a time, stopping at the first that fails. It authenticates once.
    func runGroup(_ action: AppAction, on apps: [AppStatus], until: StopChoice? = nil, checkAvailability: Bool = true) async {
        let targets = checkAvailability ? AppAction.groupTargets(action, in: apps) : apps.filter { AppStatus.isValidID($0.id) }
        guard !isBusy, canChange, !targets.isEmpty else { return }
        isBusy = true
        let reason = "\(action.title) \(targets.count) apps on your homelab."
        guard await authorize(reason) else {
            isBusy = false
            return
        }
        var done: [AppStatus] = []
        group = GroupProgress(action: action, at: 0, of: targets.count)
        for (i, app) in targets.enumerated() {
            group?.at = i
            pending[app.id] = Pending(action: action)
            do {
                _ = try await api.perform(action, appID: app.id, until: action == .stop ? until : nil)
                done.append(app)
            } catch {
                let apiError = APIError.from(error)
                var message = apiError.errorDescription ?? "It didn't work."
                if case .actionFailed(let text, _) = apiError { message = text }
                Log.ui.error("Group \(action.rawValue, privacy: .public) stopped at \(i, privacy: .public): \(apiError.logName, privacy: .public)")
                pending[app.id] = Pending(action: action, failure: message)
                failureCount += 1
                break
            }
        }
        group = nil
        isBusy = false
        if !done.isEmpty { successCount += 1 }
        if action == .stop, !done.isEmpty { offerUndo(for: done, until: until) }
        await liveEvents.refreshNow()
        for app in done where pending[app.id]?.failure == nil {
            pending[app.id] = nil
        }
    }

    /// Undo after a stop starts the app again. That's still a change, so
    /// it goes through authorization like any other.
    func performUndo() {
        guard let offer = undo else { return }
        dropUndo()
        let apps = offer.apps.map { app in liveEvents.status?.apps.first { $0.id == app.id } ?? app }
        if apps.count == 1 {
            Task { await run(.start, on: apps[0], checkAvailability: false) }
        } else {
            Task { await runGroup(.start, on: apps, checkAvailability: false) }
        }
    }

    func dropUndo() {
        undoTask?.cancel()
        undoTask = nil
        undo = nil
    }

    func dismissFailure(for app: AppStatus) {
        if pending[app.id]?.failure != nil { pending[app.id] = nil }
    }

    func run(_ action: AppAction, on app: AppStatus, until: StopChoice? = nil, checkAvailability: Bool = true) async {
        guard !isBusy, canChange else { return }
        // The status may have changed since the button was drawn.
        if checkAvailability {
            let current = liveEvents.status?.apps.first { $0.id == app.id } ?? app
            guard AppAction.available(for: current).contains(action) else { return }
        }
        // Busy before the prompt, so a second tap can't open a second prompt.
        isBusy = true
        let reason = until.map { "Stop \(app.name) \($0.label.lowercased())." } ?? "\(action.title) \(app.name) on your homelab."
        guard await authorize(reason) else {
            isBusy = false
            return
        }

        pending[app.id] = Pending(action: action)
        do {
            _ = try await api.perform(action, appID: app.id, until: until)
            successCount += 1
            isBusy = false
            if action == .stop { offerUndo(for: [app], until: until) }
            // Wait for Status to show the result, then drop "Stopping…".
            await liveEvents.refreshNow()
            if pending[app.id]?.failure == nil { pending[app.id] = nil }
        } catch {
            let apiError = APIError.from(error)
            let message: String
            switch apiError {
            case .actionFailed(let text, _):
                message = text
            case .transport(.timedOut):
                // It may well still be running, or waiting its turn behind
                // another job. A change isn't retried.
                message = "The computer is still working on it, or waiting for another job to finish first. The status will show the result when it's done."
            default:
                message = apiError.errorDescription ?? "It didn't work."
            }
            Log.ui.error("\(action.rawValue, privacy: .public) failed: \(apiError.logName, privacy: .public)")
            pending[app.id] = Pending(action: action, failure: message)
            failureCount += 1
            isBusy = false
            // A 401 here unpairs through the refresh, as anywhere else.
            await liveEvents.refreshNow()
        }
    }

    // MARK: Settings

    private static func key(_ setting: AppSetting, _ id: AppStatus.ID) -> String { "\(id)|\(setting.rawValue)" }

    /// The value to show: the one being saved, or Status's.
    func value(of setting: AppSetting, for app: AppStatus) -> Bool {
        settingOverrides[Self.key(setting, app.id)] ?? setting.isOn(for: app)
    }

    func isSaving(_ setting: AppSetting, for app: AppStatus) -> Bool {
        settingOverrides[Self.key(setting, app.id)] != nil
    }

    func set(_ setting: AppSetting, on: Bool, for app: AppStatus) async {
        guard !isBusy, canChange, settings(for: app).contains(setting) else { return }
        isBusy = true
        guard await authorize(setting.reason(on: on, app: app)) else {
            isBusy = false
            return
        }
        let key = Self.key(setting, app.id)
        settingOverrides[key] = on
        settingErrors[app.id] = nil
        do {
            _ = try await api.setAppSetting(setting, on: on, appID: app.id)
            successCount += 1
            isBusy = false
            await liveEvents.refreshNow()
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("SetAppSetting failed: \(apiError.logName, privacy: .public)")
            settingErrors[app.id] = apiError.errorDescription
            failureCount += 1
            isBusy = false
        }
        // Status now says what it is (or the switch goes back, on failure).
        settingOverrides[key] = nil
    }

    /// What went wrong with the last snooze, said under the check.
    private(set) var snoozeError: String?

    /// Snoozes a failing check's alerts (`hours` from snoozeChoices), after
    /// Face ID, as Snooze… on the computer. True when the computer took it.
    func snooze(_ check: String, hours: Int) async -> Bool {
        guard !isBusy, canSnooze, WatchdogSummary.snoozeChoices(snoozed: true).contains(where: { $0.hours == hours }) else { return false }
        isBusy = true
        defer { isBusy = false }
        guard await authorize(WatchdogSummary.snoozeReason(check, hours: hours)) else { return false }
        snoozeError = nil
        do {
            try await api.snoozeCheck(check, hours: hours)
            successCount += 1
            return true
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("SnoozeCheck failed: \(apiError.logName, privacy: .public)")
            snoozeError = apiError.errorDescription
            failureCount += 1
            return false
        }
    }

    /// Adding the app `id`: nil where this device can't, or the computer doesn't answer it.
    func installer(of id: AppStatus.ID) -> InstallViewModel? {
        guard canChange, let computer = device()?.computer, computer.answers("Plan"), computer.answers("Install"), AppStatus.isValidID(id) else { return nil }
        return InstallViewModel(app: id, api: api, authorize: authorize, didFinish: { [weak self] in await self?.liveEvents.refreshNow() })
    }

    /// Ticking a free program: this device may, and the computer keeps it.
    var canTickFree: Bool { canChange && device()?.computer?.answers("SetFreeSoftware") == true }
    /// Why the last tick wasn't kept, said on Subscriptions.
    private(set) var freeError: String?

    /// Says whether a free program stands in for a paid one. True when the computer kept it.
    func tickFree(_ replaces: String, used: Bool) async -> Bool {
        guard !isBusy, canTickFree else { return false }
        isBusy = true
        defer { isBusy = false }
        guard await authorize("Change what your free software replaces.") else { return false }
        freeError = nil
        do {
            try await api.setFreeSoftware(replaces, used: used)
            successCount += 1
            return true
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("SetFreeSoftware failed: \(apiError.logName, privacy: .public)")
            freeError = apiError.errorDescription
            failureCount += 1
            return false
        }
    }

    /// Remove Old Containers: this device may, and the computer gives its rows.
    var canCleanUp: Bool { canChange && device()?.computer?.answers("CleanupPlan") == true }

    /// Check Now on the watchdog's card: this device may, and the computer says it can.
    var canCheckNow: Bool { canChange && device()?.computer?.answers("CheckNow") == true }
    private(set) var isChecking = false
    /// Why the last Check Now didn't run, said under it.
    private(set) var checkError: String?

    /// Runs the watchdog's checks now. No Face ID: it changes and restarts nothing.
    func checkNow() async {
        guard !isChecking, canCheckNow else { return }
        isChecking = true
        defer { isChecking = false }
        checkError = nil
        do {
            try await api.checkNow()
            successCount += 1
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("CheckNow failed: \(apiError.logName, privacy: .public)")
            checkError = apiError.errorDescription
            failureCount += 1
        }
    }

    private func offerUndo(for apps: [AppStatus], until: StopChoice?) {
        undoTask?.cancel()
        let offer = UndoOffer(apps: apps, until: until)
        undo = offer
        undoTask = Task { [weak self] in
            try? await Task.sleep(for: AssistiveTech.isRunning ? Self.undoForAssistive : Self.undoFor)
            guard !Task.isCancelled, let self, self.undo?.id == offer.id else { return }
            self.undo = nil
        }
    }
}
