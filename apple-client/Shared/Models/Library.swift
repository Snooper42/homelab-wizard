import Foundation

/// Library's sections, in the computer's order (web/src/tidy/words.ts, SECTIONS).
enum LibraryKind: String, CaseIterable, Identifiable, Sendable {
    case music, movies, tv, books, audiobooks, comics, games, podcasts

    var id: String { rawValue }

    var title: String {
        switch self {
        case .music: "Music"
        case .movies: "Movies"
        case .tv: "TV"
        case .books: "Books"
        case .audiobooks: "Audiobooks"
        case .comics: "Comics"
        case .games: "Games"
        case .podcasts: "Podcasts"
        }
    }

    /// One and many, for "352 films".
    var unit: (one: String, many: String) {
        switch self {
        case .music: ("album", "albums")
        case .movies: ("film", "films")
        case .tv: ("show", "shows")
        case .books: ("book", "books")
        case .audiobooks: ("audiobook", "audiobooks")
        case .comics: ("series", "series")
        case .games: ("game", "games")
        case .podcasts: ("podcast", "podcasts")
        }
    }

    var systemImage: String {
        switch self {
        case .music: "music.note"
        case .movies: "film"
        case .tv: "tv"
        case .books: "book.closed"
        case .audiobooks: "headphones"
        case .comics: "text.bubble"
        case .games: "gamecontroller"
        case .podcasts: "mic"
        }
    }

    /// Its colour among the categories' eight, as the computer's drive bar has it (web/src/parts/storage.tsx).
    var hue: Int {
        switch self {
        case .games: 1
        case .movies: 2
        case .audiobooks: 3
        case .books: 4
        case .comics: 5
        case .podcasts: 6
        case .tv: 7
        case .music: 8
        }
    }

    /// Records and podcasts are square; posters and books stand up.
    var squareCovers: Bool { self == .music || self == .audiobooks || self == .podcasts }

    /// The apps that open it, the first running one wins (web/src/screens/tidy.ts, opensWith).
    var openedBy: [String] {
        switch self {
        case .movies, .tv: ["jellyfin", "jellyfin-container"]
        case .music: ["navidrome"]
        case .books: ["calibre-web", "calibre-web-automated"]
        case .audiobooks, .podcasts: ["audiobookshelf"]
        case .comics: ["komga", "kavita"]
        case .games: ["romm"]
        }
    }

    /// How its list can be sorted, the first as it opens.
    var sorts: [LibrarySort] {
        switch self {
        case .music: [.newest, .title, .artist, .year, .size]
        case .movies: [.newest, .title, .year, .size]
        case .books, .audiobooks: [.newest, .title, .author, .size]
        case .tv, .comics, .games, .podcasts: [.newest, .title, .size]
        }
    }
}

/// A library list's order, as `TidyItems` takes it.
enum LibrarySort: String, Identifiable, Sendable {
    case newest = "added"
    case title
    case artist
    /// Books keep their author where an album keeps its artist.
    case author
    case year = "-year"
    case size = "-size"

    var id: String { rawValue }
    var sent: String { self == .author ? "artist" : rawValue }

    var title: String {
        switch self {
        case .newest: "Newest"
        case .title: "Title"
        case .artist: "Artist"
        case .author: "Author"
        case .year: "Year"
        case .size: "Largest"
        }
    }
}

/// Library's front page, from the computer's `TidyUp`. Only what the phone shows is read, and a part that's missing
/// (an older computer) or doesn't read is left out, never a failed read.
struct LibraryOverview: Decodable, Sendable, Equatable {
    /// Why a library's files aren't there, in the computer's words. An unplugged drive is never "Not set up".
    enum Away: String, Sendable {
        case notSetUp = "Not set up"
        case drive = "Drive not plugged in"
        case folder = "Folder missing"
    }

    struct Section: Sendable, Equatable, Identifiable {
        let kind: LibraryKind
        let size: Int64
        /// Nil when its folder is there.
        let away: Away?
        var id: String { kind.rawValue }
    }

    struct Shrinking: Sendable, Equatable {
        let name: String
        let percent: Int
        let doneAt: Date?
        /// How many wait after this one.
        let after: Int
    }

    struct Drive: Decodable, Sendable, Equatable {
        let name: String
        let free: Double
        let total: Double

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            name = c.read("name", or: "")
            free = c.read("free", or: 0)
            total = c.read("total", or: 0)
        }
    }

    /// Something the inbox put in a library today.
    struct Filed: Decodable, Sendable, Equatable, Identifiable {
        let id: String
        let kind: LibraryKind?
        let title: String
        let undone: Bool

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            id = c.read("id", or: "")
            kind = LibraryKind(rawValue: c.read("kind", or: ""))
            title = c.read("title", or: "")
            undone = c.read("undone", or: false)
        }
    }

    /// A download the inbox couldn't place.
    struct Need: Decodable, Sendable, Equatable, Identifiable {
        let path: String
        let name: String
        let why: String
        /// Still downloading or shared, not one to look at.
        let waiting: Bool
        var id: String { path }

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            path = c.read("path", or: "")
            name = c.read("name", or: "")
            why = c.read("why", or: "")
            waiting = c.read("waiting", or: false)
        }
    }

    let sections: [Section]
    let shrinking: Shrinking?
    /// The drive the libraries are on; nil when it's unplugged.
    let drive: Drive?
    let today: [Filed]
    let needs: [Need]

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        let checks: [Check] = c.readList("checks")
        let driveCheck = checks.first { $0.id == "drive" && !$0.ok }
        let root = driveCheck.map { Self.root(of: $0.note) } ?? ""
        let libraries: [Library] = c.readList("libraries")
        var found: [Section] = []
        for kind in LibraryKind.allCases {
            let l: Library? = switch kind {
            case .games: c.read("games")
            case .podcasts: c.read("podcastsFolder")
            default: libraries.first { $0.kind == kind.rawValue }
            }
            guard let l, !l.hidden else { continue }
            found.append(Section(kind: kind, size: l.size, away: l.found ? nil : Self.away(l, unplugged: root)))
        }
        sections = found
        shrinking = libraries.first { $0.found && !$0.hidden && $0.shrinking != nil }?.shrinking
        let disk: Drive? = c.read("drive")
        drive = driveCheck == nil && (disk?.total ?? 0) > 0 ? disk : nil
        let filed: [Filed] = c.readList("today")
        today = filed.filter { !$0.undone && !$0.title.isEmpty }
        let asked: [Need] = c.readList("needs")
        needs = asked.filter { !$0.waiting && !$0.name.isEmpty }
    }

    /// The folder the drive's check couldn't find: "/Volumes/Media isn't there".
    private static func root(of note: String) -> String {
        var path = note
        if let end = path.range(of: " isn't there", options: .backwards), end.upperBound == path.endIndex {
            path = String(path[..<end.lowerBound])
        }
        while let last = path.last, last == "/" || last == "\\" { path.removeLast() }
        return path
    }

    private static func away(_ l: Library, unplugged root: String) -> Away {
        if l.notSetUp { return .notSetUp }
        let on = !root.isEmpty && (l.folder == root || l.folder.hasPrefix(root + "/") || l.folder.hasPrefix(root + "\\"))
        return on ? .drive : .folder
    }

    /// "Shrinking" said as the computer's line does: "40% · about 30 min · 3 after it".
    static func shrinkingLine(_ s: Shrinking, now: Date = .now) -> String {
        var parts = ["\(s.percent)%"]
        if let done = s.doneAt { parts.append(about(done.timeIntervalSince(now))) }
        if s.after > 0 { parts.append("\(s.after) after it") }
        return parts.joined(separator: " · ")
    }

    /// Roughly how long, as a person says it (words.ts, about).
    static func about(_ seconds: Double) -> String {
        if seconds < 90 { return "a minute or so" }
        if seconds < 3600 { return "about \(Int((seconds / 60).rounded())) min" }
        func many(_ n: Int, _ one: String) -> String { "about \(n) \(n == 1 ? one : one + "s")" }
        if seconds < 48 * 3600 { return many(Int((seconds / 3600).rounded()), "hour") }
        return many(Int((seconds / 86_400).rounded()), "day")
    }

    /// The drive's bar: each library's share, then the rest as Other (parts/storage.tsx, segments).
    struct Part: Sendable, Equatable, Identifiable {
        /// Nil for Other.
        let kind: LibraryKind?
        let bytes: Double
        var id: String { kind?.rawValue ?? "other" }
        var title: String { kind?.title ?? "Other" }
    }

    var parts: [Part] {
        guard let drive else { return [] }
        let used = max(0, drive.total - drive.free)
        let taken = sections.filter { $0.away == nil && $0.size > 0 }
        guard used > 0, !taken.isEmpty else { return [] }
        let sum = taken.reduce(0) { $0 + Double($1.size) }
        // A folder measured before files were removed can add up to more than is used.
        let scale = sum > used ? used / sum : 1
        var out = taken.map { Part(kind: $0.kind, bytes: Double($0.size) * scale) }
        let rest = used - sum * scale
        if rest >= drive.total * 0.005 { out.append(Part(kind: nil, bytes: rest)) }
        return out
    }

    private struct Check: Decodable, Sendable {
        let id: String
        let ok: Bool
        let note: String

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            id = c.read("id", or: "")
            ok = c.read("ok", or: true)
            note = c.read("note", or: "")
        }
    }

    private struct Library: Decodable, Sendable {
        let kind: String
        let folder: String
        let found: Bool
        let size: Int64
        let notSetUp: Bool
        let hidden: Bool
        let shrinking: Shrinking?

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            kind = c.read("kind", or: "")
            folder = c.read("folder", or: "")
            found = c.read("found", or: false)
            size = c.read("size", or: 0)
            notSetUp = c.read("notSetUp", or: false)
            hidden = c.read("hidden", or: false)
            let work: Work? = c.read("shrinking")
            shrinking = work.flatMap { work in
                work.on.first.map {
                    Shrinking(name: $0.name, percent: $0.percent, doneAt: $0.doneAt.map(Date.init(timeIntervalSince1970:)),
                              after: max(0, work.left - 1))
                }
            }
        }
    }

    private struct Work: Decodable, Sendable {
        struct On: Decodable, Sendable {
            let name: String
            let percent: Int
            let doneAt: Double?

            init(from decoder: Decoder) throws {
                let c = try decoder.container(keyedBy: AnyKey.self)
                name = c.read("name", or: "")
                percent = c.read("percent", or: 0)
                doneAt = c.read("doneAt")
            }
        }

        let left: Int
        let on: [On]

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            left = c.read("left", or: 0)
            on = c.readList("on")
        }
    }
}

/// An album, film, show, book or game, as a library's list has it.
struct LibraryItem: Decodable, Sendable, Hashable, Identifiable {
    let id: String
    let title: String
    let sub: String
    let hasCover: Bool
    let artist: String
    let year: String
    let tracks: Int
    let size: Int64
    let quality: String
    /// The last scan couldn't open one of its videos.
    let unreadable: Bool

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        id = c.read("id", or: "")
        title = c.read("title", or: "")
        sub = c.read("sub", or: "")
        hasCover = c.read("cover", or: false)
        artist = c.read("artist", or: "")
        year = c.read("year", or: "")
        tracks = c.read("tracks", or: 0)
        size = c.read("size", or: 0)
        quality = c.read("quality", or: "")
        unreadable = c.read("unreadable", or: false)
    }

    /// Under its title: "Radiohead · 2007", "Andy Weir", "3 seasons".
    var line: String {
        let first = artist.isEmpty ? (sub == year ? "" : sub) : artist
        return [first, year].filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

/// A page of a library (`TidyItems`).
struct LibraryPage: Decodable, Sendable {
    struct Genre: Decodable, Sendable, Equatable {
        /// "" is no genre.
        let name: String
        let count: Int

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            name = c.read("name", or: "")
            count = c.read("count", or: 0)
        }

        var only: String { "genre:" + name }
        var title: String { name.isEmpty ? "No genre" : name }
    }

    struct Filter: Decodable, Sendable, Equatable {
        /// What `TidyItems` takes: "quality:4K", "nolyrics", "platform:snes".
        let only: String
        let count: Int

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            only = c.read("only", or: "")
            count = c.read("count", or: 0)
        }

        var title: String {
            switch only {
            case "nolyrics": return "Missing lyrics"
            case "nocover": return "No cover"
            case "unreadable": return "Won't open"
            default:
                guard let colon = only.firstIndex(of: ":") else { return only }
                let said = String(only[only.index(after: colon)...])
                return only.hasPrefix("platform:") ? said.uppercased() : said
            }
        }
    }

    let total: Int
    let items: [LibraryItem]
    let genres: [Genre]
    let filters: [Filter]

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        total = c.read("total", or: 0)
        items = c.readList("items")
        genres = c.readList("genres")
        filters = c.readList("filters")
    }
}

/// What came lately (`TidyNewest`), each with its cover.
struct LibraryNew: Decodable, Sendable, Identifiable {
    let kind: LibraryKind
    let item: LibraryItem
    let art: String
    var id: String { kind.rawValue + "/" + item.id }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        guard let kind = LibraryKind(rawValue: c.read("kind", or: "")), let item: LibraryItem = c.read("item") else {
            throw DecodingError.dataCorrupted(.init(codingPath: decoder.codingPath, debugDescription: "no library it knows"))
        }
        self.kind = kind
        self.item = item
        art = c.read("art", or: "")
    }
}

/// What came lately, newest first, less any this app can't read.
struct LibraryNewest: Decodable, Sendable {
    let items: [LibraryNew]

    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        items = c.decodeNil() ? [] : try c.decode([Maybe<LibraryNew>].self).compactMap(\.value)
    }
}

/// One item's page (`TidyItem`).
struct LibraryItemDetail: Decodable, Sendable {
    struct File: Decodable, Sendable, Equatable {
        let name: String
        let size: Int64

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            name = c.read("name", or: "")
            size = c.read("size", or: 0)
        }

        /// Its folder inside the item ("Season 01"), "" at the top.
        var folder: String { name.lastIndex(of: "/").map { String(name[..<$0]) } ?? "" }
        var title: String { name.lastIndex(of: "/").map { String(name[name.index(after: $0)...]) } ?? name }
    }

    struct Gap: Decodable, Sendable, Equatable {
        let season: Int
        let episodes: [Int]

        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: AnyKey.self)
            season = c.read("season", or: 0)
            episodes = c.readList("episodes")
        }

        var title: String { season == 0 ? "Specials" : season > 0 ? "Season \(season)" : "Episodes" }
        var words: String { "Missing " + LibraryWords.ranges(episodes) }
    }

    let files: [File]
    /// Files past the first 500.
    let more: Int
    let size: Int64
    let format: String
    let lyrics: Int
    let art: String
    let genre: String
    let minutes: Int
    let missing: [Gap]
    let quality: String
    let unreadable: Bool

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        files = c.readList("files")
        more = c.read("more", or: 0)
        size = c.read("size", or: 0)
        format = c.read("format", or: "")
        lyrics = c.read("lyrics", or: 0)
        art = c.read("art", or: "")
        genre = c.read("genre", or: "")
        minutes = c.read("minutes", or: 0)
        missing = c.readList("missing")
        quality = c.read("quality", or: "")
        unreadable = c.read("unreadable", or: false)
    }

    /// "4K · 2 h 50 min · Crime · MKV · 18.4 GB", as the computer's page says it (ItemPage.tsx).
    func facts(for item: LibraryItem, in kind: LibraryKind) -> String {
        var parts = [quality]
        if minutes > 0 { parts.append(LibraryWords.lasts(minutes)) }
        parts.append(genre)
        if kind == .music, item.tracks > 0 { parts.append(LibraryWords.count(item.tracks, "track")) }
        parts.append(format)
        if size > 0 { parts.append(LibraryWords.size(Double(size))) }
        if lyrics > 0 { parts.append("\(lyrics.formatted()) with lyrics") }
        return parts.filter { !$0.isEmpty }.joined(separator: " · ")
    }
}

/// Library's figures in the computer's words (web/src/tidy/words.ts).
enum LibraryWords {
    /// 1000 to a KB, as the Finder counts a drive.
    static func size(_ bytes: Double) -> String {
        guard bytes > 0 else { return "" }
        let units = ["bytes", "KB", "MB", "GB", "TB"]
        var value = bytes, i = 0
        while value >= 1000, i < units.count - 1 { value /= 1000; i += 1 }
        if i == 0 { return "\(Int(value)) bytes" }
        if value >= 100 { return "\(Int(value.rounded())) \(units[i])" }
        let tenths = Int((value * 10).rounded())
        return "\(tenths / 10)\(tenths % 10 == 0 ? "" : ".\(tenths % 10)") \(units[i])"
    }

    static func count(_ n: Int, _ one: String, _ many: String? = nil) -> String {
        "\(n.formatted()) \(n == 1 ? one : many ?? one + "s")"
    }

    static func lasts(_ minutes: Int) -> String {
        if minutes < 60 { return "\(minutes) min" }
        return minutes % 60 == 0 ? "\(minutes / 60) h" : "\(minutes / 60) h \(minutes % 60) min"
    }

    /// Runs of numbers as ranges: 1, 2, 3, 5 is "1–3, 5".
    static func ranges(_ numbers: [Int]) -> String {
        var runs: [(from: Int, to: Int)] = []
        for n in numbers {
            if let last = runs.last, n == last.to + 1 { runs[runs.count - 1].to = n } else { runs.append((n, n)) }
        }
        return runs.map { $0.from == $0.to ? "\($0.from)" : $0.to == $0.from + 1 ? "\($0.from), \($0.to)" : "\($0.from)–\($0.to)" }
            .joined(separator: ", ")
    }
}

// MARK: - Reading what may be missing

/// Any key, by its name.
struct AnyKey: CodingKey {
    let stringValue: String
    var intValue: Int? { nil }
    init(_ name: String) { stringValue = name }
    init?(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

extension KeyedDecodingContainer where Key == AnyKey {
    /// A part that may be missing, null, or of a kind this app doesn't know: nil then.
    func read<T: Decodable>(_ name: String) -> T? {
        (try? decodeIfPresent(T.self, forKey: AnyKey(name))) ?? nil
    }

    func read<T: Decodable>(_ name: String, or none: T) -> T { read(name) ?? none }

    /// A list, less any part of it that doesn't read; Go writes an empty one as null.
    func readList<T: Decodable>(_ name: String) -> [T] {
        let all: [Maybe<T>]? = read(name)
        return (all ?? []).compactMap(\.value)
    }
}

private struct Maybe<T: Decodable>: Decodable {
    let value: T?
    init(from decoder: Decoder) throws { value = try? T(from: decoder) }
}
