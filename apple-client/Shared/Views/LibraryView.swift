import SwiftUI

/// A place on Library's stack.
enum LibraryPlace: Hashable {
    /// One library's list, opened with words to find when a search leads there.
    case list(LibraryKind, finding: String)
    case item(LibraryKind, LibraryItem)
    case requests
    case request(RequestKey)
}

/// Library, as the computer's front page: the libraries, what came lately, the drive, and what was filed today.
/// To look only, but for Requests; what changes files stays on the computer.
struct LibraryView: View {
    @State private var library: LibraryViewModel
    @State private var requests: RequestsViewModel
    @Environment(AppCoordinator.self) private var coordinator
    @State private var path: [LibraryPlace] = []
    @State private var search = ""
    /// Whether the window is on this screen, to read again as it comes back.
    @Environment(\.scenePhase) private var scenePhase

    init(api: APIClient) {
        _library = State(initialValue: LibraryViewModel(api: api))
        _requests = State(initialValue: RequestsViewModel(api: api))
    }

    private var isSearching: Bool { !search.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    var body: some View {
        NavigationStack(path: $path) {
            List {
                if isSearching {
                    results
                } else if let overview = library.overview {
                    front(overview)
                }
            }
            .overlay { cover }
            .themedCanvas()
            .navigationTitle("Library")
            .searchable(text: $search, prompt: "Find in every library")
            .navigationDestination(for: LibraryPlace.self) { place in
                switch place {
                case .list(let kind, let words):
                    LibraryListPage(model: library.page(of: kind, finding: words), covers: library.covers)
                case .item(let kind, let item):
                    LibraryItemPage(library: library, kind: kind, item: item)
                case .requests:
                    RequestsPage(model: requests)
                case .request(let key):
                    RequestPage(model: requests, key: key)
                }
            }
            .refreshable { await load() }
            .toolbar {
                ToolbarItem(placement: .primaryAction) { DeviceMenu() }
            }
        }
        .task { await load() }
        .task(id: search) { await library.find(search) }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active, library.overview != nil { Task { await load() } }
        }
        #if SCREENSHOTS
        .onChange(of: library.newest.count) {
            guard path.isEmpty else { return }
            switch ScreenshotMode.shot {
            case "library-requests": path = [.requests]
            case "library-movies": path = [.list(.movies, finding: "")]
            case "library-item": path = library.newest.first { $0.new.kind == .tv }.map { [.item(.tv, $0.new.item)] } ?? []
            default: break
            }
        }
        #endif
    }

    /// A computer older than Requests doesn't answer it.
    private var hasRequests: Bool { coordinator.device?.computer?.answers("Requests") == true }

    private func load() async {
        let library = library
        async let front: Void = library.load()
        if hasRequests { await requests.read() }
        await front
    }

    /// Over the empty list: reading, why it couldn't, or nothing found.
    @ViewBuilder
    private var cover: some View {
        if isSearching {
            if let found = library.found, found.isEmpty { ContentUnavailableView.search(text: search) }
        } else if library.overview == nil {
            if let error = library.error {
                ContentUnavailableView {
                    Label("Can’t Read Library", systemImage: "books.vertical")
                } description: {
                    Text(verbatim: error)
                } actions: {
                    Button("Try Again") { Task { await library.load() } }
                }
            } else {
                ProgressView()
            }
        }
    }

    // MARK: The front page

    @ViewBuilder
    private func front(_ overview: LibraryOverview) -> some View {
        // With no Seerr and nothing asked for there is nothing to open.
        if hasRequests, let list = requests.list, list.trouble != .missing || !list.rows.isEmpty {
            Section {
                NavigationLink(value: LibraryPlace.requests) {
                    IconTileLabel(title: "Requests", systemImage: "film.stack", tint: TileColour.blue) {
                        if requests.comingCount > 0 {
                            Text(verbatim: "\(requests.comingCount.formatted()) on the way").font(.subheadline)
                        }
                    }
                }
            }
        }
        if let s = overview.shrinking {
            Section {
                VStack(alignment: .leading, spacing: 6) {
                    Text(verbatim: "Shrinking \(s.name)")
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Theme.ink)
                        .lineLimit(2)
                    ProgressView(value: Double(min(max(s.percent, 0), 100)), total: 100)
                        .tint(Theme.accent)
                    Text(verbatim: LibraryOverview.shrinkingLine(s))
                        .font(.caption)
                        .foregroundStyle(Theme.secondaryInk)
                }
                .padding(.vertical, 2)
                .accessibilityElement(children: .combine)
            }
        }
        Section {
            ForEach(overview.sections) { section in
                if section.away == nil {
                    NavigationLink(value: LibraryPlace.list(section.kind, finding: "")) { LibraryRow(section: section) }
                } else {
                    LibraryRow(section: section)
                }
            }
        }
        if !library.newest.isEmpty {
            Section("New") {
                ScrollView(.horizontal, showsIndicators: false) {
                    LazyHStack(alignment: .top, spacing: 12) {
                        ForEach(library.newest) { new in
                            Button { path.append(.item(new.new.kind, new.new.item)) } label: { NewestCover(cover: new) }
                                .buttonStyle(PressableButtonStyle())
                        }
                    }
                    .padding(.vertical, 4)
                }
                .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0))
                .listRowBackground(Color.clear)
            }
        }
        if let drive = overview.drive {
            Section { DriveCard(drive: drive, parts: overview.parts) }
        }
        if !overview.needs.isEmpty {
            Section("Needs a look") {
                ForEach(overview.needs.prefix(5)) { need in
                    LibraryLine(title: need.name, line: need.why, warns: true)
                }
                if overview.needs.count > 5 { more(overview.needs.count - 5) }
            }
        }
        if !overview.today.isEmpty {
            Section("Filed today") {
                ForEach(overview.today.prefix(5)) { filed in
                    LibraryLine(title: filed.title, line: filed.kind?.title ?? "", warns: false)
                }
                if overview.today.count > 5 { more(overview.today.count - 5) }
            }
        }
    }

    private func more(_ n: Int) -> some View {
        Text(verbatim: "And \(n) more")
            .font(.subheadline)
            .foregroundStyle(Theme.secondaryInk)
    }

    // MARK: What a search found

    @ViewBuilder
    private var results: some View {
        ForEach(library.found ?? []) { found in
            Section {
                ForEach(found.items) { item in
                    NavigationLink(value: LibraryPlace.item(found.kind, item)) {
                        LibraryItemRow(item: item, kind: found.kind, covers: library.covers)
                    }
                }
                if found.total > found.items.count {
                    NavigationLink(value: LibraryPlace.list(found.kind, finding: search)) {
                        Text(verbatim: "Show all \(found.total.formatted())")
                            .foregroundStyle(Theme.accent)
                    }
                }
            } header: {
                Text(verbatim: found.kind.title)
            }
        }
    }
}

/// A library's row: its icon, its name, and its size, or why it isn't there.
private struct LibraryRow: View {
    let section: LibraryOverview.Section

    var body: some View {
        IconTileLabel(title: section.kind.title, systemImage: section.kind.systemImage, tint: section.kind.tint) {
            if let away = section.away {
                Text(verbatim: away.rawValue)
                    .font(.subheadline)
                    .foregroundStyle(away == .notSetUp ? Theme.secondaryInk : Theme.warning)
            } else {
                Text(verbatim: LibraryWords.size(Double(section.size)))
                    .font(.subheadline)
                    .monospacedDigit()
            }
        }
        .accessibilityElement(children: .combine)
    }
}

private struct LibraryLine: View {
    let title: String
    let line: String
    let warns: Bool

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(verbatim: title)
                .font(.subheadline)
                .foregroundStyle(Theme.ink)
                .lineLimit(2)
            if !line.isEmpty {
                Text(verbatim: line)
                    .font(.caption)
                    .foregroundStyle(warns ? Theme.warning : Theme.secondaryInk)
            }
        }
        .accessibilityElement(children: .combine)
    }
}

/// The drive the libraries are on: one bar split by library, as the computer's.
private struct DriveCard: View {
    let drive: LibraryOverview.Drive
    let parts: [LibraryOverview.Part]

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .firstTextBaseline) {
                    name
                    Spacer(minLength: 8)
                    used
                }
                VStack(alignment: .leading, spacing: 2) {
                    name
                    used
                }
            }
            GeometryReader { geo in
                HStack(spacing: 0) {
                    ForEach(parts) { part in
                        Rectangle()
                            .fill(Self.colour(part.kind))
                            .frame(width: max(2, geo.size.width * part.bytes / drive.total))
                    }
                    Spacer(minLength: 0)
                }
                .background(Theme.secondaryInk.opacity(0.15))
                .clipShape(Capsule())
            }
            .frame(height: 12)
            .accessibilityElement()
            .accessibilityLabel(Text(verbatim: "\(LibraryWords.size(drive.free)) free"))
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 140), spacing: 16)], alignment: .leading, spacing: 6) {
                ForEach(parts) { part in
                    HStack(spacing: 6) {
                        Circle().fill(Self.colour(part.kind)).frame(width: 8, height: 8)
                        Text(verbatim: part.title).foregroundStyle(Theme.ink)
                        Spacer(minLength: 4)
                        Text(verbatim: LibraryWords.size(part.bytes))
                            .foregroundStyle(Theme.secondaryInk)
                            .monospacedDigit()
                    }
                    .font(.caption)
                    .lineLimit(1)
                    .accessibilityElement(children: .combine)
                }
            }
        }
        .padding(.vertical, 4)
    }

    private var name: some View {
        Text(verbatim: drive.name.isEmpty ? "Drive" : drive.name)
            .font(.headline)
            .foregroundStyle(Theme.ink)
    }

    private var used: some View {
        Text(verbatim: "\(LibraryWords.size(drive.total - drive.free)) of \(LibraryWords.size(drive.total)) used")
            .font(.subheadline)
            .foregroundStyle(Theme.secondaryInk)
    }

    private static func colour(_ kind: LibraryKind?) -> Color {
        kind.flatMap { Design.category($0.hue)?.base } ?? TileColour.grey
    }
}

/// Something new: its cover, as tall as the others, over its title.
private struct NewestCover: View {
    let cover: LibraryViewModel.Cover

    var body: some View {
        let kind = cover.new.kind
        let width: CGFloat = kind.squareCovers ? 120 : 84
        VStack(alignment: .leading, spacing: 6) {
            LibraryCover(image: cover.image, kind: kind, width: width, height: 120)
            Text(verbatim: cover.new.item.title)
                .font(.caption)
                .foregroundStyle(Theme.ink)
                .lineLimit(2, reservesSpace: true)
                .multilineTextAlignment(.leading)
        }
        .frame(width: width)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(verbatim: "\(cover.new.item.title), \(kind.title)"))
    }
}

/// A cover, or its library's icon where it has none.
struct LibraryCover: View {
    let image: DecodedIcon?
    let kind: LibraryKind
    let width: CGFloat
    let height: CGFloat

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: min(8, height * 0.12), style: .continuous)
        Group {
            if let image {
                Image(decorative: image.image, scale: 1)
                    .resizable()
                    .interpolation(.high)
                    .aspectRatio(contentMode: .fill)
            } else {
                Image(systemName: kind.systemImage)
                    .font(.system(size: min(width, height) * 0.4))
                    .foregroundStyle(Theme.secondaryInk)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .background(Design.plainCircle)
            }
        }
        .frame(width: width, height: height)
        .clipShape(shape)
        .overlay(shape.strokeBorder(Theme.separator, lineWidth: 0.5))
        .accessibilityHidden(true)
    }
}

/// An item in a list: its cover, its title over its artist or year, and its size.
struct LibraryItemRow: View {
    let item: LibraryItem
    let kind: LibraryKind
    let covers: LibraryCovers
    @Environment(\.dynamicTypeSize) private var typeSize

    var body: some View {
        HStack(spacing: 12) {
            LibraryCover(image: covers.cover(item, in: kind), kind: kind, width: kind.squareCovers ? 48 : 34, height: 48)
            VStack(alignment: .leading, spacing: 2) {
                Text(verbatim: item.title)
                    .foregroundStyle(Theme.ink)
                    .lineLimit(typeSize.isAccessibilitySize ? 4 : 2)
                if !item.line.isEmpty {
                    Text(verbatim: item.line)
                        .font(.subheadline)
                        .foregroundStyle(Theme.secondaryInk)
                        .lineLimit(1)
                }
                if item.unreadable {
                    Text("Won’t open")
                        .font(.caption)
                        .foregroundStyle(Theme.warning)
                }
                if typeSize.isAccessibilitySize { figure }
            }
            Spacer(minLength: 8)
            if !typeSize.isAccessibilitySize { figure }
        }
        .accessibilityElement(children: .combine)
        .onAppear { covers.want(item, in: kind) }
    }

    @ViewBuilder
    private var figure: some View {
        if item.size > 0 {
            Text(verbatim: LibraryWords.size(Double(item.size)))
                .font(.caption)
                .foregroundStyle(Theme.secondaryInk)
                .monospacedDigit()
        }
    }
}

/// One library's list: found, sorted and narrowed, more read as it's scrolled.
struct LibraryListPage: View {
    @State private var model: LibraryListModel
    let covers: LibraryCovers

    init(model: LibraryListModel, covers: LibraryCovers) {
        _model = State(initialValue: model)
        self.covers = covers
    }

    var body: some View {
        List {
            if !model.items.isEmpty {
                Section {
                    ForEach(model.items) { item in
                        NavigationLink(value: LibraryPlace.item(model.kind, item)) {
                            LibraryItemRow(item: item, kind: model.kind, covers: covers)
                        }
                        .onAppear {
                            if item.id == model.items.last?.id { Task { await model.loadMore() } }
                        }
                    }
                } header: {
                    Text(verbatim: LibraryWords.count(model.total, model.kind.unit.one, model.kind.unit.many))
                        .textCase(nil)
                } footer: {
                    if model.isLoadingMore { ProgressView().frame(maxWidth: .infinity) }
                }
            }
        }
        .overlay { cover }
        .themedCanvas()
        .navigationTitle(model.kind.title)
        .searchable(text: $model.ask.query, prompt: "Find")
        .toolbar { ToolbarItem(placement: .primaryAction) { menu } }
        .task(id: model.ask) { await model.loadIfAsked() }
        .refreshable { await model.load() }
    }

    private var narrowed: Bool { !model.ask.only.isEmpty }

    @ViewBuilder
    private var cover: some View {
        if !model.hasLoaded {
            ProgressView()
        } else if let error = model.error, model.items.isEmpty {
            ContentUnavailableView {
                Label("Can’t Read \(model.kind.title)", systemImage: model.kind.systemImage)
            } description: {
                Text(verbatim: error)
            } actions: {
                Button("Try Again") { Task { await model.load() } }
            }
        } else if model.items.isEmpty {
            if !model.ask.query.isEmpty {
                ContentUnavailableView.search(text: model.ask.query)
            } else {
                ContentUnavailableView {
                    Label {
                        Text(verbatim: narrowed ? "Nothing Here" : "No \(model.kind.title) Yet")
                    } icon: {
                        Image(systemName: model.kind.systemImage)
                    }
                }
            }
        }
    }

    /// Sort, then what narrows it: a genre, a picture's quality, what's missing.
    private var menu: some View {
        Menu {
            Picker("Sort By", selection: $model.ask.sort) {
                ForEach(model.kind.sorts) { Text(verbatim: $0.title).tag($0) }
            }
            if !model.genres.isEmpty {
                Picker("Genre", selection: $model.ask.genre) {
                    Text("All Genres").tag(String?.none)
                    ForEach(model.genres, id: \.only) { genre in
                        Text(verbatim: "\(genre.title) (\(genre.count.formatted()))").tag(String?.some(genre.only))
                    }
                }
                .pickerStyle(.menu)
            }
            if !model.filters.isEmpty {
                Picker("Show", selection: $model.ask.filter) {
                    Text(verbatim: "All \(model.kind.title)").tag(String?.none)
                    ForEach(model.filters, id: \.only) { filter in
                        Text(verbatim: "\(filter.title) (\(filter.count.formatted()))").tag(String?.some(filter.only))
                    }
                }
                .pickerStyle(.menu)
            }
        } label: {
            Label("Sort and Filter", systemImage: narrowed ? "line.3.horizontal.decrease.circle.fill" : "line.3.horizontal.decrease.circle")
        }
    }
}

/// One film, album or book: its cover, what it is, what's missing, its files, and the app that plays or reads it.
struct LibraryItemPage: View {
    let library: LibraryViewModel
    let kind: LibraryKind
    let item: LibraryItem
    @Environment(DashboardViewModel.self) private var dashboard
    @Environment(\.openURL) private var openURL
    @State private var detail: LibraryItemDetail?
    @State private var cover: DecodedIcon?
    @State private var error: String?
    @State private var showsAll = false

    private static let few = 8

    var body: some View {
        List {
            Section {
                VStack(spacing: 12) {
                    LibraryCover(image: cover, kind: kind, width: kind.squareCovers ? 190 : 133, height: 190)
                    VStack(spacing: 4) {
                        Text(verbatim: item.title)
                            .font(.title2.weight(.bold))
                            .foregroundStyle(Theme.ink)
                        if !item.line.isEmpty {
                            Text(verbatim: item.line)
                                .font(.subheadline)
                                .foregroundStyle(Theme.secondaryInk)
                        }
                        if let facts = detail?.facts(for: item, in: kind), !facts.isEmpty {
                            Text(verbatim: facts)
                                .font(.footnote)
                                .foregroundStyle(Theme.secondaryInk)
                        }
                    }
                    .multilineTextAlignment(.center)
                    if let app = opener {
                        Button { openURL(app.url) } label: {
                            Label("Open \(app.name)", systemImage: "arrow.up.right.square")
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(Theme.accentFill)
                    }
                }
                .frame(maxWidth: .infinity)
                .listRowBackground(Color.clear)
            }
            if let error {
                Section { Text(verbatim: error).foregroundStyle(Theme.danger) }
            }
            if let detail {
                if detail.unreadable {
                    Section {
                        Label(detail.files.count > 1 ? "A video here won’t open" : "This video won’t open", systemImage: "exclamationmark.triangle")
                            .foregroundStyle(Theme.warning)
                    }
                }
                if !detail.missing.isEmpty {
                    Section("Missing episodes") {
                        ForEach(detail.missing, id: \.season) { gap in
                            LabeledContent(gap.title) {
                                Text(verbatim: gap.words).foregroundStyle(Theme.warning)
                            }
                        }
                    }
                }
                if detail.files.count > 1 { files(detail) }
            }
        }
        .themedCanvas()
        .navigationTitle(kind.title)
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            let got = try await library.item(item, in: kind)
            detail = got.detail
            cover = got.cover
            error = nil
        } catch {
            guard !Task.isCancelled else { return }
            self.error = APIError.from(error).errorDescription
        }
    }

    /// The app that opens this library, running and with an address a phone can use.
    private var opener: (name: String, url: URL)? {
        for id in kind.openedBy {
            guard let app = dashboard.app(id: id), app.isRunning, let url = app.address.flatMap({ AppDetailView.httpsURL($0) }) else { continue }
            return (app.name, url)
        }
        return nil
    }

    @ViewBuilder
    private func files(_ detail: LibraryItemDetail) -> some View {
        let shown = showsAll ? detail.files : Array(detail.files.prefix(Self.few))
        Section {
            ForEach(shown, id: \.name) { file in
                VStack(alignment: .leading, spacing: 1) {
                    HStack(alignment: .firstTextBaseline) {
                        Text(verbatim: file.title).foregroundStyle(Theme.ink)
                        Spacer(minLength: 8)
                        Text(verbatim: LibraryWords.size(Double(file.size)))
                            .foregroundStyle(Theme.secondaryInk)
                            .monospacedDigit()
                    }
                    .font(.subheadline)
                    if !file.folder.isEmpty {
                        Text(verbatim: file.folder)
                            .font(.caption)
                            .foregroundStyle(Theme.secondaryInk)
                    }
                }
                .accessibilityElement(children: .combine)
            }
            if !showsAll, detail.files.count > Self.few {
                Button("Show All \(detail.files.count.formatted())") { showsAll = true }
            }
            if showsAll, detail.more > 0 {
                Text(verbatim: "And \(LibraryWords.count(detail.more, "more file"))")
                    .foregroundStyle(Theme.secondaryInk)
            }
        } header: {
            Text("Files")
        }
    }
}

private extension LibraryKind {
    /// Its row's tile, a colour white reads on.
    var tint: Color {
        switch self {
        case .music: TileColour.red
        case .movies: TileColour.orange
        case .tv: TileColour.indigo
        case .books: TileColour.teal
        case .audiobooks: TileColour.green
        case .comics: TileColour.purple
        case .games: TileColour.blue
        case .podcasts: TileColour.grey
        }
    }
}
