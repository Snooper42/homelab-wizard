import SwiftUI
#if canImport(UIKit)
import UIKit
#endif

/// The computer app's Setup and Settings screens, with what a phone can
/// reach of them. Setup: what still needs you, and how this machine is
/// doing (its system, Look for problems). Settings, laid out as the
/// system's own: the homelab on top (this device's page behind it), the
/// switches, the homelab's settings a section a row, then help and About.
struct ComputerView: View {
    enum Page {
        case setup, settings
    }

    let computer: ComputerViewModel
    var page: Page = .settings
    @Environment(AppCoordinator.self) private var coordinator
    @Environment(DashboardViewModel.self) private var dashboard
    @Environment(AppActionsViewModel.self) private var actions
    @Environment(ConnectAppsViewModel.self) private var connect
    /// The widget, on this device (WidgetSummaryStore).
    @State private var widgetOn = WidgetSummaryStore.isEnabled
    @State private var moneyWidgetOn = MoneyLineStore.isEnabled
    /// Who notifies this device of alerts (AlertNotifications).
    @State private var alertSource = AlertNotifications().source
    @State private var alertSourceProblem: String?
    /// A switch's own page, opened from its ⓘ (the everyday ones atop Settings).
    @State private var about: String?

    /// Setup, one of Settings' pages: how many steps are left, while some are.
    private var setupRow: some View {
        Section {
            NavigationLink {
                ComputerView(computer: computer, page: .setup)
            } label: {
                LabeledContent {
                    if let steps = computer.setupSteps, !SetupChecklist.progress(steps).allDone {
                        let p = SetupChecklist.progress(steps)
                        Text(verbatim: "\(p.total - p.done) left").monospacedDigit()
                    }
                } label: {
                    IconTileLabel(title: "Setup", systemImage: DashboardViewModel.SidebarItem.setup.systemImage, tint: TileColour.indigo)
                }
            }
        }
    }

    var body: some View {
        @Bindable var computer = computer
        Form {
            switch page {
            case .setup:
                if computer.canSeeSetup { SetupChecklistSections(computer: computer) }
                hostSection
                fixSection
                updateAllSection
                if connect.canConnect { connectSection }
                if actions.canCleanUp { cleanupSection }
            case .settings:
                // The homelab, Setup, the household (its phones), Automatic Care, this device's; the rest a tap down.
                homelabCard
                setupRow
                if computer.canListPhones { phonesSection }
                if actions.computerAnswers("AlertLog") || computer.canSetAlerts {
                    Section {
                        if computer.canSetAlerts {
                            NavigationLink {
                                AlertSettingsPage(model: computer.alertSettings(), computerName: (computer.host?.os ?? "").localizedCaseInsensitiveContains("mac") ? "the Mac" : "the Computer")
                            } label: {
                                IconTileLabel(title: "Alerts", systemImage: "bell.badge", tint: TileColour.red)
                            }
                        }
                        if actions.computerAnswers("AlertLog") {
                            NavigationLink {
                                AlertLogView()
                            } label: {
                                IconTileLabel(title: "Alerts Sent", systemImage: "bell", tint: TileColour.red)
                            }
                        }
                    }
                }
                homelabFirstSection
                thisDeviceSection
                everythingElseSection
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationDestination(item: $about) { key in
            SettingDetailView(computer: computer, key: key, label: SettingWords.label(key, apps: dashboard.catalog?.apps ?? []))
        }
        .task {
            await computer.load()
            if page == .settings {
                await computer.loadForm()
                await computer.loadPhones()
            }
        }
        // Settings' Setup row: how many steps are left, once this device may see them (known after unlock).
        .task(id: computer.canSeeSetup) { if page == .settings { await computer.loadSetup() } }
        .refreshable {
            await computer.load()
            if page == .settings {
                await computer.loadForm()
                await computer.loadPhones()
            }
            // Setup's page, and Settings' Setup row with how many steps are left.
            await computer.loadSetup()
        }
        .sheet(item: $computer.report) { report in
            ReportView(report: report)
        }
        .navigationTitle(page == .setup ? "Setup" : "Settings")
    }

    // MARK: Setup

    @ViewBuilder
    private var hostSection: some View {
        Section("This Machine") {
            if let host = computer.host {
                LabeledContent("System", value: [host.os, host.machine].filter { !$0.isEmpty }.joined(separator: " · "))
                LabeledContent("Containers") {
                    HStack(spacing: 6) {
                        Text(host.runtime.isEmpty ? "Unknown" : host.runtime)
                        Image(systemName: host.runtimeOK ? "circle.fill" : "xmark.octagon.fill")
                            .foregroundStyle(host.runtimeOK ? Theme.success : Theme.danger)
                            .accessibilityLabel(host.runtimeOK ? "Running" : "Not answering")
                    }
                }
                if !host.scheduler.isEmpty {
                    LabeledContent("Scheduler", value: host.scheduler)
                }
                LabeledContent("Homelab Wizard", value: host.version)
                if !host.supported {
                    Label("This system isn't one Homelab Wizard supports.", systemImage: "exclamationmark.triangle")
                        .foregroundStyle(Theme.warning)
                }
            } else if let error = computer.hostError {
                Text(error).foregroundStyle(.secondary)
            } else {
                ProgressView()
            }
        }
    }

    private var fixSection: some View {
        Section {
            TaskButton(task: .fix)
        } header: {
            Text("Problems")
        }
    }

    /// Update all apps, beside Look for Problems, as the computer's Status button.
    private var updateAllSection: some View {
        Section {
            TaskButton(task: .updateAll)
        } header: {
            Text("Updates")
        }
    }

    /// Connect apps, as in the computer's More… menu.
    private var connectSection: some View {
        Section {
            NavigationLink {
                ConnectAppsView(
                    connect: connect,
                    name: { id in dashboard.app(id: id)?.name ?? dashboard.catalog?.entry(id)?.name ?? id },
                    label: { key in SettingWords.label(key, apps: dashboard.catalog?.apps ?? []) }
                )
            } label: {
                Label("Connect Apps", systemImage: "link")
            }
        }
    }

    /// Remove old containers, as in the computer's More… menu.
    private var cleanupSection: some View {
        Section {
            TaskButton(task: .cleanup)
        }
    }

    // MARK: Settings

    /// "iPhone", "iPad" or "Mac", for "This iPhone can make changes".
    private var deviceWord: String {
        #if os(iOS)
        UIDevice.current.userInterfaceIdiom == .pad ? "iPad" : "iPhone"
        #else
        "Mac"
        #endif
    }

    /// The homelab this device is paired with, and what it may do; this
    /// device's own page behind it.
    private var homelabCard: some View {
        Section {
            NavigationLink {
                ThisDevicePage()
            } label: {
                HStack(spacing: 14) {
                    AppMark(size: 56)
                    VStack(alignment: .leading, spacing: 2) {
                        Text("Homelab Wizard")
                            .font(.headline)
                        if let server = coordinator.serverName {
                            Text(verbatim: server)
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                                .lineLimit(1)
                        }
                        if let device = coordinator.device {
                            Text(device.canChange ? "This \(deviceWord) can make changes" : "This \(deviceWord) can only look")
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(device.canChange ? Theme.success : Theme.secondaryInk)
                        }
                    }
                }
                .padding(.vertical, 6)
            }
        }
    }

    private var widgetName: String {
        #if os(macOS)
        "Desktop widget"
        #else
        "Home Screen widget"
        #endif
    }

    private var lockName: String {
        #if os(macOS)
        "Touch ID lock"
        #else
        "Face ID lock"
        #endif
    }

    /// Automatic Care, as the computer's Settings › General: nightly updates,
    /// restarting an app that stops answering, undoing an update that breaks
    /// one, then quiet hours and alerts on the computer's screen, where the
    /// computer has them (`firstSettings`). The rest are under Everything Else.
    private var homelabFirstSection: some View {
        Section {
            if let updates = computer.updates {
                Toggle(isOn: Binding(
                    get: { !updates.paused },
                    set: { on in Task { await computer.setNightlyUpdates(on: on) } }
                )) {
                    IconTileLabel(title: "Update apps nightly", systemImage: "arrow.triangle.2.circlepath", tint: TileColour.green,
                                  subtitle: updates.schedule.isEmpty ? nil : ClockWords.schedule(updates.schedule))
                }
                .disabled(!computer.canChange || computer.isSavingUpdates)
                if let error = computer.updatesError {
                    Text(error).font(.callout).foregroundStyle(Theme.danger)
                }
            }
            if let form = computer.form {
                ForEach(form.firstSettings) { setting in
                    SettingRow(computer: computer, setting: setting, form: form,
                               label: SettingWords.label(setting.key, apps: dashboard.catalog?.apps ?? []), about: $about,
                               look: CareLook.row(setting.key, value: setting.value))
                }
            }
        } header: {
            Text("Automatic Care")
        } footer: {
            if computer.updates != nil, !computer.canChange {
                Text("This device can only look.")
            } else if computer.updates?.paused == true {
                Text("Apps keep their versions until this is back on.")
            } else if computer.canChange {
                Text("A change asks for \(lockName.replacingOccurrences(of: " lock", with: "")) first.")
            }
        }
    }

    /// Settings › Devices: the other paired phones and iPads.
    private var phonesSection: some View {
        Section {
            NavigationLink {
                PhonesPage(computer: computer)
            } label: {
                IconTileLabel(title: "Phones and iPads", systemImage: "iphone", tint: TileColour.indigo, subtitle: CareLook.phones(computer.phones))
            }
        } header: {
            Text("Household")
        }
    }

    /// This device's own: the lock, the widget, and who notifies it.
    private var thisDeviceSection: some View {
        Section {
            LabeledContent {
                Text("On")
            } label: {
                IconTileLabel(title: lockName, systemImage: "faceid", tint: TileColour.indigo)
            }
            .accessibilityHint("The app locks when it leaves the screen, or after the time below, and asks again before any change.")
            #if os(iOS)
            Picker(selection: Binding(get: { coordinator.lockAfter }, set: { coordinator.lockAfter = $0 })) {
                ForEach(LockAfter.allCases) { choice in
                    Text(choice.label).tag(choice)
                }
            } label: {
                IconTileLabel(title: "Lock After", systemImage: "lock.rotation", tint: TileColour.indigo)
            }
            #endif
            if WidgetSummaryStore.isAvailable {
                Toggle(isOn: Binding(get: { widgetOn }, set: { on in Task { await setWidget(on) } })) {
                    IconTileLabel(title: widgetName, systemImage: "square.grid.2x2", tint: TileColour.blue)
                }
                // Words only, never an amount.
                Toggle(isOn: Binding(get: { moneyWidgetOn }, set: { on in Task { await setMoneyWidget(on) } })) {
                    IconTileLabel(title: "Money widget", systemImage: "dollarsign.square", tint: TileColour.green)
                }
            }
            if actions.computerAnswers("AlertLog") {
                Picker(selection: Binding(get: { alertSource }, set: { source in Task { await setAlertSource(source) } })) {
                    ForEach(AlertSource.allCases) { source in
                        Text(source.label).tag(source)
                    }
                } label: {
                    IconTileLabel(title: "Alerts From", systemImage: "bell.badge", tint: TileColour.red)
                }
                if let alertSourceProblem {
                    Text(alertSourceProblem).font(.callout).foregroundStyle(Theme.danger)
                }
            }
        } header: {
            Text("This \(deviceWord)")
        } footer: {
            VStack(alignment: .leading, spacing: 8) {
                #if os(iOS)
                Text(verbatim: coordinator.lockAfter.words)
                #endif
                if WidgetSummaryStore.isAvailable {
                    Text("The money widget shows words only, never an amount.")
                }
                if actions.computerAnswers("AlertLog") {
                    switch alertSource {
                    case .ntfy:
                        EmptyView()
                    case .thisApp:
                        Text("Only while this app is open; a locked phone hears from the ntfy app. Turn ntfy's off here if alerts arrive twice.")
                    }
                }
            }
        }
    }

    /// Every homelab setting by section, a report for your helper, and About.
    private var everythingElseSection: some View {
        Section {
            NavigationLink {
                Form { homelabSettingsSection }
                    .formStyle(.grouped)
                    .themedCanvas()
                    .navigationTitle("Homelab Settings")
            } label: {
                IconTileLabel(title: "All homelab settings", systemImage: "gearshape.2.fill", tint: TileColour.grey,
                              subtitle: "Domain, storage, each app's own") {
                    if let form = computer.form { Text("\(form.settings.count)") }
                }
            }
            Button {
                Task { await computer.makeReport() }
            } label: {
                IconTileLabel(title: "Get help", systemImage: "doc.text.fill", tint: TileColour.teal,
                              subtitle: "A report for your helper, passwords removed") {
                    if computer.isMakingReport { ProgressView().controlSize(.small) }
                }
            }
            .foregroundStyle(Theme.ink)
            .disabled(computer.isMakingReport)
            if let error = computer.reportError {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
            NavigationLink {
                AboutPage()
            } label: {
                IconTileLabel(title: "About", systemImage: "info", tint: TileColour.grey)
            }
        } header: {
            Text("Everything Else")
        } footer: {
            Text("You see the report before it's shared.")
        }
    }

    /// This app notifying asks to show notifications first; no means the
    /// ntfy app goes on notifying.
    private func setAlertSource(_ source: AlertSource) async {
        alertSourceProblem = nil
        if source == .thisApp, !(await LocalAlerts.ask()) {
            alertSourceProblem = "Notifications are off for Homelab: turn them on in the Settings app, then pick This App again."
            return
        }
        AlertNotifications().source = source
        alertSource = source
    }

    /// The money widget shows words without unlocking ("On track until Nov 19",
    /// "Next bill tomorrow", never an amount), so turning it on asks first;
    /// off clears them at once. Its words are written the next time Finances is read.
    private func setMoneyWidget(_ on: Bool) async {
        if on {
            guard await coordinator.authorizeChange(reason: "Show how Finances stands, in words, on the money widget.") else { return }
            MoneyLineStore.isEnabled = true
        } else {
            MoneyLineStore.isEnabled = false
        }
        moneyWidgetOn = MoneyLineStore.isEnabled
        WidgetSummaryStore.reloadWidget()
    }

    /// Turning the widget on lets a line show without unlocking, so it asks
    /// the owner first. Turning it off clears the line at once.
    private func setWidget(_ on: Bool) async {
        if on {
            guard await coordinator.authorizeChange(reason: "Show the homelab's health on the widget.") else { return }
            WidgetSummaryStore.isEnabled = true
            WidgetSummaryStore.save(WidgetSummary(needALook: dashboard.attentionCount, at: Date()))
        } else {
            WidgetSummaryStore.isEnabled = false
        }
        widgetOn = WidgetSummaryStore.isEnabled
        WidgetSummaryStore.reloadWidget()
    }

    /// The Settings form, a row a section with its icon, as the computer's
    /// Settings lists its pages.
    @ViewBuilder
    private var homelabSettingsSection: some View {
        Section {
            if let form = computer.form {
                ForEach(form.sections) { section in
                    let look = Self.look(of: section.name)
                    NavigationLink {
                        SettingsFormView(computer: computer, section: section.name)
                    } label: {
                        IconTileLabel(title: SettingWords.section(section.name), systemImage: look.symbol, tint: look.tint) {
                            Text("\(section.settings.count)")
                        }
                    }
                }
                NavigationLink {
                    SettingsFormView(computer: computer, section: nil)
                } label: {
                    IconTileLabel(title: "Search all settings", systemImage: "magnifyingglass", tint: TileColour.grey)
                }
            } else if computer.formNotServed {
                Text("Update Homelab Wizard on the computer to see its settings here.")
                    .foregroundStyle(.secondary)
            } else if let error = computer.formError {
                Text(error).foregroundStyle(.secondary)
            } else {
                ProgressView()
            }
        } header: {
            Text("Homelab Settings")
        } footer: {
            if computer.form != nil, !computer.canChange {
                Text("This device can only look.")
            }
        }
    }

    /// Each section of the computer's Settings, by its name, as an icon on a tile.
    nonisolated static func look(of section: String) -> (symbol: String, tint: Color) {
        let name = section.lowercased()
        if name.hasPrefix("this mac") || name.hasPrefix("this machine") { return ("desktopcomputer", TileColour.grey) }
        if name.hasPrefix("storage") { return ("externaldrive.fill", TileColour.orange) }
        if name.hasPrefix("domain") { return ("globe", TileColour.blue) }
        if name.contains("proxy") || name.contains("crowdsec") { return ("lock.shield.fill", TileColour.green) }
        if name.hasPrefix("adguard") { return ("hand.raised.fill", TileColour.teal) }
        if name.hasPrefix("notification") { return ("bell.fill", TileColour.red) }
        if name.hasPrefix("tidy") { return ("sparkles", TileColour.purple) }
        if name.contains("port") { return ("number", TileColour.indigo) }
        if name.contains("secret") || name.hasPrefix("app settings") { return ("key.fill", TileColour.indigo) }
        return ("gearshape.fill", TileColour.grey)
    }
}

/// This device: how it's paired, what it may do, and Unpair.
struct ThisDevicePage: View {
    @Environment(AppCoordinator.self) private var coordinator
    @State private var confirmingUnpair = false

    var body: some View {
        Form {
            Section {
                if let device = coordinator.device {
                    LabeledContent("Paired as", value: device.name)
                    LabeledContent("Can", value: device.canChange ? "Look and make changes" : "Only look")
                    if let paired = device.paired {
                        LabeledContent("Paired on") { Text(paired, format: .dateTime.year().month().day()) }
                    }
                    if device.unencrypted {
                        Label("Paired without https: look-only for good.", systemImage: "lock.open.fill")
                            .foregroundStyle(Theme.warning)
                    }
                    LabeledContent("ID") {
                        Text(verbatim: device.id).font(.body.monospaced()).textSelection(.enabled)
                    }
                }
                if let server = coordinator.serverName {
                    LabeledContent("Computer") {
                        Text(verbatim: server).textSelection(.enabled)
                    }
                }
            } footer: {
                Text("Lost it? Remove it on the computer, in Settings › Devices.")
            }
            Section {
                Button("Unpair This Device…", role: .destructive) { confirmingUnpair = true }
                    .confirmationDialog("Unpair this device?", isPresented: $confirmingUnpair, titleVisibility: .visible) {
                        Button("Unpair", role: .destructive) { coordinator.unpair() }
                    } message: {
                        Text("It forgets the homelab. Remove it on the computer too, in Settings › Devices.")
                    }
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle("This Device")
    }
}

/// Where the apps' and payees' logos come from (licenses/THIRD-PARTY.md).
private struct AboutPage: View {
    var body: some View {
        Form {
            Section {
                VStack(spacing: 8) {
                    AppMark(size: 72)
                    Text("Homelab Wizard").font(.title3.weight(.semibold))
                    Text("Your apps, at home").font(.subheadline).foregroundStyle(.secondary)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 8)
                .listRowBackground(Color.clear)
            }
            // This app's version (scripts/app-version.sh): the computer's release it was built with, as under This Machine.
            if let version = AppVersion.current {
                Section {
                    LabeledContent("Homelab app", value: version.text)
                }
            }
            Section("Logos") {
                Text("App logos from dashboard-icons by homarr-labs, under the Apache License 2.0. Payee logos from simple-icons, under CC0. Product names and logos belong to their owners, and are here only to tell the apps and payees apart.")
                    .font(.footnote)
                    .foregroundStyle(.secondary)
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle("About")
    }
}

/// A button that runs a whole-homelab job, with its progress and its error.
struct TaskButton: View {
    @Environment(HomelabTasksViewModel.self) private var tasks
    let task: HomelabTask

    var body: some View {
        if tasks.canRun {
            Button {
                tasks.start(task)
            } label: {
                HStack {
                    Label(task.title, systemImage: task.systemImage)
                    if tasks.running == task {
                        Spacer()
                        ProgressView().controlSize(.small)
                        Text(task.progressTitle).font(.caption).foregroundStyle(.secondary)
                    }
                }
            }
            .disabled(tasks.running != nil)
            if let error = tasks.errors[task] {
                Text(error).font(.callout).foregroundStyle(Theme.danger)
            }
        } else {
            Label(task.title, systemImage: task.systemImage)
                .foregroundStyle(.secondary)
            Text("This device can only look.")
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }
}

/// What a job printed. For a fix plan, it also offers Fix These.
struct TaskOutputView: View {
    let output: HomelabTasksViewModel.Output
    @Environment(HomelabTasksViewModel.self) private var tasks
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    if let outcome = output.outcome, !outcome.problems.isEmpty {
                        // Why, in the computer's words.
                        VStack(alignment: .leading, spacing: 8) {
                            Label("What Happened", systemImage: "exclamationmark.triangle.fill")
                                .font(.headline)
                                .foregroundStyle(Theme.warning)
                            if let lead = outcome.lead {
                                Text(verbatim: lead).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                            }
                            ForEach(Array(outcome.problems.enumerated()), id: \.offset) { _, problem in
                                Label {
                                    Text(verbatim: problem)
                                } icon: {
                                    Image(systemName: "circle.fill").font(.system(size: 6)).foregroundStyle(Theme.warning)
                                }
                                .font(.callout)
                            }
                        }
                        .padding(14)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Theme.warning.opacity(0.10), in: RoundedRectangle(cornerRadius: 14))
                    } else if output.failed {
                        Label("It didn't finish", systemImage: "xmark.octagon.fill")
                            .foregroundStyle(Theme.danger)
                            .font(.headline)
                    }
                    if let plan = output.plan {
                        TaskPlanRows(plan: plan)
                    } else if output.isPreview {
                        // An older computer sends no rows, and nothing is changed unseen.
                        Label("Update Homelab Wizard on the computer to see and do this here.", systemImage: "desktopcomputer")
                            .foregroundStyle(Theme.secondaryInk)
                    } else if !output.failed {
                        Text("Done")
                            .font(.headline)
                    }
                }
                .padding()
            }
            .safeAreaInset(edge: .bottom) {
                // One app left has its own button.
                if output.isPreview, output.plan != nil, output.task != .updateAll || output.plan.map({ $0.rows.count { $0.button != nil } > 1 }) ?? true {
                    VStack(spacing: 6) {
                        Button(role: output.task == .updateAll ? nil : .destructive) {
                            tasks.start(output.task, apply: true)
                        } label: {
                            Text(output.task.applyTitle).fontWeight(.semibold).frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(Theme.accentFill)
                        .controlSize(.large)
                        .disabled(tasks.running != nil)
                        if output.task != .updateAll {
                            Text("Nothing has changed yet.")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                        }
                    }
                    .padding()
                    .background(.bar)
                }
            }
            .themedCanvas()
            .navigationTitle(output.title)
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
        .frame(minWidth: 560, minHeight: 400)
        #endif
    }
}

/// A job's rows: each app with its logo, its versions or what's wrong, and two words on the right; the apps it leaves
/// alone folded under their count.
struct TaskPlanRows: View {
    let plan: TaskPlan
    @Environment(HomelabTasksViewModel.self) private var tasks
    @State private var open = false

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if plan.rows.isEmpty {
                Text(verbatim: plan.clear)
                    .font(.headline)
                    .foregroundStyle(Theme.ink)
                    .padding(.vertical, 6)
            } else {
                if !plan.say.isEmpty {
                    Text(verbatim: plan.say).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                }
                list(plan.rows)
            }
            if !plan.rest.isEmpty {
                DisclosureGroup(isExpanded: $open) {
                    list(plan.rest).padding(.top, 8)
                } label: {
                    Text(verbatim: plan.restTitle).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                }
                .tint(Theme.secondaryInk)
            }
            if !plan.held.isEmpty {
                Text(verbatim: plan.held).font(.footnote).foregroundStyle(Theme.secondaryInk)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func list(_ rows: [TaskPlan.Row]) -> some View {
        VStack(spacing: 0) {
            ForEach(rows) { row in
                HStack(spacing: 12) {
                    if let app = row.app {
                        AppLogo(id: app, size: 28)
                    } else {
                        Image(systemName: "wrench.and.screwdriver")
                            .foregroundStyle(Theme.secondaryInk)
                            .frame(width: 28, height: 28)
                    }
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: row.name).fontWeight(.semibold).foregroundStyle(Theme.ink)
                        if row.button != nil, row.tone == .bad {
                            Text("Didn't update").font(.footnote).foregroundStyle(Theme.danger)
                        } else if !row.detail.isEmpty {
                            Text(verbatim: row.detail).font(.footnote).foregroundStyle(Theme.secondaryInk)
                        }
                    }
                    Spacer(minLength: 8)
                    if tasks.updating == row.id {
                        ProgressView().controlSize(.small).accessibilityLabel("Updating \(row.name)")
                    } else if let button = row.button {
                        Button(button) { Task { await tasks.update(row) } }
                            .buttonStyle(.bordered)
                            .buttonBorderShape(.capsule)
                            .tint(Theme.accent)
                            .fontWeight(.semibold)
                            .disabled(tasks.running != nil)
                            .accessibilityLabel("\(button), \(row.name)")
                    } else {
                        Text(verbatim: row.status)
                            .font(.subheadline)
                            .multilineTextAlignment(.trailing)
                            .foregroundStyle(tint(row.tone))
                    }
                }
                .padding(.vertical, 10)
                .accessibilityElement(children: row.button == nil ? .combine : .contain)
                if row.id != rows.last?.id { Divider() }
            }
        }
        .padding(.horizontal, 14)
        .card()
    }

    private func tint(_ tone: TaskPlan.Tone) -> Color {
        switch tone {
        case .ready: Theme.accent
        case .good: Theme.success
        case .bad: Theme.danger
        case .quiet: Theme.secondaryInk
        }
    }
}

/// The diagnostics report, shown in full before it's shared.
struct ReportView: View {
    let report: DiagnosticsReport
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            ScrollView {
                Text(verbatim: report.text)
                    .font(.system(.caption, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding()
            }
            .safeAreaInset(edge: .top) {
                VStack(alignment: .leading, spacing: 4) {
                    Label("Secrets are removed. Read it through before you share it.", systemImage: "eye")
                    if let helper = report.helper, !helper.isEmpty {
                        Text("Your helper: \(helper)").foregroundStyle(.secondary)
                    }
                }
                .font(.callout)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding()
                .background(.bar)
            }
            .navigationTitle("Diagnostics Report")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Close") { dismiss() }
                }
                ToolbarItem(placement: .primaryAction) {
                    ShareLink(item: report.text, subject: Text("Homelab diagnostics report"), message: Text("Here's my homelab's diagnostics report.")) {
                        Label("Share", systemImage: "square.and.arrow.up")
                    }
                }
            }
        }
        #if os(macOS)
        .frame(minWidth: 640, minHeight: 480)
        #endif
    }
}
