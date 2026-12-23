import SwiftUI

/// The app's entry point. Replace the `@main` App file that Xcode's
/// Multiplatform template creates with this one.
@main
struct HomelabClientApp: App {
    #if SCREENSHOTS
    // The screenshots build: the sample homelab (SampleHomelab).
    @State private var coordinator = AppCoordinator.sample()
    #else
    @State private var coordinator = AppCoordinator()
    #endif
    /// Looking around the sample homelab, in place of one's own, until it's left.
    @State private var sample: AppCoordinator?

    private var shown: AppCoordinator { sample ?? coordinator }

    var body: some Scene {
        WindowGroup(id: AppWindows.main) {
            AppCoordinatorView(isSample: sample != nil, look: { on in
                sample?.unpair()
                sample = on ? AppCoordinator.sample() : nil
            })
            .environment(shown)
            .id(ObjectIdentifier(shown))
        }
        .commands {
            HomelabCommands(coordinator: shown)
            AppMenuCommands()
            ScreenCommands()
            FinancesCommands()
        }
    }
}

/// The Homelab menu: on iPad, it appears in the hardware keyboard's
/// shortcut list.
struct HomelabCommands: Commands {
    let coordinator: AppCoordinator

    var body: some Commands {
        CommandMenu("Homelab") {
            Button("Refresh") {
                Task { await coordinator.liveEvents.refreshNow() }
            }
            .keyboardShortcut("r")
            .disabled(coordinator.route != .unlocked)

            Divider()

            Button("Lock Now") {
                coordinator.lock()
            }
            .keyboardShortcut("l")
            .disabled(coordinator.route != .unlocked)
        }
    }
}
