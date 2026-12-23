import SwiftUI

/// The root view. It shows exactly one of pairing, locked or the dashboard,
/// following `AppCoordinator.route`, and passes on lifecycle signals.
struct AppCoordinatorView: View {
    @Environment(AppCoordinator.self) private var coordinator
    @Environment(\.scenePhase) private var scenePhase
    /// Whether this is the sample homelab, and how to look around it (true) or leave it.
    var isSample = false
    var look: @MainActor (Bool) -> Void = { _ in }

    var body: some View {
        ZStack {
            switch coordinator.route {
            case .launching:
                ZStack {
                    HeroBackground()
                    VStack(spacing: 20) {
                        AppMark(size: 64)
                        ProgressView()
                    }
                }
            case .pairing:
                PairingView(api: coordinator.api, notice: coordinator.pairingNotice, lookAround: { look(true) }) { device in
                    coordinator.didPair(device)
                }
                .transition(.opacity)
            case .locked:
                LockScreenView()
                    .transition(.opacity)
            case .unlocked:
                DashboardView(coordinator: coordinator)
                    .transition(.opacity)
                    .safeAreaInset(edge: .top, spacing: 0) {
                        if isSample { SampleBar { look(false) } }
                    }
                    // A page the computer sent (Send to my phone): Open goes there as a link does.
                    .overlay(alignment: .bottom) {
                        if let page = coordinator.liveEvents.sent, let link = page.deepLink {
                            SentBanner(page: page, open: {
                                coordinator.liveEvents.dismissSent()
                                IntentInbox.shared.open(link)
                            }, dismiss: { coordinator.liveEvents.dismissSent() })
                        }
                    }
                    .animation(.default, value: coordinator.liveEvents.sent)
            }
        }
        .animation(.default, value: coordinator.route)
        // The look (Theme.swift): the violet accent, and rounded bordered buttons.
        .tint(Theme.accent)
        .buttonBorderShape(.roundedRectangle(radius: Theme.radius))
        #if os(iOS)
        // The app switcher takes its snapshot after the scene goes
        // inactive, so cover everything before that happens.
        .overlay {
            if scenePhase != .active {
                PrivacyShieldView()
            }
        }
        #endif
        .task { coordinator.bootstrap() }
        // Unpairing the sample leaves it.
        .onChange(of: coordinator.route) { _, route in
            if isSample, route == .pairing { look(false) }
        }
        // A link into the app (homelab://): kept until the unlocked
        // dashboard takes it. It changes nothing by itself.
        .onOpenURL { url in IntentInbox.shared.open(DeepLink.parse(url)) }
        .onChange(of: scenePhase, initial: true) { _, phase in
            coordinator.scenePhaseChanged(to: phase)
        }
        #if os(macOS)
        // Closing the window locks: the menu bar item stays, but shows
        // nothing about the homelab until the next unlock.
        .onDisappear { coordinator.lock(promptOnReturn: true) }
        #endif
    }
}

/// Atop every screen of the sample homelab: what it is, and the way to one's own.
private struct SampleBar: View {
    let leave: () -> Void

    var body: some View {
        HStack {
            Text("Sample homelab").foregroundStyle(Theme.secondaryInk)
            Spacer(minLength: 12)
            Button("Pair Yours", action: leave).fontWeight(.semibold)
        }
        .font(.subheadline)
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
        .background(Theme.surface)
        .overlay(alignment: .bottom) { Divider() }
        .accessibilityElement(children: .contain)
    }
}
