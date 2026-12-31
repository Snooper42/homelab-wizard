import Foundation
import Observation

/// What goes wrong with one app, and Explain This: the words of the model on the computer. Kept only here, so it goes
/// with the page or when the app locks, and is never logged.
@MainActor
@Observable
final class ProblemsViewModel {
    let app: AppStatus
    private(set) var report: ProblemReport?
    private(set) var error: String?

    private(set) var explanation: LogExplanation?
    private(set) var explaining = false
    private(set) var explainError: String?

    @ObservationIgnored private let api: APIClient

    init(app: AppStatus, api: APIClient) {
        self.app = app
        self.api = api
    }

    func load() async {
        do {
            report = try await api.problems(appID: app.id)
            error = nil
        } catch {
            guard !Task.isCancelled else { return }
            let apiError = APIError.from(error)
            Log.ui.error("Problems failed: \(apiError.logName, privacy: .public)")
            self.error = apiError.errorDescription
        }
    }

    /// Asks the computer's model what is going on. One at a time.
    func explain() async {
        guard !explaining else { return }
        explaining = true
        explainError = nil
        defer { explaining = false }
        do {
            explanation = try await api.explainLogs(appID: app.id)
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("Explain failed: \(apiError.logName, privacy: .public)")
            explainError = apiError.errorDescription
        }
    }

    func closeExplanation() {
        explanation = nil
        explainError = nil
    }
}
