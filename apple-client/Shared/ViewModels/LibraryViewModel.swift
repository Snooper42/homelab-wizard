import Foundation
import Observation

/// Library's front page: what the libraries are, what came lately, and what a search finds in all of them.
/// Read only: nothing here changes a file on the computer.
@MainActor
@Observable
final class LibraryViewModel {
    /// Something new, its cover decoded.
    struct Cover: Identifiable, Sendable {
        let new: LibraryNew
        let image: DecodedIcon?
        var id: String { new.id }
    }

    /// What a search found in one library.
    struct Found: Identifiable, Sendable {
        let kind: LibraryKind
        let items: [LibraryItem]
        let total: Int
        var id: String { kind.rawValue }
    }

    private(set) var overview: LibraryOverview?
    private(set) var error: String?
    private(set) var isLoading = false
    private(set) var newest: [Cover] = []
    /// Nil until a search has answered.
    private(set) var found: [Found]?
    let covers: LibraryCovers

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private var generation = 0

    /// How many of each library a search shows, and how long a cover's side is as the computer sends it.
    static let foundInEach = 4
    static let newestPixels = 240

    init(api: APIClient) {
        self.api = api
        covers = LibraryCovers(api: api)
    }

    func load() async {
        generation += 1
        let mine = generation
        isLoading = true
        defer { if mine == generation { isLoading = false } }
        do {
            let read = try await api.call("TidyUp", as: LibraryOverview.self)
            guard mine == generation else { return }
            overview = read
            error = nil
        } catch {
            guard mine == generation, !Task.isCancelled else { return }
            self.error = APIError.from(error).errorDescription
            return
        }
        // What came lately is only shown: one that doesn't read leaves the row as it was.
        guard let list = try? await api.call("TidyNewest", as: LibraryNewest.self) else { return }
        var covers: [Cover] = []
        for new in list.items {
            covers.append(Cover(new: new, image: await IconDecoder.cover(fromDataURL: new.art, maxPixels: Self.newestPixels)))
        }
        if mine == generation { newest = covers }
    }

    /// Looks for `query` in every library that's there. Cancelled as the next letter is typed.
    func find(_ query: String) async {
        let words = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !words.isEmpty, let overview else {
            found = nil
            return
        }
        try? await Task.sleep(for: .milliseconds(300))
        guard !Task.isCancelled else { return }
        let kinds = overview.sections.filter { $0.away == nil }.map(\.kind)
        let api = self.api, limit = Self.foundInEach
        let all = await withTaskGroup(of: Found?.self) { group in
            for kind in kinds {
                group.addTask {
                    guard let page = try? await api.libraryPage(kind, query: words, sort: .title, limit: limit),
                          !page.items.isEmpty else { return nil }
                    return Found(kind: kind, items: page.items, total: page.total)
                }
            }
            var out: [Found] = []
            for await one in group { if let one { out.append(one) } }
            return out
        }
        guard !Task.isCancelled else { return }
        found = kinds.compactMap { kind in all.first { $0.kind == kind } }
    }

    func page(of kind: LibraryKind, finding query: String = "") -> LibraryListModel {
        LibraryListModel(kind: kind, query: query, api: api)
    }

    func item(_ item: LibraryItem, in kind: LibraryKind) async throws -> (detail: LibraryItemDetail, cover: DecodedIcon?) {
        let detail = try await api.call("TidyItem", [.string(kind.rawValue), .string(item.id)], as: LibraryItemDetail.self)
        return (detail, await IconDecoder.cover(fromDataURL: detail.art, maxPixels: 480))
    }
}

/// One library's list: found, sorted and narrowed by the computer, a page at a time as it's scrolled.
@MainActor
@Observable
final class LibraryListModel {
    /// What the list is asked for; another asks again from the top.
    struct Ask: Equatable, Sendable {
        var query = ""
        var sort = LibrarySort.newest
        /// "genre:Drama", or nil for every genre.
        var genre: String?
        /// "quality:4K" and the like, or nil for all.
        var filter: String?

        /// Both at once with a "|" between, as `TidyItems` takes them.
        var only: String { [genre, filter].compactMap { $0 }.joined(separator: "|") }
    }

    let kind: LibraryKind
    var ask: Ask
    private(set) var items: [LibraryItem] = []
    private(set) var total = 0
    private(set) var genres: [LibraryPage.Genre] = []
    private(set) var filters: [LibraryPage.Filter] = []
    private(set) var error: String?
    private(set) var hasLoaded = false
    private(set) var isLoadingMore = false

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private var generation = 0
    /// What the items here answer.
    @ObservationIgnored private var answered: Ask?

    static let pageSize = 60

    init(kind: LibraryKind, query: String = "", api: APIClient) {
        self.kind = kind
        self.api = api
        ask = Ask(query: query)
    }

    /// The first page, unless it's what the list shows already: back from an item, it stays where it was scrolled to.
    func loadIfAsked() async {
        if answered != ask { await load() }
    }

    /// The first page of what's asked for now.
    func load() async {
        generation += 1
        let mine = generation
        // A letter at a time: wait for the typing to pause.
        if hasLoaded, !ask.query.isEmpty { try? await Task.sleep(for: .milliseconds(300)) }
        guard mine == generation, !Task.isCancelled else { return }
        let asking = ask
        do {
            let page = try await api.libraryPage(kind, query: asking.query, sort: asking.sort, only: asking.only, limit: Self.pageSize)
            guard mine == generation else { return }
            answered = asking
            items = page.items
            total = page.total
            genres = page.genres
            filters = page.filters
            error = nil
        } catch {
            guard mine == generation, !Task.isCancelled else { return }
            self.error = APIError.from(error).errorDescription
            answered = nil
        }
        hasLoaded = true
    }

    /// The next page, once the last row shows.
    func loadMore() async {
        guard hasLoaded, !isLoadingMore, items.count < total else { return }
        let mine = generation
        isLoadingMore = true
        defer { isLoadingMore = false }
        guard let page = try? await api.libraryPage(kind, query: ask.query, sort: ask.sort, only: ask.only,
                                                    offset: items.count, limit: Self.pageSize),
              mine == generation else { return }
        // One that moved up as something new came is there already.
        let had = Set(items.map(\.id))
        items += page.items.filter { !had.contains($0.id) }
        // Nothing more came: it ends here, whatever was counted before.
        total = page.items.isEmpty ? items.count : page.total
    }
}

/// The lists' covers (`TidyItemCovers`): those asked for within a moment of each other go in one call, and the
/// last thousand are kept, in memory only, so scrolling back asks for nothing.
@MainActor
@Observable
final class LibraryCovers {
    private enum Entry {
        case loading
        case missing
        case cover(DecodedIcon)
    }

    private var entries: [String: Entry] = [:]

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private var waiting: [LibraryKind: [String]] = [:]
    @ObservationIgnored private var order: [String] = []
    @ObservationIgnored private var soon: Task<Void, Never>?

    static let maxKept = 1000
    static let perCall = 40
    static let pixels = 96

    init(api: APIClient) { self.api = api }

    private static func key(_ kind: LibraryKind, _ id: String) -> String { kind.rawValue + "/" + id }

    func cover(_ item: LibraryItem, in kind: LibraryKind) -> DecodedIcon? {
        if case .cover(let icon)? = entries[Self.key(kind, item.id)] { return icon }
        return nil
    }

    /// A row showed: its cover, unless it was asked for.
    func want(_ item: LibraryItem, in kind: LibraryKind) {
        let key = Self.key(kind, item.id)
        guard item.hasCover, entries[key] == nil else { return }
        entries[key] = .loading
        order.append(key)
        waiting[kind, default: []].append(item.id)
        guard soon == nil else { return }
        soon = Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(60))
            await self?.askWaiting()
        }
    }

    private func askWaiting() async {
        soon = nil
        let asked = waiting
        waiting = [:]
        for (kind, ids) in asked {
            for start in stride(from: 0, to: ids.count, by: Self.perCall) {
                let some = Array(ids[start..<min(start + Self.perCall, ids.count)])
                let got = try? await api.call("TidyItemCovers", [.string(kind.rawValue), .array(some.map(JSONValue.string))],
                                              as: [String: String].self)
                for id in some {
                    guard let got else {
                        // The call failed: asked again when the row next shows.
                        entries[Self.key(kind, id)] = nil
                        continue
                    }
                    let image = await IconDecoder.cover(fromDataURL: got[id] ?? "", maxPixels: Self.pixels)
                    entries[Self.key(kind, id)] = image.map(Entry.cover) ?? .missing
                }
            }
        }
        forgetOldest()
    }

    private func forgetOldest() {
        guard order.count > Self.maxKept else { return }
        let old = order.prefix(order.count - Self.maxKept)
        for key in old { entries[key] = nil }
        order.removeFirst(old.count)
    }
}

extension APIClient {
    /// A page of a library's items: those with `query` in their title or line, narrowed to `only`.
    func libraryPage(_ kind: LibraryKind, query: String = "", sort: LibrarySort, only: String = "", offset: Int = 0, limit: Int) async throws -> LibraryPage {
        try await call("TidyItems", [.string(kind.rawValue), .string(query), .string(sort.sent), .number(Double(offset)),
                                     .number(Double(limit)), .string(only)], as: LibraryPage.self)
    }
}
