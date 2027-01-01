import SwiftUI

/// Settings › Alerts: each kind of alert and where it comes, when alerts
/// stay quiet, and what each device hears, as the web page has it.
struct AlertSettingsPage: View {
    @State var model: AlertSettingsViewModel
    /// "the Mac" or "the Computer": the homelab's own.
    let computerName: String

    var body: some View {
        Form {
            if let settings = model.settings {
                if let problem = model.problem {
                    Text(verbatim: problem).foregroundStyle(Theme.danger)
                }
                Section {
                    pauseRow(settings)
                } footer: {
                    if settings.pausedUntil != nil { Text("Serious ones still come.") }
                }
                Section("What to Tell You") {
                    ForEach(settings.kinds) { kind in
                        NavigationLink {
                            AlertKindPage(model: model, id: kind.id, computerName: computerName)
                        } label: {
                            LabeledContent {
                                Text(verbatim: kind.chosen(screen: settings.screen))
                            } label: {
                                Text(verbatim: kind.name)
                                Text(verbatim: kind.says)
                            }
                        }
                    }
                }
                whenSection(settings)
                Section("On \(computerName)") {
                    Toggle("Notifications", isOn: Binding(get: { settings.screen }, set: { model.setScreen($0) }))
                    if settings.screen {
                        Toggle("Sound", isOn: Binding(get: { settings.screenSound }, set: { model.setScreenSound($0) }))
                    }
                }
                let devices = settings.devices.filter(\.on)
                if !devices.isEmpty {
                    Section("Phones and Browsers") {
                        ForEach(devices) { device in
                            NavigationLink {
                                AlertDevicePage(model: model, id: device.id)
                            } label: {
                                Text(verbatim: device.name)
                            }
                        }
                    }
                }
            } else if let problem = model.problem {
                Text(verbatim: problem).foregroundStyle(Theme.secondaryInk)
            } else {
                ProgressView()
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle("Alerts")
        .task { await model.load() }
        .refreshable { await model.load() }
    }

    @ViewBuilder
    private func pauseRow(_ settings: AlertSettings) -> some View {
        if let until = settings.pausedUntil {
            LabeledContent {
                Button("Resume") { model.resume() }
            } label: {
                Text("Alerts Are Paused")
                Text(verbatim: "Until \(WatchdogSummary.wakeText(until))")
            }
        } else {
            LabeledContent("Pause Alerts") {
                Menu("Not Paused") {
                    ForEach(AlertPause.allCases) { pause in
                        Button(pause.label) { model.pause(pause) }
                    }
                }
            }
        }
    }

    private func whenSection(_ settings: AlertSettings) -> some View {
        Section {
            Toggle("Quiet Hours", isOn: quiet(settings, \.isOn))
            if settings.quiet.isOn {
                HourPicker(title: "From", hour: quiet(settings, \.from), except: settings.quiet.to)
                HourPicker(title: "To", hour: quiet(settings, \.to), except: settings.quiet.from)
            }
            if settings.usesSummary {
                HourPicker(title: "Daily Summary", hour: Binding(get: { settings.summaryHour }, set: { model.setSummaryHour($0) }), except: nil)
            }
        } header: {
            Text("When")
        } footer: {
            Text("In the quiet hours alerts come without a sound, but for serious ones.")
        }
    }

    private func quiet<Value: Sendable>(_ settings: AlertSettings, _ part: WritableKeyPath<QuietHours, Value> & Sendable) -> Binding<Value> {
        Binding(get: { settings.quiet[keyPath: part] }, set: { value in
            var next = settings.quiet
            next[keyPath: part] = value
            model.setQuiet(next)
        })
    }
}

/// One kind's choices.
private struct AlertKindPage: View {
    let model: AlertSettingsViewModel
    let id: AlertKind.ID
    let computerName: String

    var body: some View {
        Form {
            if let settings = model.settings, let kind = settings.kinds.first(where: { $0.id == id }) {
                if let problem = model.problem {
                    Text(verbatim: problem).foregroundStyle(Theme.danger)
                }
                Section {
                    Toggle("Allow", isOn: isOn(kind, \.off))
                } footer: {
                    Text(verbatim: kind.says)
                }
                if !kind.choice.off {
                    if kind.canWait {
                        Section {
                            Picker("When", selection: Binding(get: { kind.choice.summary }, set: { on in model.setKind(id) { $0.summary = on } })) {
                                Text("Right Away").tag(false)
                                Text("In the Daily Summary").tag(true)
                            }
                        }
                    }
                    Section {
                        if settings.screen {
                            Toggle(isOn: isOn(kind, \.screenOff)) { Text(verbatim: "On \(computerName)") }
                        }
                        Toggle("On Phones and Browsers", isOn: isOn(kind, \.phonesOff))
                        if !kind.choice.summary {
                            Toggle("Sound", isOn: isOn(kind, \.soundOff))
                        }
                    }
                    if kind.serious {
                        Section {
                            Toggle("Serious Ones at Any Hour", isOn: isOn(kind, \.waitsOff))
                        } footer: {
                            Text("Backups failing for days, or the password vault out of reach, sound in the quiet hours and while alerts are paused.")
                        }
                    }
                }
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle(Text(verbatim: model.settings?.kinds.first { $0.id == id }?.name ?? "Alerts"))
    }

    /// The computer keeps what is off; a switch shows what is on.
    private func isOn(_ kind: AlertKind, _ off: WritableKeyPath<AlertChoice, Bool> & Sendable) -> Binding<Bool> {
        Binding(get: { !kind.choice[keyPath: off] }, set: { on in model.setKind(id) { $0[keyPath: off] = !on } })
    }
}

/// What one device hears.
private struct AlertDevicePage: View {
    let model: AlertSettingsViewModel
    let id: AlertDevice.ID

    var body: some View {
        Form {
            if let settings = model.settings, let device = settings.devices.first(where: { $0.id == id }) {
                if let problem = model.problem {
                    Text(verbatim: problem).foregroundStyle(Theme.danger)
                }
                Section {
                    Toggle("Show Details", isOn: Binding(get: { !device.hidesDetails }, set: { on in model.setDevice(id) { $0.hidesDetails = !on } }))
                    Toggle("Count on the App’s Icon", isOn: Binding(get: { !device.noBadge }, set: { on in model.setDevice(id) { $0.noBadge = !on } }))
                } footer: {
                    Text("Without details, an alert says only which kind it is, for a screen others can see.")
                }
                let heard = settings.kinds.filter { !$0.choice.off && !$0.choice.phonesOff }
                if !heard.isEmpty {
                    Section("Alerts") {
                        ForEach(heard) { kind in
                            Toggle(isOn: hears(kind, device)) { Text(verbatim: kind.name) }
                        }
                    }
                }
            }
        }
        .formStyle(.grouped)
        .themedCanvas()
        .navigationTitle(Text(verbatim: model.settings?.devices.first { $0.id == id }?.name ?? "Alerts"))
    }

    private func hears(_ kind: AlertKind, _ device: AlertDevice) -> Binding<Bool> {
        Binding(get: { !device.muted.contains(kind.id) }, set: { on in
            model.setDevice(id) { device in
                device.muted.removeAll { $0 == kind.id }
                if !on { device.muted.append(kind.id) }
            }
        })
    }
}

/// An hour of the day, said in the device's own clock.
private struct HourPicker: View {
    let title: LocalizedStringKey
    @Binding var hour: Int
    let except: Int?
    @Environment(\.locale) private var locale

    var body: some View {
        Picker(title, selection: $hour) {
            ForEach(Array(0..<24).filter { $0 != except }, id: \.self) { h in
                Text(verbatim: ClockWords.time(hour: h, minute: 0, locale: locale)).tag(h)
            }
        }
    }
}
