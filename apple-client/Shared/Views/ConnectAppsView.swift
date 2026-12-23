import SwiftUI

/// Connect apps, as the computer's sheet: what needs you first, a row an app, then what was connected.
struct ConnectAppsView: View {
    let connect: ConnectAppsViewModel
    /// An app's name by its id, and a setting's by its key.
    let name: (String) -> String
    let label: (String) -> String

    var body: some View {
        let summary = ConnectSummary(connect.links)
        Form {
            Section {
                Button {
                    Task { await connect.connect() }
                } label: {
                    HStack {
                        Label(connect.hasRun ? "Connect Again" : "Connect Apps", systemImage: "link")
                        if connect.isRunning {
                            Spacer()
                            ProgressView().controlSize(.small)
                        }
                    }
                }
                .disabled(connect.isRunning)
            } footer: {
                if !connect.links.isEmpty {
                    Text(verbatim: summary.title(running: connect.isRunning))
                        .foregroundStyle(!connect.isRunning && !summary.troubles.isEmpty ? Theme.warning : Theme.secondaryInk)
                } else if connect.hasRun, !connect.isRunning {
                    Text("Nothing to connect: none of the apps it links is running.")
                }
            }
            if let error = connect.error {
                Section { Text(verbatim: error).font(.callout).foregroundStyle(Theme.danger) }
            }
            if !summary.troubles.isEmpty {
                Section("Needs attention") {
                    ForEach(summary.troubles) { t in
                        TroubleRow(trouble: t, connect: connect, name: t.app.isEmpty ? t.cause.text : name(t.app), label: label)
                    }
                }
            }
            if !summary.connected.isEmpty {
                Section("Connected") {
                    ForEach(summary.connected) { g in
                        DisclosureGroup {
                            ForEach(Array(g.links.enumerated()), id: \.offset) { _, l in
                                Text(verbatim: l.words).font(.callout).foregroundStyle(Theme.secondaryInk)
                            }
                        } label: {
                            HStack(spacing: 12) {
                                AppLogo(id: g.app.isEmpty ? nil : g.app, size: 28)
                                Text(verbatim: g.app.isEmpty ? g.links[0].text : name(g.app))
                                Spacer(minLength: 8)
                                Text(verbatim: "\(g.links.count)").monospacedDigit().foregroundStyle(Theme.secondaryInk)
                            }
                            .accessibilityElement(children: .combine)
                        }
                    }
                }
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle("Connect Apps")
        .sensoryFeedback(.success, trigger: connect.successCount)
        .sensoryFeedback(.error, trigger: connect.failureCount)
    }
}

/// An app with something wrong: its two or three words, its fix, and why behind them.
private struct TroubleRow: View {
    let trouble: ConnectSummary.Trouble
    let connect: ConnectAppsViewModel
    let name: String
    let label: (String) -> String
    @State private var user = ""
    @State private var password = ""

    var body: some View {
        DisclosureGroup {
            VStack(alignment: .leading, spacing: 8) {
                rule(trouble.cause)
                ForEach(Array((trouble.others + trouble.blocked).enumerated()), id: \.offset) { _, l in rule(l) }
                if !trouble.cause.settings.isEmpty {
                    Text(verbatim: "In the computer's Settings: " + trouble.cause.settings.map(label).joined(separator: ", "))
                        .font(.callout).foregroundStyle(Theme.secondaryInk)
                }
            }
        } label: {
            HStack(spacing: 12) {
                AppLogo(id: trouble.app.isEmpty ? nil : trouble.app, size: 28)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: name).fontWeight(.semibold)
                    Text(verbatim: trouble.words).font(.footnote)
                        .foregroundStyle(trouble.cause.state == "failed" ? Theme.danger : Theme.warning)
                }
            }
            .accessibilityElement(children: .combine)
        }
        if let title = ConnectAppsViewModel.fixes[trouble.cause.fix] {
            Button(title) { Task { await connect.fix(trouble.cause.fix) } }
                .disabled(connect.isRunning)
        }
        if trouble.cause.fix == "seerr-signin" {
            TextField("Jellyfin administrator", text: $user)
                .textContentType(.username)
                .autocorrectionDisabled()
                #if os(iOS)
                .textInputAutocapitalization(.never)
                #endif
            SecureField("Password", text: $password)
                .textContentType(.password)
            Button("Sign Seerr In") {
                let typed = password
                password = ""
                Task { await connect.signSeerrIn(user: user, password: typed) }
            }
            .disabled(connect.isRunning || user.trimmingCharacters(in: .whitespaces).isEmpty)
        }
    }

    private func rule(_ l: WireLink) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(verbatim: l.words).font(.callout).foregroundStyle(Theme.ink)
            let why = l.blocked ? "Blocked" : ConnectSummary.plain(l.detail, label: label)
            if !why.isEmpty { Text(verbatim: why).font(.footnote).foregroundStyle(Theme.secondaryInk) }
        }
    }
}
