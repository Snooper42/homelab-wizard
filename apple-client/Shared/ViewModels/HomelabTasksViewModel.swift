import Foundation
import Observation

/// Back up now, Test a restore, and Look for problems / Fix them (the
/// `Homelab` method). Each is a change: the device needs `canChange`, the
/// owner authenticates (`AppCoordinator.authorizeChange`), one runs at a
/// time, and none is retried.
///
/// Fix is two steps, as on the computer. The first run only looks, and
/// its plan is shown. Nothing changes until the person taps Fix These,
/// which runs `fix --apply`.
@MainActor
@Observable
final class HomelabTasksViewModel {
    struct Output: Identifiable {
        let id = UUID()
        let task: HomelabTask
        var title: String
        var lines: [String]
        let failed: Bool
        /// A plan (Fix, Update all) that hasn't been applied yet.
        var isPreview: Bool
        /// Why a job didn't finish, first: the computer's own ! and ✗ lines.
        var outcome: TaskOutcome? = nil
        /// Its rows, one per app; nil from a computer that sends none.
        var plan: TaskPlan? = nil
    }

    private(set) var running: HomelabTask?
    /// The app whose own Update button is at work.
    private(set) var updating: String?
    private(set) var errors: [HomelabTask: String] = [:]
    var output: Output?
    private(set) var successCount = 0
    private(set) var failureCount = 0

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private let device: @MainActor () -> DeviceInfo?
    @ObservationIgnored private let authorize: @MainActor (String) async -> Bool
    @ObservationIgnored private let didFinish: @MainActor (HomelabTask) async -> Void

    init(
        api: APIClient,
        device: @escaping @MainActor () -> DeviceInfo?,
        authorize: @escaping @MainActor (String) async -> Bool,
        didFinish: @escaping @MainActor (HomelabTask) async -> Void
    ) {
        self.api = api
        self.device = device
        self.authorize = authorize
        self.didFinish = didFinish
    }

    var canRun: Bool { device()?.canChange == true }

    func start(_ task: HomelabTask, apply: Bool = false) {
        Task { await run(task, apply: apply) }
    }

    func run(_ task: HomelabTask, apply: Bool = false) async {
        guard running == nil, canRun else { return }
        running = task
        defer { running = nil }
        guard await authorize(task.reason(apply: apply)) else { return }
        errors[task] = nil
        let planned = apply && output?.task == task ? output?.plan : nil
        // Applying the fixes replaces the plan sheet with what they did.
        if apply { output = nil }

        do {
            let asks = Self.planned(task, device: device())
            if asks, !apply, let plan = try await api.plan(task) {
                output = Output(task: task, title: task == .updateAll ? plan.updateTitle : task.title, lines: [], failed: false, isPreview: plan.canApply, plan: plan)
                successCount += 1
                await didFinish(task)
                return
            }
            let lines = try await api.run(task, apply: apply)
            // What became of each row: the plan read again. If that can't be read, it says only that it's done.
            var after: TaskPlan?
            if asks, let planned, !planned.rows.isEmpty, let now = try? await api.plan(task) {
                after = switch task {
                case .fix: planned.after(now, done: "Fixed", not: "Didn't work")
                case .cleanup: planned.after(now, done: "Removed", not: "Not removed", each: true)
                case .updateAll, .backup, .restoreTest, .backupJobs: planned.after(now, done: "Updated", not: "Not updated")
                }
            }
            let preview = task.previews && !apply
            output = Output(
                task: task,
                title: task == .updateAll && after != nil ? after?.updateTitle ?? "" : preview ? task.previewTitle : Self.doneTitle(task, apply: apply),
                lines: lines.isEmpty ? ["Done. The computer printed nothing."] : lines,
                failed: false,
                isPreview: preview,
                // Its rows say it; with none, the computer's own ! and ✗ lines do.
                outcome: after == nil ? TaskOutcome(task: task, message: "", lines: lines) : nil,
                plan: after
            )
            successCount += 1
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("Homelab \(task.rawValue, privacy: .public) failed: \(apiError.logName, privacy: .public)")
            failureCount += 1
            switch apiError {
            case .actionFailed(let message, let lines):
                let outcome = TaskOutcome(task: task, message: message, lines: lines)
                output = Output(task: task, title: outcome.title, lines: lines, failed: true, isPreview: false, outcome: outcome)
            case .transport(.timedOut) where task == .updateAll && apply:
                errors[task] = "The computer is still updating, one app at a time. It finishes on its own: Status shows each app as it comes back."
            case .transport(.timedOut):
                errors[task] = "The computer is still working on it. Check again in a while."
            default:
                errors[task] = apiError.errorDescription
            }
        }
        await didFinish(task)
    }

    /// Updates one app, by its row's button in Update Apps; the rest wait as they are.
    func update(_ row: TaskPlan.Row) async {
        guard running == nil, canRun, let app = row.app, let shown = output, shown.task == .updateAll, let plan = shown.plan else { return }
        running = .updateAll
        updating = row.id
        defer { running = nil; updating = nil }
        guard await authorize("Update \(row.name).") else { return }
        var lines: [String] = []
        var worked = false
        do {
            lines = try await api.perform(.update, appID: app)
            worked = true
            successCount += 1
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("Update from the list failed: \(apiError.logName, privacy: .public)")
            failureCount += 1
            if case .actionFailed(let message, let said) = apiError { lines = said.isEmpty ? [message] : said } else { lines = [apiError.errorDescription ?? ""] }
        }
        // Closed meanwhile, or another job's sheet: the app's own page and Home say how it went.
        if let still = output, still.id == shown.id {
            let next = plan.updated(row.id, worked: worked)
            output?.plan = next
            output?.title = next.updateTitle
            output?.lines = shown.lines + lines
            output?.isPreview = next.rows.contains { $0.button != nil }
        }
        await didFinish(.updateAll)
    }

    /// Whether this computer gives the job's plan as rows.
    private static func planned(_ task: HomelabTask, device: DeviceInfo?) -> Bool {
        guard let method = APIClient.planMethod(task) else { return false }
        return device?.computer?.answers(method) ?? false
    }

    private static func doneTitle(_ task: HomelabTask, apply: Bool) -> String {
        switch task {
        case .backup: "Backed Up"
        case .restoreTest: "Restore Test"
        case .fix: "Fixed"
        case .updateAll: "Updated"
        case .cleanup: "Removed"
        case .backupJobs: "Backup Jobs Added"
        }
    }
}
