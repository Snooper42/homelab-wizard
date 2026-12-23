import SwiftUI

/// Pairing with the computer: its https address and the 8-character code
/// from `homelab phone pair`. A pasted pairing link fills in both.
struct PairingView: View {
    @State private var model: PairingViewModel
    @FocusState private var focus: Field?
    @State private var scanning = false
    @State private var cameraRefused = false
    private let notice: String?
    private let lookAround: @MainActor () -> Void

    private enum Field: Hashable { case server, code, name }

    init(api: APIClient, notice: String?, lookAround: @escaping @MainActor () -> Void, onPaired: @escaping @MainActor (DeviceInfo) -> Void) {
        _model = State(initialValue: PairingViewModel(api: api, onPaired: onPaired))
        self.notice = notice
        self.lookAround = lookAround
    }

    var body: some View {
        NavigationStack {
            Form {
                header

                if let notice {
                    Section {
                        Label(notice, systemImage: "exclamationmark.shield")
                            .foregroundStyle(Theme.warning)
                    }
                }

                serverSection
                codeSection
                nameSection
                submitSection
                Section {
                    Button("Look Around a Sample First", action: lookAround)
                        .frame(maxWidth: .infinity)
                }
                .listRowBackground(Color.clear)
            }
            .formStyle(.grouped)
            .themedCanvas()
            #if os(macOS)
            .frame(maxWidth: 540)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            #endif
            .navigationTitle("Pair")
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            .scrollDismissesKeyboard(.interactively)
            #endif
        }
        .sensoryFeedback(.success, trigger: model.successCount)
        .sensoryFeedback(.error, trigger: model.failureCount)
        .onAppear { focus = model.serverAddress.isEmpty ? .server : .code }
    }

    // MARK: Sections

    private var header: some View {
        Section {
            VStack(spacing: 14) {
                AppMark(size: 68)
                    .padding(.bottom, 4)
                Text("Pair with Your Homelab")
                    .font(.title2.weight(.bold))
                Text("On the computer: **Settings › Devices › Pair a phone**.")
                    .font(.callout)
                    .foregroundStyle(.secondary)
                    .multilineTextAlignment(.center)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 8)
        }
        .listRowBackground(Color.clear)
    }

    private var serverSection: some View {
        Section {
            #if os(iOS)
            if QRScannerView.isAvailable {
                Button {
                    Task {
                        if await QRScannerView.requestAccess() {
                            scanning = true
                        } else {
                            cameraRefused = true
                        }
                    }
                } label: {
                    Label("Scan the Computer's QR Code", systemImage: "qrcode.viewfinder")
                }
                .alert("The Camera Isn't Allowed", isPresented: $cameraRefused) {
                    Button("OK", role: .cancel) {}
                } message: {
                    Text("To scan, allow the camera in Settings › Homelab. Or type the address and the code instead.")
                }
                .sheet(isPresented: $scanning) {
                    NavigationStack {
                        QRScannerView { text in
                            scanning = false
                            model.scanned(text)
                            focus = nil
                        }
                        .ignoresSafeArea()
                        .navigationTitle("Scan to Pair")
                        .navigationBarTitleDisplayMode(.inline)
                        .toolbar {
                            ToolbarItem(placement: .cancellationAction) {
                                Button("Cancel") { scanning = false }
                            }
                        }
                    }
                }
            }
            #endif
            TextField("Address", text: serverBinding, prompt: Text(verbatim: Self.addressHint))
                #if os(iOS)
                .textContentType(.URL)
                .keyboardType(.URL)
                .textInputAutocapitalization(.never)
                #endif
                .autocorrectionDisabled()
                .focused($focus, equals: .server)
                .submitLabel(.next)
                .onSubmit { focus = .code }
        } header: {
            Text("Computer")
        } footer: {
            Text("Or paste the whole pairing link. It starts with https.")
        }
    }

    private var codeSection: some View {
        Section {
            HStack {
                TextField("Code", text: codeBinding, prompt: Text(verbatim: "ABCD2345"))
                    .font(.system(.title2, design: .monospaced).weight(.semibold))
                    #if os(iOS)
                    .textContentType(.oneTimeCode)
                    .textInputAutocapitalization(.characters)
                    .keyboardType(.asciiCapable)
                    #endif
                    .autocorrectionDisabled()
                    .privacySensitive()
                    .focused($focus, equals: .code)
                    .submitLabel(.go)
                    .onSubmit(submit)
                    .accessibilityLabel("Pairing code")

                if model.isCodeComplete {
                    Image(systemName: "checkmark.circle.fill")
                        .foregroundStyle(Theme.success)
                        .transition(.scale.combined(with: .opacity))
                        .accessibilityLabel("Code complete")
                } else {
                    Text("\(model.code.count)/\(PairingCode.length)")
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                        .accessibilityLabel("\(model.code.count) of \(PairingCode.length) characters")
                }
            }
            .animation(.snappy, value: model.isCodeComplete)
        } header: {
            Text("Pairing Code")
        } footer: {
            Text("Works once, for 10 minutes.")
        }
    }

    private var nameSection: some View {
        Section {
            TextField("Name", text: $model.deviceName)
                .focused($focus, equals: .name)
                .autocorrectionDisabled()
            Toggle("A wall screen or TV", isOn: $model.isWallScreen)
        } header: {
            Text("This Device")
        } footer: {
            Text(model.isWallScreen
                 ? "Looks only, and no Finances. Pair again to change it."
                 : "Its name in the computer's Settings › Devices.")
        }
    }

    private var submitSection: some View {
        Section {
            Button(action: submit) {
                HStack(spacing: 8) {
                    if model.isPairing {
                        ProgressView().controlSize(.small)
                    }
                    Text(model.isPairing ? "Pairing…" : "Pair")
                        .fontWeight(.semibold)
                }
                .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .tint(Theme.accentFill)
            .controlSize(.large)
            .disabled(!model.canSubmit)
            .keyboardShortcut(.defaultAction)
            #if os(iOS)
            .listRowInsets(EdgeInsets())
            .listRowBackground(Color.clear)
            #endif
        } footer: {
            if let error = model.errorMessage {
                Label(error, systemImage: "xmark.octagon.fill")
                    .foregroundStyle(Theme.danger)
                    .padding(.top, 4)
            }
        }
    }

    // MARK: Bindings & actions

    private static let addressHint = "https://homelab.tail0000.ts.net"

    private var serverBinding: Binding<String> {
        Binding(get: { model.serverAddress }, set: { model.setServerAddress($0) })
    }

    private var codeBinding: Binding<String> {
        Binding(get: { model.code }, set: { model.setCode($0) })
    }

    private func submit() {
        guard model.canSubmit else { return }
        focus = nil
        Task { await model.pair() }
    }
}
