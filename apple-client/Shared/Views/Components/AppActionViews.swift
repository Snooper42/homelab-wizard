import SwiftUI
import UniformTypeIdentifiers
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// Puts text on the clipboard, on either platform.
///
/// What this app copies is about the homelab, so it stays on this device:
/// on iPhone and iPad it isn't offered to the person's other devices
/// (Universal Clipboard) and it expires after ten minutes. On the Mac,
/// `sensitive` text is marked concealed, which clipboard history apps skip.
enum Clipboard {
    static let lifetime: TimeInterval = 600

    /// A password or key from an app's Sign-in details: 90 seconds, then gone.
    static let secretLifetime: TimeInterval = 90

    /// `lifetime`: how long it stays (ten minutes when nil); given, the Mac clears it then too.
    @MainActor static func copy(_ text: String, sensitive: Bool = false, for lifetime: TimeInterval? = nil) {
        #if canImport(UIKit)
        UIPasteboard.general.setItems(
            [[UTType.utf8PlainText.identifier: text]],
            options: [.localOnly: true, .expirationDate: Date().addingTimeInterval(lifetime ?? Self.lifetime)]
        )
        #elseif canImport(AppKit)
        let board = NSPasteboard.general
        board.clearContents()
        board.setString(text, forType: .string)
        if sensitive {
            board.setString("", forType: NSPasteboard.PasteboardType("org.nspasteboard.ConcealedType"))
        }
        if let lifetime {
            // The Mac's clipboard has no expiry: clear it then, unless something else was copied since.
            let copied = board.changeCount
            Task { @MainActor in
                try? await Task.sleep(for: .seconds(lifetime))
                if NSPasteboard.general.changeCount == copied { NSPasteboard.general.clearContents() }
            }
        }
        #endif
    }
}

/// Start, Stop and Restart on a list row. A right-click or long press opens
/// a context menu (Mac, iPad and iPhone). On iPhone, a swipe shows them too.
struct AppActionControls: ViewModifier {
    @Environment(AppActionsViewModel.self) private var actions
    @Environment(DashboardViewModel.self) private var dashboard
    let app: AppStatus

    func body(content: Content) -> some View {
        let available = actions.available(for: app)
        content
            .contextMenu { AppMenuItems(app: app) }
            // VoiceOver: the same actions in the Actions rotor, no swipe or long press needed.
            .accessibilityActions {
                if !actions.isBusy {
                    ForEach(available) { action in
                        Button(action.needsConfirmation ? "\(action.title)…" : action.title) {
                            actions.request(action, on: app)
                        }
                    }
                }
                if app.hasLogs {
                    Button("Logs") { dashboard.logsApp = app }
                }
            }
            #if os(iOS)
            .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                ForEach(available.filter(\.isEveryday).reversed()) { action in
                    Button {
                        actions.request(action, on: app)
                    } label: {
                        Label(action.title, systemImage: action.systemImage)
                    }
                    .tint(action.tint)
                    .disabled(actions.isBusy)
                }
            }
            #endif
    }
}

/// An app's menu, as the computer's row menu: Open while it runs and Copy Address, its actions, Stop for a
/// While, Pin, and Logs. The row's long press and a tile's ⋯ both show it.
struct AppMenuItems: View {
    @Environment(AppActionsViewModel.self) private var actions
    @Environment(DashboardViewModel.self) private var dashboard
    @Environment(\.openURL) private var openURL
    let app: AppStatus

    var body: some View {
        let available = actions.available(for: app)
        // As the computer's row menu: Open while it runs, and Copy Address.
        if let address = app.address, let url = AppDetailView.httpsURL(address) {
            if app.isRunning {
                Button {
                    openURL(app.openAddress.flatMap(AppDetailView.httpsURL) ?? url)
                } label: {
                    Label("Open", systemImage: "safari")
                }
            }
            Button {
                Clipboard.copy(url.absoluteString)
            } label: {
                Label("Copy Address", systemImage: "doc.on.doc")
            }
            Divider()
        }
        ForEach(available) { action in
            Button(role: action.needsConfirmation ? .destructive : nil) {
                actions.request(action, on: app)
            } label: {
                Label(action.title, systemImage: action.systemImage)
            }
            .disabled(actions.isBusy)
        }
        if available.contains(.stop), actions.canStopForAWhile {
            StopForAWhileMenu(app: app)
        }
        if actions.canChange {
            Divider()
            let pinned = actions.value(of: .pinned, for: app)
            Button {
                Task { await actions.set(.pinned, on: !pinned, for: app) }
            } label: {
                Label(pinned ? "Unpin" : "Pin to the Top", systemImage: pinned ? "pin.slash" : "pin")
            }
            .disabled(actions.isBusy)
        }
        if app.hasLogs {
            Divider()
            Button {
                dashboard.logsApp = app
            } label: {
                Label("Logs", systemImage: "doc.text")
            }
        }
    }
}

extension View {
    func appActionControls(for app: AppStatus) -> some View {
        modifier(AppActionControls(app: app))
    }
}

extension AppAction {
    var tint: Color {
        switch self {
        case .start: Theme.success
        case .stop: Theme.danger
        case .restart: Theme.info
        case .rollback: Theme.warning
        case .update: Theme.accent
        }
    }
}

/// Stop for a while, as a submenu of times.
struct StopForAWhileMenu: View {
    @Environment(AppActionsViewModel.self) private var actions
    let app: AppStatus

    var body: some View {
        Menu {
            // Worked out when the menu opens, so "tonight" is still right.
            ForEach(StopChoice.choices()) { choice in
                Button(choice.label) { actions.stop(app, until: choice) }
            }
        } label: {
            Label("Stop for a While", systemImage: "timer")
        }
        .disabled(actions.isBusy)
    }
}

/// Everything about actions that sits above the lists: the Stop
/// confirmation, the Undo banner, the Details sheet, and haptics.
struct AppActionsPresenter: ViewModifier {
    @Bindable var actions: AppActionsViewModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content
            .confirmationDialog(
                actions.confirmation?.title ?? "",
                isPresented: confirming,
                titleVisibility: .visible,
                presenting: actions.confirmation
            ) { pending in
                Button(pending.button, role: .destructive) { actions.confirm() }
                Button("Cancel", role: .cancel) { actions.confirmation = nil }
            } message: { pending in
                Text(pending.message)
            }
            .sheet(item: $actions.details) { details in
                ActionLogView(details: details)
            }
            .overlay(alignment: .bottom) {
                if let offer = actions.undo {
                    UndoBanner(text: offer.bannerText, undo: { actions.performUndo() }, close: { actions.dropUndo() })
                        .padding()
                        .transition(reduceMotion ? AnyTransition.opacity : AnyTransition.move(edge: .bottom).combined(with: .opacity))
                }
            }
            .animation(.snappy, value: actions.undo)
            .sensoryFeedback(.success, trigger: actions.successCount)
            .sensoryFeedback(.error, trigger: actions.failureCount)
    }

    private var confirming: Binding<Bool> {
        Binding(
            get: { actions.confirmation != nil },
            set: { if !$0 { actions.confirmation = nil } }
        )
    }
}

private extension AppActionsViewModel.UndoOffer {
    var bannerText: String {
        let what = apps.count == 1 ? apps[0].name : "\(apps.count) apps"
        guard let until else { return "Stopped \(what)" }
        return "Stopped \(what) \(until.label.lowercased())"
    }
}

/// Start, restart or stop all the apps in a list at once, as the
/// computer's group menu does.
struct GroupActionsMenu: View {
    @Environment(AppActionsViewModel.self) private var actions
    let apps: [AppStatus]
    /// ⋯ beside a group's name; the toolbar's menu for every app shown takes its own, as ⋯
    /// beside the toolbar's own ••• read as two of the same (ipad-land-large-status).
    var icon = "ellipsis.circle"

    var body: some View {
        let start = AppAction.groupTargets(.start, in: apps)
        let running = AppAction.groupTargets(.restart, in: apps)
        if actions.canChangeApps, !start.isEmpty || !running.isEmpty {
            Menu {
                GroupActionItems(apps: apps)
            } label: {
                if let group = actions.group {
                    Text(group.label).font(.caption.monospacedDigit())
                } else {
                    // Its words where there's room, else only ⋯: in the iPad's list column, or at
                    // the largest text, the words squeezed the group's name ("Docu-ments", "Ne…").
                    ViewThatFits(in: .horizontal) {
                        Label(AppAction.groupMenuTitle(starting: start.count, running: running.count), systemImage: icon)
                            .lineLimit(1)
                        Image(systemName: icon)
                    }
                }
            }
            .disabled(actions.isBusy)
            .accessibilityLabel(actions.group?.label ?? "Start, restart or stop them all")
        }
    }
}

/// The group's Start, Restart, Stop and Stop for a While, for its menu
/// (GroupActionsMenu) and a category row's long press on Status.
struct GroupActionItems: View {
    @Environment(AppActionsViewModel.self) private var actions
    let apps: [AppStatus]

    var body: some View {
        let start = AppAction.groupTargets(.start, in: apps)
        let running = AppAction.groupTargets(.restart, in: apps)
        if actions.canChangeApps {
            if !start.isEmpty {
                Button { actions.requestGroup(.start, on: start) } label: {
                    Label(start.count == 1 ? "Start \(start[0].name)" : AppAction.start.groupTitle(count: start.count), systemImage: AppAction.start.systemImage)
                }
            }
            if !running.isEmpty {
                Button { actions.requestGroup(.restart, on: running) } label: {
                    Label(running.count == 1 ? "Restart \(running[0].name)" : AppAction.restart.groupTitle(count: running.count), systemImage: AppAction.restart.systemImage)
                }
                Button(role: .destructive) { actions.requestGroup(.stop, on: running) } label: {
                    Label(running.count == 1 ? "Stop \(running[0].name)" : AppAction.stop.groupTitle(count: running.count), systemImage: AppAction.stop.systemImage)
                }
                if actions.canStopForAWhile {
                    Menu {
                        ForEach(StopChoice.choices()) { choice in
                            Button(choice.label) { actions.requestGroup(.stop, on: running, until: choice) }
                        }
                    } label: {
                        Label("Stop for a While", systemImage: "timer")
                    }
                }
            }
        }
    }
}

private struct UndoBanner: View {
    let text: String
    let undo: @MainActor () -> Void
    let close: @MainActor () -> Void

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: "stop.circle.fill")
                .foregroundStyle(.secondary)
                .accessibilityHidden(true)
            // It says what was stopped and for how long: let it wrap rather than cut that off.
            Text(text)
                .lineLimit(3)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 8)
            Button("Undo") { undo() }
                .fontWeight(.semibold)
                .keyboardShortcut("z", modifiers: .command)
            Button {
                close()
            } label: {
                Image(systemName: "xmark")
            }
            .buttonStyle(.borderless)
            .accessibilityLabel("Dismiss")
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(maxWidth: 440)
        .background(.regularMaterial, in: Capsule())
        .shadow(radius: 8, y: 2)
        // It goes away by itself: say it, so VoiceOver users know Undo is there.
        .onAppear {
            let words = "\(text). Undo is available."
            AccessibilityNotification.Announcement(words).post()
        }
        .accessibilityElement(children: .contain)
    }
}

/// What the command printed, for a failure's Details.
struct ActionLogView: View {
    let details: AppActionsViewModel.Details
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollView {
                Text(details.lines.joined(separator: "\n"))
                    .font(.system(.footnote, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding()
            }
            .navigationTitle(details.title)
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
            }
        }
        #if os(macOS)
        .frame(minWidth: 560, minHeight: 380)
        #endif
    }
}

/// The pending state under an app's name: "Restarting…", or why it failed.
struct PendingActionLine: View {
    @Environment(AppActionsViewModel.self) private var actions
    let app: AppStatus
    let pending: AppActionsViewModel.Pending

    var body: some View {
        if let failure = pending.failure {
            HStack(spacing: 6) {
                Label("Couldn't \(pending.action.title.lowercased()): \(failure)", systemImage: "xmark.octagon.fill")
                    .foregroundStyle(Theme.danger)
                    .lineLimit(2)
                if !pending.log.isEmpty {
                    Button("Details") { actions.showDetails(for: app) }
                        .buttonStyle(.borderless)
                }
            }
        } else {
            HStack(spacing: 6) {
                ProgressView().controlSize(.mini)
                Text(pending.action.progressTitle)
                    .foregroundStyle(.secondary)
            }
        }
    }
}
