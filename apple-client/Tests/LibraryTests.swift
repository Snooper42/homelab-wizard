import Foundation
import Testing
@testable import HomelabClient

/// Library as the phone reads it from the computer's `TidyUp`, `TidyItems` and `TidyItem`. Made-up titles.
@Suite("Library")
struct LibraryTests {
    private func read<T: Decodable>(_ type: T.Type, _ json: String) throws -> T {
        try JSONDecoder.homelab().decode(type, from: Data(json.utf8))
    }

    private func overview(_ checks: String = "[]") throws -> LibraryOverview {
        try read(LibraryOverview.self, #"""
        {"libraries":[
           {"kind":"music","folder":"/Volumes/Media/music","found":true,"size":520000000000},
           {"kind":"books","folder":"/Volumes/Media/Books","found":false},
           {"kind":"movies","folder":"/Volumes/Media/movies","found":true,"size":1400000000000,
            "shrinking":{"at":1,"left":4,"on":[{"name":"Night Train","percent":40,"doneAt":2000}],"doneAt":9000}},
           {"kind":"tv","folder":"/Volumes/Media/tv","found":true,"size":80000000000,"hidden":true},
           {"kind":"audiobooks","folder":"/Users/sam/audiobooks","found":false},
           {"kind":"comics","folder":"/Volumes/Media/comics","found":false,"notSetUp":true}],
         "games":{"folder":"/Volumes/Media/games","found":true,"games":3,"size":4200000000,"platforms":null},
         "checks":\#(checks),
         "drive":{"name":"Media","free":1000000000000,"total":4000000000000},
         "today":[{"id":"1","kind":"movies","title":"Night Train"},{"id":"2","kind":"tv","title":"Put back","undone":true}],
         "needs":[{"path":"/d/a","name":"a.mkv","kind":"","why":"No match"},{"path":"/d/b","name":"b.mkv","why":"Downloading","waiting":true}]}
        """#)
    }

    @Test func theLibrariesInTheComputersOrder() throws {
        let o = try overview()
        // TV is hidden, and this computer has no podcasts folder to read.
        #expect(o.sections.map(\.kind) == [.music, .movies, .books, .audiobooks, .comics, .games])
        #expect(o.sections.first { $0.kind == .movies }?.size == 1_400_000_000_000)
        #expect(o.sections.first { $0.kind == .comics }?.away == .notSetUp)
        #expect(o.sections.first { $0.kind == .books }?.away == .folder)
        #expect(o.sections.first { $0.kind == .music }?.away == nil)
        #expect(o.today.map(\.title) == ["Night Train"])
        #expect(o.needs.map(\.name) == ["a.mkv"])
    }

    /// An unplugged drive is said to be one, never "Not set up", and nothing of it is measured.
    @Test func anUnpluggedDriveSaysSo() throws {
        let o = try overview(#"[{"id":"python","ok":true},{"id":"drive","ok":false,"note":"/Volumes/Media/ isn't there"}]"#)
        #expect(o.sections.first { $0.kind == .books }?.away == .drive)
        // On this computer's own disk: its folder is what's gone.
        #expect(o.sections.first { $0.kind == .audiobooks }?.away == .folder)
        #expect(o.drive == nil && o.parts.isEmpty)
        // A drive whose name only starts the same is another one.
        let other = try overview(#"[{"id":"drive","ok":false,"note":"/Volumes/Med isn't there"}]"#)
        #expect(other.sections.first { $0.kind == .books }?.away == .folder)
    }

    @Test func whatIsShrinking() throws {
        let s = try #require(try overview().shrinking)
        #expect(s.name == "Night Train" && s.percent == 40 && s.after == 3)
        #expect(LibraryOverview.shrinkingLine(s, now: Date(timeIntervalSince1970: 200)) == "40% · about 30 min · 3 after it")
        #expect(LibraryOverview.about(20) == "a minute or so")
        #expect(LibraryOverview.about(3 * 3600) == "about 3 hours")
        #expect(LibraryOverview.about(3 * 86_400) == "about 3 days")
    }

    @Test func theDrivesBar() throws {
        let parts = try overview().parts
        #expect(parts.map(\.title) == ["Music", "Movies", "Games", "Other"])
        #expect(parts.reduce(0) { $0 + $1.bytes } == 3_000_000_000_000)
        // Measured before files were removed: scaled to what's used, and no Other.
        let old = try read(LibraryOverview.self, #"{"libraries":[{"kind":"music","found":true,"size":300}],"drive":{"free":900,"total":1000}}"#)
        #expect(old.parts.map(\.title) == ["Music"] && old.parts[0].bytes == 100)
    }

    /// Go writes an empty list as null, and an older computer leaves parts out.
    @Test func whatIsMissingIsLeftOut() throws {
        let empty = try read(LibraryOverview.self, #"{"libraries":null,"checks":null,"today":null,"needs":null}"#)
        #expect(empty.sections.isEmpty && empty.shrinking == nil && empty.drive == nil && empty.parts.isEmpty)
        let page = try read(LibraryPage.self, #"{"total":2,"items":[{"id":"a","title":"A"},"what",{"id":"b","title":"B","size":"big"}]}"#)
        #expect(page.items.map(\.id) == ["a", "b"] && page.items[1].size == 0)
        let new = try read(LibraryNewest.self, #"[{"kind":"movies","item":{"id":"a","title":"A"},"art":""},{"kind":"vinyl","item":{"id":"b"}}]"#)
        #expect(new.items.map(\.id) == ["movies/a"])
        #expect(try read(LibraryNewest.self, "null").items.isEmpty)
    }

    @Test func anItemsLine() throws {
        #expect(try read(LibraryItem.self, #"{"id":"a","title":"A","sub":"The Band · 1999","artist":"The Band","year":"1999"}"#).line == "The Band · 1999")
        #expect(try read(LibraryItem.self, #"{"id":"a","title":"A","sub":"1999","year":"1999"}"#).line == "1999")
        #expect(try read(LibraryItem.self, #"{"id":"a","title":"A","sub":"3 seasons"}"#).line == "3 seasons")
    }

    @Test func anItemsPage() throws {
        let film = try read(LibraryItem.self, #"{"id":"n","title":"Night Train","year":"1999"}"#)
        let d = try read(LibraryItemDetail.self, #"{"files":[{"name":"Season 01/e1.mkv","size":5}],"size":18400000000,"format":"MKV","genre":"Crime","minutes":170,"quality":"4K","missing":[{"season":1,"episodes":[7,8,9,12]},{"season":0,"episodes":[2]}]}"#)
        #expect(d.facts(for: film, in: .movies) == "4K · 2 h 50 min · Crime · MKV · 18.4 GB")
        #expect(d.missing.map(\.title) == ["Season 1", "Specials"])
        #expect(d.missing.map(\.words) == ["Missing 7–9, 12", "Missing 2"])
        #expect(d.files[0].folder == "Season 01" && d.files[0].title == "e1.mkv")
        let album = try read(LibraryItem.self, #"{"id":"k","title":"Blue","tracks":5}"#)
        let songs = try read(LibraryItemDetail.self, #"{"files":null,"size":0,"format":"FLAC","lyrics":4}"#)
        #expect(songs.facts(for: album, in: .music) == "5 tracks · FLAC · 4 with lyrics")
    }

    /// Sizes as the computer writes them: 1000 to a KB, one decimal under a hundred.
    @Test func sizesAsTheComputerSaysThem() {
        #expect(LibraryWords.size(0) == "")
        #expect(LibraryWords.size(999) == "999 bytes")
        #expect(LibraryWords.size(2_100_000) == "2.1 MB")
        #expect(LibraryWords.size(12_000_000_000) == "12 GB")
        #expect(LibraryWords.size(412_000_000_000) == "412 GB")
        #expect(LibraryWords.size(1_400_000_000_000) == "1.4 TB")
        #expect(LibraryWords.count(1, "film") == "1 film" && LibraryWords.count(2, "series", "series") == "2 series")
        #expect(LibraryWords.lasts(45) == "45 min" && LibraryWords.lasts(120) == "2 h")
        #expect(LibraryWords.ranges([1, 2, 3, 5]) == "1–3, 5" && LibraryWords.ranges([1, 2]) == "1, 2" && LibraryWords.ranges([]) == "")
    }

    @Test func whatNarrowsAList() throws {
        let page = try read(LibraryPage.self, #"{"total":0,"items":null,"genres":[{"name":"Drama","count":8},{"name":"","count":2}],"filters":[{"only":"quality:4K","count":3},{"only":"nolyrics","count":1},{"only":"platform:snes","count":1}]}"#)
        #expect(page.genres.map(\.title) == ["Drama", "No genre"] && page.genres.map(\.only) == ["genre:Drama", "genre:"])
        #expect(page.filters.map(\.title) == ["4K", "Missing lyrics", "SNES"])
        #expect(LibraryListModel.Ask(genre: "genre:Drama", filter: "quality:4K").only == "genre:Drama|quality:4K")
        #expect(LibraryListModel.Ask().only == "")
        // A book's author is where the computer keeps an artist.
        #expect(LibrarySort.author.sent == "artist" && LibrarySort.size.sent == "-size" && LibrarySort.newest.sent == "added")
    }
}

// On the shared stub, so in its serialized suite.
extension NetworkRuleTests {
    private func library() -> APIClient {
        let store = FakeCredentialStore(DeviceCredential(endpoint: try! ServerEndpoint.parse("https://mac.tail0000.ts.net:8099").endpoint,
                                                         token: "a-made-up-token", deviceID: "abc123", deviceName: "Test", pairedAt: Date()))
        return APIClient(keychain: store, protocolClasses: [StubProtocol.self])
    }

    private static func arguments(_ seen: StubProtocol.Seen) throws -> [JSONValue] {
        try JSONDecoder().decode([JSONValue].self, from: seen.body)
    }

    /// Three items, two to a page: the second page starts where the first ended, and then nothing more is asked.
    @Test @MainActor func aLibrarysListReadsMoreAsItScrolls() async throws {
        StubProtocol.reset { request in
            let asked = (try? JSONDecoder().decode([JSONValue].self, from: request.httpBody ?? Data())) ?? []
            let first = asked.count > 3 && asked[3] == .number(0)
            let items = first ? #"[{"id":"a","title":"A"},{"id":"b","title":"B"}]"# : #"[{"id":"b","title":"B"},{"id":"c","title":"C"}]"#
            return (200, [:], Data(#"{"result":{"kind":"movies","total":3,"items":\#(items)}}"#.utf8), nil)
        }
        let list = LibraryListModel(kind: .movies, api: library())
        list.ask.sort = .size
        list.ask.genre = "genre:Drama"
        await list.load()
        #expect(list.items.map(\.id) == ["a", "b"] && list.total == 3 && list.hasLoaded)
        await list.loadMore()
        // One that moved up a place isn't there twice.
        #expect(list.items.map(\.id) == ["a", "b", "c"])
        await list.loadMore()
        // Back from an item: the list stays as far as it was scrolled, and asks for nothing.
        await list.loadIfAsked()
        #expect(list.items.count == 3)
        #expect(StubProtocol.requests.map(\.url.path) == ["/api/call/TidyItems", "/api/call/TidyItems"])
        #expect(try Self.arguments(StubProtocol.requests[0]) == [.string("movies"), .string(""), .string("-size"), .number(0), .number(60), .string("genre:Drama")])
        #expect(try Self.arguments(StubProtocol.requests[1])[3] == .number(2))
        list.ask.genre = nil
        await list.loadIfAsked()
        #expect(StubProtocol.requests.count == 3 && list.items.map(\.id) == ["a", "b"])
    }

    @Test @MainActor func aLibraryThatCannotBeReadSaysWhy() async {
        StubProtocol.reset { _ in (403, [:], Data(#"{"error":"this needs the Tailscale (https) link"}"#.utf8), nil) }
        let front = LibraryViewModel(api: library())
        await front.load()
        #expect(front.overview == nil && front.error == "this needs the Tailscale (https) link")
        let list = front.page(of: .books)
        await list.load()
        #expect(list.items.isEmpty && list.hasLoaded && list.error != nil)
    }

    /// Rows that show together ask for their covers in one call, once each; one with no cover asks for nothing.
    @Test @MainActor func coversAreAskedForTogether() async throws {
        let png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
        StubProtocol.reset { _ in (200, [:], Data(#"{"result":{"a":"\#(png)","b":""}}"#.utf8), nil) }
        let items = try JSONDecoder().decode([LibraryItem].self, from: Data(#"[{"id":"a","cover":true},{"id":"b","cover":true},{"id":"c"}]"#.utf8))
        let covers = LibraryCovers(api: library())
        for item in items + items { covers.want(item, in: .music) }
        for _ in 0..<200 where covers.cover(items[0], in: .music) == nil { try await Task.sleep(for: .milliseconds(20)) }
        #expect(covers.cover(items[0], in: .music) != nil)
        #expect(covers.cover(items[1], in: .music) == nil && covers.cover(items[2], in: .music) == nil)
        #expect(covers.cover(items[0], in: .books) == nil)
        #expect(StubProtocol.requests.count == 1)
        #expect(try Self.arguments(StubProtocol.requests[0]) == [.string("music"), .array([.string("a"), .string("b")])])
    }
}
