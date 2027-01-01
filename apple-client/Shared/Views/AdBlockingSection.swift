import SwiftUI

/// AdGuard Home's page › Ad Blocking, as the computer's page: on, paused
/// until when, or off; and a pause that always ends by itself. A device that
/// only looks reads the state alone.
struct AdBlockingSection: View {
    @Environment(AppActionsViewModel.self) private var actions
    @State private var ads: AdBlocking?
    @State private var problem: String?
    @State private var isSending = false

    /// When a pause ends: the card asks again just after.
    private var end: Date? {
        if case .paused(let until) = ads?.state { until } else { nil }
    }

    var body: some View {
        Section {
            switch ads?.state {
            case nil:
                if problem == nil { ProgressView().frame(maxWidth: .infinity) } else { tryAgain }
            case .on:
                if actions.canPauseAds { pauses } else { Text("Blocking ads") }
            case .paused(let until):
                row("Back at \(until.formatted(date: .omitted, time: .shortened))", button: "Turn Back On")
            case .off:
                row("Turned off in AdGuard Home", button: "Turn On")
            case .refusedSignIn:
                Text("AdGuard Home refused the homelab's sign-in.").foregroundStyle(Theme.warning)
            case .silent:
                Text("AdGuard Home isn't answering.").foregroundStyle(Theme.warning)
                tryAgain
            }
            if let problem {
                Text(verbatim: problem).font(.callout).foregroundStyle(Theme.danger)
            }
        } header: {
            HStack {
                Text("Ad Blocking")
                Spacer()
                if let word = ads?.word {
                    Text(verbatim: word).foregroundStyle(ads?.state == .on ? Theme.secondaryInk : Theme.warning)
                }
            }
        }
        .task { await read() }
        .task(id: end) {
            guard let end else { return }
            try? await Task.sleep(for: .seconds(max(0, end.timeIntervalSinceNow) + 1.5))
            if !Task.isCancelled { await read() }
        }
    }

    private var pauses: some View {
        // In a row where they fit, one under the other with large text.
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) {
                Text("Pause for")
                Spacer(minLength: 8)
                buttons
            }
            VStack(alignment: .leading, spacing: 10) {
                Text("Pause for")
                HStack(spacing: 8) { buttons }
            }
        }
    }

    private var buttons: some View {
        ForEach(AdPause.allCases) { pause in
            Button(pause.title) { send(pause) }
                .buttonStyle(.bordered)
                .buttonBorderShape(.capsule)
                .lineLimit(1)
                .fixedSize()
                .disabled(isSending)
                .accessibilityLabel("Pause ad blocking for \(pause.spoken)")
        }
    }

    private var tryAgain: some View {
        Button("Try Again") { Task { await read() } }
    }

    private func row(_ words: String, button: String) -> some View {
        HStack {
            Text(verbatim: words)
            Spacer(minLength: 8)
            if actions.canPauseAds {
                Button(button) { send(nil) }
                    .buttonStyle(.bordered)
                    .buttonBorderShape(.capsule)
                    .disabled(isSending)
            }
        }
    }

    private func read() async {
        do {
            ads = try await actions.adBlocking()
            problem = nil
        } catch is CancellationError {
        } catch {
            problem = APIError.from(error).errorDescription
        }
    }

    /// nil turns it back on.
    private func send(_ pause: AdPause?) {
        isSending = true
        problem = nil
        Task {
            defer { isSending = false }
            do {
                if let now = try await actions.pauseAds(pause) { ads = now }
            } catch {
                // What is so now, and why it wasn't changed.
                let why = APIError.from(error).errorDescription
                await read()
                problem = why
            }
        }
    }
}
