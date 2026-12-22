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
        let title: String
        let lines: [String]
        let failed: Bool
        /// A plan (Fix, Update all) that hasn't been applied yet.
        let isPreview: Bool
        /// Why a job didn't finish, first: the computer's own ! and ✗ lines.
        var outcome: TaskOutcome? = nil
        /// Its rows, one per app; nil from a computer that sends none, whose own lines are shown instead.
        var plan: TaskPlan? = nil
    }

    private(set) var running: HomelabTask?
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
                output = Output(task: task, title: task.title, lines: [], failed: false, isPreview: plan.canApply, plan: plan)
                successCount += 1
                await didFinish(task)
                return
            }
            let lines = try await api.run(task, apply: apply)
            // What became of each row: the plan read again. If that can't be read, the computer's lines say it.
            var after: TaskPlan?
            if asks, let planned, !planned.rows.isEmpty, let now = try? await api.plan(task) {
                after = switch task {
                case .fix: planned.after(now, done: "Fixed", not: "Didn't work")
                case .cleanup: planned.after(now, done: "Removed", not: "Not removed", each: true)
                case .updateAll, .backup, .restoreTest: planned.after(now, done: "Updated", not: "Not updated")
                }
            }
            let preview = task.previews && !apply
            output = Output(
                task: task,
                title: preview ? task.previewTitle : Self.doneTitle(task, apply: apply),
                lines: lines.isEmpty ? ["Done. The computer printed nothing."] : lines,
                failed: false,
                isPreview: preview,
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
        }
    }
}
