import SwiftUI

/// An app of the catalog not on this machine yet: what it does, what comes with it, the settings it needs, and
/// Install, on a device that may make changes. A device that only looks gets the words alone.
struct AddAppView: View {
    let entry: CatalogEntry
    let model: DashboardViewModel
    /// Nil on a device that can't install.
    @State private var install: InstallViewModel?
    @Environment(ConnectAppsViewModel.self) private var connect
    @Environment(\.openURL) private var openURL

    init(entry: CatalogEntry, model: DashboardViewModel, install: InstallViewModel?) {
        self.entry = entry
        self.model = model
        _install = State(initialValue: install)
    }

    private func name(_ id: String) -> String { model.app(id: id)?.name ?? model.catalog?.entry(id)?.name ?? id }
    private func label(_ key: String) -> String { SettingWords.label(key, apps: model.catalog?.apps ?? []) }

    var body: some View {
        Form {
            Section {
                VStack(spacing: 8) {
                    AppLogo(id: entry.id, size: 72)
                    Text(verbatim: entry.name).font(.title2.weight(.bold)).foregroundStyle(Theme.ink)
                    Text(verbatim: entry.description)
                        .font(.callout)
                        .foregroundStyle(Theme.secondaryInk)
                        .multilineTextAlignment(.center)
                }
                .frame(maxWidth: .infinity)
                .accessibilityElement(children: .combine)
                .listRowBackground(Color.clear)
            }
            if entry.kind == "native" {
                Section { Text("Added on the computer").foregroundStyle(Theme.secondaryInk) }
            } else if let install {
                adding(install)
            } else {
                Section { Text("This device can only look.").foregroundStyle(Theme.secondaryInk) }
            }
            facts
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle(entry.name)
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .task { if let install, install.plan == nil, entry.kind != "native" { await install.read() } }
        .sensoryFeedback(.success, trigger: install?.successCount ?? 0)
        .sensoryFeedback(.error, trigger: install?.failureCount ?? 0)
    }

    @ViewBuilder
    private func adding(_ install: InstallViewModel) -> some View {
        switch install.phase {
        case .done(let started):
            Section {
                Label("\(entry.name) is ready", systemImage: "checkmark.circle.fill").foregroundStyle(Theme.success)
                ForEach(started) { s in
                    if let next = s.next, !next.isEmpty {
                        Text(verbatim: next).font(.callout).foregroundStyle(Theme.secondaryInk)
                    }
                    // Its address as Status has it for this device; the install's own is the computer's.
                    if let address = model.app(id: s.id)?.openAddress, let url = AppDetailView.httpsURL(address) {
                        Button("Open \(s.name)") { openURL(url) }
                    }
                }
                if connect.canConnect {
                    NavigationLink("Connect Apps") { ConnectAppsView(connect: connect, name: name, label: label) }
                }
            }
        case .carryingOn:
            Section { Label("Still installing on the computer", systemImage: "hourglass").foregroundStyle(Theme.secondaryInk) }
        case .installing(let step):
            Section {
                VStack(alignment: .leading, spacing: 8) {
                    ProgressView(value: step?.fraction ?? 0)
                    Text(verbatim: step?.words(name) ?? "Starting").font(.callout).foregroundStyle(Theme.secondaryInk)
                }
                .accessibilityElement(children: .combine)
            }
        case .planning, .ready:
            if !install.asks.isEmpty {
                Section("It needs") {
                    ForEach(install.asks, id: \.self) { key in
                        let value = Binding(get: { install.typed[key] ?? "" }, set: { install.typed[key] = $0 })
                        Group {
                            if InstallPlan.isSecret(key) { SecureField(label(key), text: value) } else { TextField(label(key), text: value) }
                        }
                        .autocorrectionDisabled()
                        #if os(iOS)
                        .textInputAutocapitalization(.never)
                        #endif
                        .onSubmit { Task { await install.read() } }
                    }
                }
            }
            Section {
                if let error = install.error { Text(verbatim: error).font(.callout).foregroundStyle(Theme.danger) }
                if let plan = install.plan {
                    ForEach(plan.why(label: label), id: \.self) { why in
                        Text(verbatim: why).font(.callout).foregroundStyle(Theme.warning)
                    }
                    if let tight = plan.tight { Text(verbatim: tight).font(.callout).foregroundStyle(Theme.warning) }
                    let with = plan.start.filter { $0 != entry.id && model.catalog?.entry($0)?.kind != "helper" }
                    if !with.isEmpty { LabeledContent("Comes with", value: with.map(name).joined(separator: ", ")) }
                }
                Button {
                    Task {
                        // What was typed last goes into the plan first.
                        if !install.canInstall || !install.asks.isEmpty { await install.read() }
                        await install.install(name: entry.name)
                    }
                } label: {
                    HStack {
                        Text("Install").fontWeight(.semibold)
                        if install.phase == .planning { Spacer(); ProgressView().controlSize(.small) }
                    }
                }
                .disabled(install.phase == .planning || (install.asks.isEmpty ? !install.canInstall : install.asks.contains { (install.typed[$0] ?? "").isEmpty }))
            }
        }
    }

    @ViewBuilder
    private var facts: some View {
        if entry.warning != nil || !entry.replaces.isEmpty || entry.phone != nil {
            Section {
                if let warning = entry.warning, !warning.isEmpty {
                    Label(ConnectSummary.plain(warning, label: label), systemImage: "info.circle").font(.callout).foregroundStyle(Theme.secondaryInk)
                }
                if !entry.replaces.isEmpty { LabeledContent("Replaces", value: entry.replaces.joined(separator: ", ")) }
                if let phone = entry.phone, !phone.isEmpty { LabeledContent("On your phone", value: phone) }
            }
        }
    }
}
