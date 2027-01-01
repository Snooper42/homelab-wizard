import Foundation

// Update All's and Fix's rows, one per app, as the computer's sheets have them (web/src/status/UpdateRows.tsx,
// FixRows.tsx): from what `homelab update --all --json` and `homelab fix --json` say they would do.

/// `homelab update --all --json` (`api.UpdatePlan`).
struct UpdatePlan: Decodable, Sendable, Equatable {
    struct App: Decodable, Sendable, Equatable {
        let id: String
        let name: String
        var news: String? = nil
        var running: String? = nil
        var newest: String? = nil
        /// What its registry says: "ready", "current", or nothing when it didn't answer.
        var image: String? = nil
        /// The critical security holes its update closes, where the daily image check knows.
        var fixes: [String]? = nil
    }
    struct Held: Decodable, Sendable, Equatable {
        let id: String
        let name: String
    }
    let apps: [App]
    let held: [Held]
}

/// `homelab fix --json` (`api.FixPlan`).
struct FixPlan: Decodable, Sendable, Equatable {
    struct App: Decodable, Sendable, Equatable {
        let id: String
        let name: String
    }
    struct Item: Decodable, Sendable, Equatable {
        let kind: String
        var apps: [App]? = nil
        var jobs: [String]? = nil
    }
    /// False when the containers' runtime isn't running: that is started first.
    let runtime: Bool
    let items: [Item]
}

/// `homelab cleanup --json` (`api.CleanupPlan`).
struct CleanupPlan: Decodable, Sendable, Equatable {
    struct Container: Decodable, Sendable, Equatable {
        let name: String
        let image: String
        let app: String
        let appName: String
    }
    let containers: [Container]
}

/// A job's plan as rows: what it would do, and once it has run, what became of each.
struct TaskPlan: Sendable, Equatable {
    enum Tone: Sendable, Equatable { case ready, good, bad, quiet }

    struct Row: Sendable, Equatable, Identifiable {
        let id: String
        /// The app's, for its logo; nil for the homelab's own (disk space, scheduled jobs).
        let app: String?
        let name: String
        /// "2.1.0 → 2.2.0", or why: "Not answering".
        let detail: String
        /// "Restart", "Updated"; empty on a row with a button of its own.
        let status: String
        let tone: Tone
        /// The row's own button: "Update", or "Try Again" once it didn't.
        var button: String? = nil
    }

    /// What it would change, or changed.
    let rows: [Row]
    /// The apps it leaves as they are, folded under `restTitle`.
    let rest: [Row]
    let restTitle: String
    /// "Held: Immich"; empty when none.
    let held: String
    /// Said in place of the rows when there are none.
    let clear: String
    /// Whether nothing at all is wrong, so the words get a tick.
    let allClear: Bool
    /// One line over the rows, of what to expect; empty when there's nothing to say.
    var say = ""

    /// Whether there's anything for the apply button to do.
    var canApply: Bool { !rows.isEmpty }

    static let cantCheck = "Couldn't be checked"

    /// Update apps' title, as the computer's sheet has it: how many are ready, or how it went.
    var updateTitle: String {
        func apps(_ n: Int) -> String { "\(n) \(n == 1 ? "App" : "Apps")" }
        let failed = rows.count { $0.tone == .bad }, updated = rows.count { $0.tone == .good }
        let ready = rows.count { $0.button != nil && $0.tone != .bad }
        if failed > 0 { return "\(apps(failed)) Didn't Update" }
        if ready > 0 { return "\(ready) \(ready == 1 ? "Update" : "Updates") Ready" }
        if updated > 0 { return "Updated \(apps(updated))" }
        return allClear ? "Everything Is Up to Date" : "No Updates Found"
    }

    init(_ p: UpdatePlan) {
        var ready: [Row] = [], current: [Row] = [], unknown: [Row] = []
        // The ones that close a security hole first, the rest as they came.
        let holed = p.apps.filter { !($0.fixes ?? []).isEmpty }.sorted { ($0.fixes?.count ?? 0) > ($1.fixes?.count ?? 0) }
        for a in holed + p.apps.filter({ ($0.fixes ?? []).isEmpty }) {
            let from = a.running ?? ""
            let newer = a.news == "new" && !from.isEmpty
            if a.image == "ready" || ((a.image ?? "").isEmpty && newer) {
                let to = newer ? a.newest ?? "" : ""
                let holes = a.fixes?.count ?? 0
                let closes = holes == 0 ? "" : holes == 1 ? "Closes a critical security hole" : "Closes \(holes) critical security holes"
                let detail = [to.isEmpty ? from : "\(from) → \(to)", closes].filter { !$0.isEmpty }.joined(separator: " · ")
                ready.append(Row(id: a.id, app: a.id, name: a.name, detail: detail, status: "", tone: .ready, button: "Update"))
            } else if a.image == "current" || a.news == "current" {
                current.append(Row(id: a.id, app: a.id, name: a.name, detail: from, status: "Up to date", tone: .quiet))
            } else {
                unknown.append(Row(id: a.id, app: a.id, name: a.name, detail: from, status: Self.cantCheck, tone: .quiet))
            }
        }
        rows = ready
        rest = unknown + current
        restTitle = [current.isEmpty ? "" : "\(current.count) \(ready.isEmpty ? "" : "other ")\(current.count == 1 ? "app is" : "apps are") up to date", unknown.isEmpty ? "" : "\(unknown.count) couldn't be checked"]
            .filter { !$0.isEmpty }.joined(separator: " · ")
        held = p.held.isEmpty ? "" : "Updates off: " + p.held.map(\.name).joined(separator: ", ")
        clear = unknown.isEmpty ? "Everything is up to date" : "Some apps couldn't be checked right now"
        allClear = unknown.isEmpty
        say = ready.isEmpty ? "" : "Each app restarts as it updates"
    }

    init(_ p: FixPlan) {
        var out: [Row] = []
        func add(_ id: String, _ app: String?, _ name: String, _ why: String, _ what: String) {
            out.append(Row(id: id, app: app, name: name, detail: why, status: what, tone: .ready))
        }
        if !p.runtime { add("runtime", nil, "Containers", "Not running", "Start them") }
        for item in p.runtime ? p.items : [] {
            let words: (String, String)? = switch item.kind {
            case "down": ("Not running", "Start")
            case "unwell": ("Not answering", "Restart")
            case "changed": ("Settings changed", "Restart")
            default: nil
            }
            if let words {
                for a in item.apps ?? [] { add("\(item.kind):\(a.id)", a.id, a.name, words.0, words.1) }
                continue
            }
            switch item.kind {
            case "bouncer": add("bouncer", nil, "CrowdSec", "Bans not enforced", "Reconnect")
            case "space": add("space", nil, "Disk space", "Getting full", "Remove unused images")
            case "jobs": add("jobs", nil, "Scheduled jobs", "\((item.jobs ?? []).count) missing", "Install")
            default: break
            }
        }
        rows = out
        rest = []
        restTitle = ""
        held = ""
        clear = "All apps running"
        allClear = true
    }

    init(_ p: CleanupPlan) {
        rows = p.containers.map {
            Row(id: "container:\($0.name)", app: $0.app, name: $0.appName.isEmpty ? $0.name : $0.appName, detail: $0.image, status: "Stopped", tone: .quiet)
        }
        rest = []
        restTitle = ""
        held = rows.isEmpty ? "" : "Volumes and folders stay"
        clear = "No old containers"
        allClear = true
    }

    private init(rows: [Row], from plan: TaskPlan) {
        self.rows = rows
        rest = plan.rest
        restTitle = plan.restTitle
        held = plan.held
        clear = plan.clear
        allClear = plan.allClear
    }

    /// The same rows once the job has run, against the plan read again. A row is done only when nothing is left to do
    /// for its app: not when it now needs something else, nor when its registry or the runtime doesn't answer.
    /// An old container is its own row even beside another of the same app (`each`).
    func after(_ now: TaskPlan, done: String, not: String, each: Bool = false) -> TaskPlan {
        func key(_ row: Row) -> String { each ? row.id : row.app ?? row.id }
        let blind = now.rows.contains { $0.id == "runtime" }
        let left = Set(now.rows.map(key))
        let unknown = Set(now.rest.filter { $0.status == Self.cantCheck }.map(\.id))
        return TaskPlan(rows: rows.map { row in
            // One already done on its own keeps its word.
            if row.tone == .good { return row }
            let (status, tone): (String, Tone) = blind || left.contains(key(row)) ? (not, .bad)
                : unknown.contains(row.id) ? (Self.cantCheck, .quiet)
                : (done, .good)
            return Row(id: row.id, app: row.app, name: row.name, detail: row.detail, status: status, tone: tone)
        }, from: self)
    }

    /// The same rows once one app was updated by its own button: Updated, or that it didn't, to try again.
    func updated(_ id: String, worked: Bool) -> TaskPlan {
        var plan = TaskPlan(rows: rows.map { row in
            guard row.id == id else { return row }
            return Row(id: row.id, app: row.app, name: row.name, detail: row.detail, status: worked ? "Updated" : "",
                       tone: worked ? .good : .bad, button: worked ? nil : "Try Again")
        }, from: self)
        plan.say = plan.rows.contains { $0.button == "Update" } ? say : ""
        return plan
    }
}
