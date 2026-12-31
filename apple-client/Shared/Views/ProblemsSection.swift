import SwiftUI

/// What goes wrong with the app, on its page, in plain words, as the computer's Problems card: each with what puts it
/// right, Copy for Help, and Explain This. Never the log itself.
struct ProblemsSection: View {
    let app: AppStatus
    @Environment(DashboardViewModel.self) private var dashboard
    @State private var model: ProblemsViewModel?
    @State private var explainShown = false

    var body: some View {
        Section {
            if let report = model?.report {
                if report.rows.isEmpty {
                    Label("No Problems Today", systemImage: "checkmark.circle.fill")
                        .foregroundStyle(Theme.success)
                }
                ForEach(report.rows) { row in
                    Label {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(verbatim: row.title)
                            Text(verbatim: row.says).font(.footnote).foregroundStyle(.secondary)
                            if !row.fix.isEmpty {
                                Text("On the computer: \(row.fix)").font(.footnote).foregroundStyle(.secondary)
                            }
                        }
                    } icon: {
                        Image(systemName: "exclamationmark.triangle.fill").foregroundStyle(Theme.warning)
                    }
                    .accessibilityElement(children: .combine)
                }
                if !report.rows.isEmpty, !report.help.isEmpty {
                    Button("Copy for Help", systemImage: "doc.on.doc") { Clipboard.copy(report.help, sensitive: true) }
                }
                Button("Explain This", systemImage: "sparkles") {
                    explainShown = true
                    Task { await model?.explain() }
                }
            } else if let error = model?.error {
                Text(verbatim: error).foregroundStyle(.secondary)
            } else {
                ProgressView()
            }
        } header: {
            Text("Problems")
        }
        .task {
            let model = model ?? dashboard.problems(for: app)
            self.model = model
            await model.load()
        }
        .sheet(isPresented: $explainShown, onDismiss: { model?.closeExplanation() }) {
            if let model { LogExplanationView(model: model) }
        }
    }
}

/// Explain This: what the computer's own model made of the app's last lines
/// (redacted there first, and never shown). The words are the model's, so they're
/// shown as plain text, never Markdown or links.
struct LogExplanationView: View {
    let model: ProblemsViewModel
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Group {
                if model.explaining {
                    ProgressView("Looking…")
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if let error = model.explainError {
                    ContentUnavailableView("Couldn't Explain It", systemImage: "sparkles",
                                           description: Text(verbatim: error))
                } else if let said = model.explanation {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 14) {
                            Text(verbatim: said.text)
                                .textSelection(.enabled)
                                .frame(maxWidth: .infinity, alignment: .leading)
                            Label {
                                Text("From \(said.model) on the computer. Nothing left the homelab; check what matters before acting on it.")
                            } icon: {
                                Image(systemName: "desktopcomputer")
                            }
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                        }
                        .padding()
                    }
                    .privacySensitive()
                }
            }
            .navigationTitle("\(model.app.name) Explained")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                }
                if let said = model.explanation, !model.explaining {
                    ToolbarItem(placement: .primaryAction) {
                        Button {
                            Clipboard.copy(said.text, sensitive: true)
                        } label: {
                            Label("Copy", systemImage: "doc.on.doc")
                        }
                    }
                }
            }
        }
        .presentationDetents([.medium, .large])
        #if os(macOS)
        .frame(minWidth: 480, minHeight: 320)
        #endif
    }
}
