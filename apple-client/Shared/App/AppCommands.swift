import SwiftUI

/// The app's window ids, apart from the @main file so the Swift package
/// (which leaves that file out) builds too.
enum AppWindows {
    static let main = "main"
}

/// What the App menu acts on: the app selected in the window in front,
/// with that window's actions. Set by the dashboard's detail pane.
struct SelectedAppFocus {
    let app: AppStatus
    let actions: AppActionsViewModel
    let showLogs: @MainActor () -> Void
}

/// Picks a screen in the window in front (Mac and iPad): set by the dashboard.
struct ScreenChoice {
    let canSeeFinances: Bool
    let hasLibrary: Bool
    let pick: @MainActor (DashboardViewModel.SidebarItem) -> Void
}

/// Transactions in the window in front, where this device may add them: Import a File opens there.
struct TransactionsFocus {
    let importFile: @MainActor () -> Void
    let addTransaction: @MainActor () -> Void
}

/// The ⌘K palette of the window in front (the iPad's split view). It's
/// opened with Transactions' commands when Transactions is in front: read
/// here in the menus and passed in, never by the split view itself (a view
/// reading a focused value redraws itself forever, FocusedValueTests).
struct PaletteFocus {
    let open: @MainActor (TransactionsFocus?) -> Void
}

extension FocusedValues {
    @Entry var selectedApp: SelectedAppFocus?
    @Entry var screenChoice: ScreenChoice?
    @Entry var transactions: TransactionsFocus?
    @Entry var palette: PaletteFocus?
}

/// The Finances menu (iPad with a keyboard): each of its pages on
/// ⌥⌘1 to ⌥⌘8, opened as a link to it opens (IntentInbox), and Import a
/// File… (⇧⌘I) on Transactions.
struct FinancesCommands: Commands {
    @FocusedValue(\.screenChoice) private var choice
    @FocusedValue(\.transactions) private var transactions

    var body: some Commands {
        CommandMenu("Finances") {
            ForEach(Array(DeepLink.FinancePage.menuOrder.enumerated()), id: \.offset) { i, page in
                Button(page.title) { IntentInbox.shared.open(.finances(page: page)) }
                    .keyboardShortcut(KeyEquivalent(Character(String(i + 1))), modifiers: [.command, .option])
                    .disabled(!(choice?.canSeeFinances ?? false))
            }
            Divider()
            Button("Import a File…") { transactions?.importFile() }
                .keyboardShortcut("i", modifiers: [.command, .shift])
                .disabled(transactions == nil)
        }
    }
}

/// ⌘2 to ⌘7 pick a screen, the same numbers as on the computer (Choose apps
/// is its ⌘1, there only). In the View menu, as there.
struct ScreenCommands: Commands {
    @FocusedValue(\.screenChoice) private var choice

    @FocusedValue(\.palette) private var palette
    @FocusedValue(\.transactions) private var transactions

    var body: some Commands {
        CommandGroup(after: .sidebar) {
            Divider()
            // ⌘K, as on the computer (View › Command Palette on a Mac).
            Button("Command Palette…") { palette?.open(transactions) }
                .keyboardShortcut("k")
                .disabled(palette == nil)
            button(.status(.all))
            button(.backups)
            button(.setup)
            button(.settings)
            button(.finances)
                .disabled(!(choice?.canSeeFinances ?? false))
            button(.library)
                .disabled(!(choice?.hasLibrary ?? false))
            Divider()
        }
    }

    private func button(_ screen: DashboardViewModel.SidebarItem) -> some View {
        Button(screen.title) { choice?.pick(screen) }
            .keyboardShortcut(KeyEquivalent(screen.shortcut))
            .disabled(choice == nil)
    }
}

/// The App menu (Mac, and iPad with a keyboard): the selected app's
/// actions with shortcuts. Each goes through the same path as its button:
/// Stop is confirmed, and every change authenticates.
struct AppMenuCommands: Commands {
    @FocusedValue(\.selectedApp) private var selected

    var body: some Commands {
        CommandMenu("App") {
            let available = selected.map { $0.actions.available(for: $0.app) } ?? []
            let busy = selected?.actions.isBusy ?? true

            Button("Start") { run(.start) }
                .keyboardShortcut("s", modifiers: [.command, .option])
                .disabled(busy || !available.contains(.start))
            Button("Restart") { run(.restart) }
                .keyboardShortcut("r", modifiers: [.command, .option])
                .disabled(busy || !available.contains(.restart))
            Button("Stop…") { run(.stop) }
                .keyboardShortcut(".", modifiers: [.command, .option])
                .disabled(busy || !available.contains(.stop))
            Divider()
            Button("Roll Back…") { run(.rollback) }
                .disabled(busy || !available.contains(.rollback))
            Divider()
            Button("Show Logs") { selected?.showLogs() }
                .keyboardShortcut("l", modifiers: [.command, .option])
                .disabled(!(selected?.app.hasLogs ?? false))
        }
    }

    private func run(_ action: AppAction) {
        guard let selected else { return }
        selected.actions.request(action, on: selected.app)
    }
}
