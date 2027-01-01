import SwiftUI

/// Requests, as the computer's page: ask for a film or a show, and see where everything asked for stands.
struct RequestsPage: View {
    let model: RequestsViewModel
    @State private var search = ""
    @State private var shownWhole: Set<RequestList.Part> = []
    @Environment(AppCoordinator.self) private var coordinator

    private var words: String { search.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var isSearching: Bool { !words.isEmpty }

    var body: some View {
        List {
            if let trouble = model.list?.trouble {
                Section {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: trouble.title).font(.headline).foregroundStyle(Theme.ink)
                        Text(verbatim: trouble.help).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
            if isSearching { found } else { asked }
        }
        .overlay { cover }
        .themedCanvas()
        .navigationTitle("Requests")
        #if os(iOS)
        .searchable(text: $search, placement: .navigationBarDrawer(displayMode: .always), prompt: "Search films and shows")
        #else
        .searchable(text: $search, prompt: "Search films and shows")
        #endif
        .autocorrectionDisabled()
        .followsRequests(model)
        .task(id: words) { await model.find(words) }
        .refreshable { await model.read() }
    }

    /// Over the empty list: reading, why it couldn't, or nothing there.
    @ViewBuilder
    private var cover: some View {
        if isSearching {
            if model.hits.isEmpty {
                if model.foundFor != words {
                    ProgressView()
                } else if let error = model.findError {
                    ContentUnavailableView("Can’t Search", systemImage: "magnifyingglass", description: Text(verbatim: error))
                } else {
                    ContentUnavailableView.search(text: words)
                }
            }
        } else if let list = model.list {
            if list.rows.isEmpty, list.trouble == nil {
                ContentUnavailableView("Nothing Requested Yet", systemImage: "film.stack", description: Text("Search for a film or a show to ask for it."))
            }
        } else if let error = model.error {
            ContentUnavailableView {
                Label("Can’t Read Requests", systemImage: "film.stack")
            } description: {
                Text(verbatim: error)
            } actions: {
                Button("Try Again") { Task { await model.read() } }
            }
        } else {
            ProgressView()
        }
    }

    @ViewBuilder
    private var asked: some View {
        ForEach(RequestList.Part.allCases) { part in
            let rows = model.list?.rows(in: part) ?? []
            if !rows.isEmpty {
                Section {
                    ForEach(shownWhole.contains(part) ? rows : Array(rows.prefix(part.first))) { row in
                        NavigationLink(value: LibraryPlace.request(row.key)) {
                            RequestRowView(row: row, posters: model.posters, failure: model.failures[row.key])
                        }
                            .swipeActions {
                                if row.canRemove, coordinator.device?.canChange == true {
                                    Button("Remove", role: .destructive) { Task { await model.remove(row.key) } }
                                }
                            }
                    }
                    if rows.count > part.first, !shownWhole.contains(part) {
                        Button("Show All \(rows.count.formatted())") { shownWhole.insert(part) }
                    }
                } header: {
                    Text(verbatim: part.rawValue)
                }
            }
        }
    }

    @ViewBuilder
    private var found: some View {
        if !model.hits.isEmpty {
            Section {
                ForEach(model.hits) { hit in RequestHitRow(hit: hit, model: model) }
            }
        }
    }
}

private extension View {
    /// Keeps the list in step while this page is on the screen and the app is in front, and reads at once as it comes back.
    func followsRequests(_ model: RequestsViewModel) -> some View { modifier(FollowsRequests(model: model)) }
}

private struct FollowsRequests: ViewModifier {
    let model: RequestsViewModel
    @Environment(\.scenePhase) private var scenePhase

    func body(content: Content) -> some View {
        content.task(id: scenePhase == .background) {
            if scenePhase != .background { await model.follow() }
        }
    }
}

/// A small poster, asked for as its row shows.
private struct RequestPoster: View {
    let name: String
    let kind: LibraryKind
    let posters: RequestPosters
    var width: CGFloat = 34
    var height: CGFloat = 50

    var body: some View {
        LibraryCover(image: posters.image(name), kind: kind, width: width, height: height)
            .task(id: name) { await posters.want(name) }
    }
}

/// What it's called; while the computer looks that up, a grey bar as high as the name.
private struct RequestName: View {
    let row: RequestRow

    var body: some View {
        if let name = row.name {
            Text(verbatim: name)
        } else {
            Text(verbatim: "A name to come").redacted(reason: .placeholder).accessibilityLabel(Text("Loading"))
        }
    }
}

/// One asked for: its poster, its name, and where it stands.
private struct RequestRowView: View {
    let row: RequestRow
    let posters: RequestPosters
    /// Why its last change wasn't taken.
    let failure: String?
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        HStack(spacing: 12) {
            RequestPoster(name: row.poster, kind: row.key.kind, posters: posters)
            VStack(alignment: .leading, spacing: 2) {
                RequestName(row: row)
                    .foregroundStyle(Theme.ink)
                    .lineLimit(typeSize.isAccessibilitySize ? 4 : 2)
                let line = RequestWords.line(row)
                if !line.isEmpty {
                    Text(verbatim: line).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                } else if row.name == nil {
                    Text(verbatim: "1999").font(.subheadline).redacted(reason: .placeholder).accessibilityHidden(true)
                }
                if let failure {
                    Text(verbatim: failure).font(.footnote).foregroundStyle(Theme.warning)
                }
                if typeSize.isAccessibilitySize { end }
            }
            Spacer(minLength: 8)
            if !typeSize.isAccessibilitySize { end }
        }
        .accessibilityElement(children: .combine)
    }

    private var end: some View {
        Text(verbatim: RequestWords().end(row))
            .font(.subheadline)
            .foregroundStyle(Theme.secondaryInk)
            .monospacedDigit()
    }
}

/// One found: Request, or where it is already.
private struct RequestHitRow: View {
    let hit: RequestHit
    let model: RequestsViewModel
    @Environment(AppCoordinator.self) private var coordinator

    var body: some View {
        let row = model.row(hit.key)
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 12) {
                RequestPoster(name: hit.poster, kind: hit.key.kind, posters: model.posters)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: hit.title).foregroundStyle(Theme.ink).lineLimit(3)
                    Text(verbatim: hit.line).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                }
                .accessibilityElement(children: .combine)
                Spacer(minLength: 8)
                offer(row)
            }
            if let why = why(row) {
                Text(verbatim: why).font(.footnote).foregroundStyle(Theme.warning)
            }
        }
    }

    @ViewBuilder
    private func offer(_ row: RequestRow?) -> some View {
        switch hit.offer(row) {
        case .request: button("Request")
        case .requestRest: button("Request the Rest")
        case .said(let words):
            VStack(alignment: .trailing, spacing: 4) {
                Text(verbatim: words).font(.subheadline).foregroundStyle(Theme.secondaryInk)
                if model.mine.contains(hit.key), let row, row.state.isOpen, row.canRemove {
                    Button("Undo") { Task { await model.remove(hit.key) } }
                        .buttonStyle(.borderless)
                        .disabled(model.busy.contains(hit.key))
                        .accessibilityLabel(Text(verbatim: "Undo \(hit.title)"))
                }
            }
        }
    }

    @ViewBuilder
    private func button(_ title: String) -> some View {
        // A phone that only looks sees what is found, and asks for nothing.
        if coordinator.device?.canChange == true {
            Button { Task { await model.ask(hit) } } label: {
                if model.busy.contains(hit.key) { ProgressView().controlSize(.small) } else { Text(verbatim: title) }
            }
            .buttonStyle(.bordered)
            .disabled(model.busy.contains(hit.key))
            .accessibilityLabel(Text(verbatim: "\(title) \(hit.line), \(hit.title)"))
        }
    }

    /// Why it wasn't taken, by the computer or by Seerr.
    private func why(_ row: RequestRow?) -> String? {
        if let failure = model.failures[hit.key] { return failure }
        guard let row, row.state == .refused || row.state == .nothing else { return nil }
        return RequestWords().steps(row).last
    }
}

/// One request: what happened so far, and what can be done about it.
struct RequestPage: View {
    let model: RequestsViewModel
    let key: RequestKey
    @Environment(AppCoordinator.self) private var coordinator
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        List {
            if let row = model.row(key) {
                Section {
                    HStack(alignment: .top, spacing: 16) {
                        RequestPoster(name: row.poster, kind: key.kind, posters: model.posters, width: 80, height: 120)
                        VStack(alignment: .leading, spacing: 4) {
                            RequestName(row: row).font(.title3.weight(.semibold)).foregroundStyle(Theme.ink)
                            if row.year > 0 { Text(verbatim: String(row.year)).foregroundStyle(Theme.secondaryInk) }
                            Text(verbatim: RequestWords().end(row)).font(.subheadline.weight(.medium)).foregroundStyle(Theme.ink)
                            let why = RequestWords.why(row)
                            if !why.isEmpty { Text(verbatim: why).font(.subheadline).foregroundStyle(Theme.secondaryInk) }
                        }
                    }
                    .padding(.vertical, 4)
                    .accessibilityElement(children: .combine)
                    if row.state == .coming, row.percent > 0 {
                        ProgressView(value: Double(min(row.percent, 100)), total: 100).tint(Theme.accent)
                    }
                }
                let steps = RequestWords().steps(row)
                if !steps.isEmpty {
                    Section("So far") {
                        ForEach(steps, id: \.self) { Text(verbatim: $0).foregroundStyle(Theme.ink) }
                    }
                }
                if coordinator.device?.canChange == true, row.canLook || row.canRemove {
                    Section {
                        if row.canLook {
                            Button("Look Now") { Task { await model.look(key) } }.disabled(row.look || model.busy.contains(key))
                        }
                        if row.canRemove {
                            Button("Remove Request", role: .destructive) { Task { await model.remove(key) } }.disabled(model.busy.contains(key))
                        }
                    } footer: {
                        if let failure = model.failures[key] { Text(verbatim: failure).foregroundStyle(Theme.warning) }
                    }
                }
            }
        }
        .themedCanvas()
        .navigationTitle(key.kind == .tv ? "Show" : "Film")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .followsRequests(model)
        // Removed, here or on another device: its page goes with it.
        .onChange(of: model.row(key) == nil) { _, gone in if gone { dismiss() } }
    }
}
