import Foundation

/// A link into the app (`homelab://…`, unison-handoff.md section 4),
/// from an alert's button, a shortcut, or anywhere else. Anyone can send a
/// link, so **a link never changes anything by itself**: an action link opens
/// the app's page with the action waiting for one confirming tap, and only
/// on a device allowed changes. The lock still applies. Anything this
/// doesn't know, or can't read, opens Status.
///
///     homelab://status
///     homelab://app/<id>
///     homelab://app/<id>?do=restart|start|stop|logs
///     homelab://backups
///     homelab://finances
///     homelab://finances/<page>
///     homelab://library (homelab://tidy/inbox, its name before, opens it too)
enum DeepLink: Equatable, Sendable {
    case status
    case app(id: String, then: Then?)
    case backups
    case finances(page: FinancePage?)
    case library

    /// What an app link asks for once its page is open.
    enum Then: String, Sendable, CaseIterable {
        case restart, start, stop, logs

        /// The change it waits on a tap for. `logs` only opens the page: alerts sent before the log screen went still say it.
        var change: AppAction? {
            switch self {
            case .restart: .restart
            case .start: .start
            case .stop: .stop
            case .logs: nil
            }
        }
    }

    /// Finances' own pages a link may open.
    enum FinancePage: String, Sendable, CaseIterable {
        case transactions, budgets, bills, accounts, investments, goals, recurring, spending, inbox, cashflow, review, calendar, paychecks

        /// The Finances menu's pages, in order: ⌥⌘1 to ⌥⌘9 (iPad with a keyboard).
        static let menuOrder: [FinancePage] = [.transactions, .bills, .budgets, .goals, .investments, .accounts, .spending, .cashflow, .calendar]

        /// Its name, as its page's title.
        var title: String {
            switch self {
            case .transactions: "Transactions"
            case .budgets: "Budgets"
            case .bills: "Bills"
            case .accounts: "Accounts"
            case .investments: "Investments"
            case .goals: "Goals"
            case .recurring: "Recurring"
            case .spending: "Spending"
            case .inbox: "Inbox"
            case .cashflow: "Cash Flow"
            case .review: "Month in Review"
            case .calendar: "Calendar"
            case .paychecks: "Paychecks"
            }
        }
    }

    static let scheme = "homelab"

    /// Reads a link. Unknown or malformed opens Status.
    static func parse(_ url: URL) -> DeepLink {
        guard url.scheme?.lowercased() == scheme,
              url.user == nil, url.password == nil, url.port == nil,
              let host = url.host?.lowercased()
        else { return .status }
        let parts = url.path.split(separator: "/", omittingEmptySubsequences: true).map(String.init)
        let query = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []

        switch (host, parts.count) {
        case ("status", 0):
            return .status
        case ("backups", 0):
            return .backups
        case ("finances", 0):
            return .finances(page: nil)
        case ("finances", 1):
            guard let page = FinancePage(rawValue: parts[0].lowercased()) else { return .finances(page: nil) }
            return .finances(page: page)
        case ("library", 0):
            return .library
        case ("tidy", 1) where parts[0].lowercased() == "inbox":
            return .library
        case ("app", 1):
            guard isAppID(parts[0]) else { return .status }
            let asked = query.filter { $0.name == "do" }
            // One `do`, that it knows, or none at all.
            guard asked.count <= 1 else { return .app(id: parts[0], then: nil) }
            let then = asked.first?.value.flatMap { Then(rawValue: $0.lowercased()) }
            return .app(id: parts[0], then: then)
        default:
            return .status
        }
    }

    /// An app's id as the catalog writes them: letters, digits, `.`, `_`
    /// and `-`, starting with a letter or digit, at most 64.
    static func isAppID(_ text: String) -> Bool {
        guard let first = text.unicodeScalars.first, text.unicodeScalars.count <= 64,
              CharacterSet.alphanumerics.contains(first), first.isASCII
        else { return false }
        return text.unicodeScalars.allSatisfy { $0.isASCII && (CharacterSet.alphanumerics.contains($0) || "._-".unicodeScalars.contains($0)) }
    }
}
