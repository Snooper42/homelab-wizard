import Foundation
import Testing
@testable import HomelabClient

/// Requests as the phone reads it from the computer's `Requests` and `RequestsFind`. Made-up times.
@Suite("Requests")
struct RequestsTests {
    private func read<T: Decodable>(_ type: T.Type, _ json: String) throws -> T {
        try JSONDecoder.homelab().decode(type, from: Data(json.utf8))
    }

    /// Thursday, Dec 31, 2026, noon in UTC, in American English.
    private var words: RequestWords {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "UTC")!
        return RequestWords(now: GoTime.parse("2026-12-31T12:00:00Z")!, calendar: calendar, locale: Locale(identifier: "en_US"))
    }

    private func row(_ more: String) throws -> RequestRow {
        try read(RequestRow.self, #"{"kind":"movies","id":7,"title":"Heat","year":1995,\#(more)}"#)
    }

    private func end(_ more: String) throws -> String { words.end(try row(more)) }
    private func steps(_ more: String) throws -> [String] { words.steps(try row(more)) }
    private func line(_ more: String) throws -> String { RequestWords.line(try row(more)) }

    @Test func thePartsInTheirOrder() throws {
        let list = try read(RequestList.self, #"""
        {"version":"v1","rows":[
          {"kind":"movies","id":1,"title":"A","state":"looking","next":"2027-01-03T12:00:00Z"},
          {"kind":"movies","id":2,"title":"B","state":"sending"},
          {"kind":"movies","id":3,"title":"C","state":"looking","next":"2027-01-01T12:00:00Z"},
          {"kind":"tv","id":1,"title":"D","state":"coming","percent":40},
          {"kind":"movies","id":5,"title":"E","state":"soon"},
          {"kind":"movies","id":6,"title":"F","state":"soon","out":"2027-06-01T00:00:00Z"},
          {"kind":"movies","id":7,"title":"G","state":"arrived","done":"2026-12-31T07:00:00.123456789Z"},
          {"kind":"music","id":8,"title":"Not one of these","state":"coming"},
          {"kind":"movies","id":0,"title":"No number","state":"coming"}]}
        """#)
        #expect(list.version == "v1" && !list.same && list.trouble == nil)
        #expect(list.rows(in: .coming).map(\.title) == ["D"])
        #expect(list.rows(in: .arrived).map(\.title) == ["G"])
        // The soonest looked for first, and one with no time last.
        #expect(list.rows(in: .waiting).map(\.title) == ["C", "A", "B"])
        #expect(list.rows(in: .soon).map(\.title) == ["F", "E"])
        // A film and a show can have the same number.
        #expect(Set(list.rows.map(\.id)).count == 7)
    }

    /// Go writes an empty list as null, and a newer computer may say what this app doesn't know.
    @Test func whatIsMissingOrNewIsRead() throws {
        let empty = try read(RequestList.self, #"{"version":"","rows":null,"trouble":"stopped"}"#)
        #expect(empty.rows.isEmpty && empty.trouble == .stopped)
        #expect(try read(RequestList.self, #"{"trouble":"on fire"}"#).trouble == .silent)
        #expect(try row(#""state":"later than this app""#).state == .looking)
    }

    /// Never "A film", as if it were one's name.
    @Test func aNameNotKnownYet() throws {
        func name(_ kind: String, _ more: String = "") throws -> String? {
            try read(RequestRow.self, #"{"kind":"\#(kind)","id":7,"title":"","state":"looking"\#(more)}"#).name
        }
        #expect(try name("movies") == nil)
        #expect(try name("tv") == nil)
        #expect(try name("movies", #","unknown":true"#) == "Unknown film")
        #expect(try name("tv", #","unknown":true"#) == "Unknown show")
        #expect(try row(#""state":"looking""#).name == "Heat")
    }

    @Test func whereOneStands() throws {
        #expect(try end(#""state":"coming","percent":64"#) == "64%")
        #expect(try end(#""state":"coming""#) == "Ready soon")
        #expect(try end(#""state":"arrived","done":"2026-12-31T07:00:00Z""#) == "Today")
        #expect(try end(#""state":"arrived","done":"2026-12-30T07:00:00Z""#) == "Yesterday")
        #expect(try end(#""state":"arrived","done":"2026-12-27T07:00:00Z""#) == "Sunday")
        #expect(try end(#""state":"arrived","done":"2026-12-24T07:00:00Z""#) == "Dec 24")
        #expect(try end(#""state":"soon""#) == "No date yet")
        #expect(try end(#""state":"soon","out":"2027-10-01T00:00:00Z""#) == "Oct 1, 2027")
        #expect(try end(#""state":"looking","next":"2026-12-31T12:00:30Z""#) == "Looking")
        #expect(try end(#""state":"looking","next":"2026-12-31T15:30:00Z""#) == "Again at 3:30 PM")
        #expect(try end(#""state":"looking","next":"2027-01-01T15:30:00Z""#) == "Again tomorrow")
        #expect(try end(#""state":"looking","next":"2027-01-05T15:30:00Z""#) == "Again Jan 5")
        #expect(try end(#""state":"looking","next":"2027-01-05T15:30:00Z","look":true"#) == "Looking")
        #expect(try end(#""state":"again""#) == "Trying again")
    }

    @Test func whatHappenedSoFar() throws {
        #expect(try steps(#""state":"arrived","asked":"2026-12-29T09:05:00Z","by":"iPhone","done":"2026-12-31T07:00:00Z""#)
            == ["Requested Tuesday at 9:05 AM, iPhone", "Arrived today at 7:00 AM"])
        #expect(try steps(#""state":"looking","asked":"2026-12-31T09:05:00Z","by":"this computer""#) == ["Requested today at 9:05 AM"])
        #expect(try steps(#""state":"refused""#) == ["Seerr blocks it, or its limit is reached"])
        #expect(try line(#""state":"looking","why":"none""#) == "1995 · No copy yet")
        // Said only while it's looked for.
        #expect(try line(#""state":"coming","why":"none""#) == "1995")
    }

    @Test func whatCanBeDone() throws {
        let states = ["sending", "approval", "again", "coming", "looking", "soon", "arrived", "refused", "nothing"]
        let rows = try states.map { try row(#""state":"\#($0)""#) }
        #expect(rows.filter { !$0.canRemove }.map(\.state) == [.coming, .arrived])
        #expect(rows.filter(\.canLook).map(\.state) == [.again, .looking])
    }

    @Test func whatOneFoundOffers() throws {
        func hit(_ state: String) throws -> RequestHit { try read(RequestHit.self, #"{"kind":"movies","id":7,"title":"Heat","year":1995,"state":"\#(state)"}"#) }
        func offer(_ state: String, _ its: String? = nil) throws -> RequestHit.Offer { try hit(state).offer(its.map { try row($0) }) }
        #expect(try offer("") == .request)
        #expect(try offer("part") == .requestRest)
        #expect(try offer("here") == .said("In Library"))
        #expect(try offer("blocked") == .said("Blocked in Seerr"))
        #expect(try offer("", #""state":"sending""#) == .said("Requested"))
        #expect(try offer("", #""state":"coming""#) == .said("On the way"))
        #expect(try offer("", #""state":"arrived""#) == .said("In Library"))
        // The search said it was asked for; it has been removed since, or wasn't taken.
        #expect(try offer("looking") == .request)
        #expect(try offer("", #""state":"refused""#) == .request)
        #expect(try hit("part").line == "1995 · Film · Some seasons here")
    }
}

// On the shared stub, so in its serialized suite.
extension NetworkRuleTests {
    @MainActor private func requestsModel() -> RequestsViewModel {
        let store = FakeCredentialStore(DeviceCredential(endpoint: try! ServerEndpoint.parse("https://mac.tail0000.ts.net:8099").endpoint,
                                                         token: "a-made-up-token", deviceID: "abc123", deviceName: "Test", pairedAt: Date()))
        return RequestsViewModel(api: APIClient(keychain: store, protocolClasses: [StubProtocol.self]))
    }

    /// Asked, looked for and removed: each sent once, as the computer takes it, and its answer is the list at once.
    @Test @MainActor func aRequestIsAskedAndTakenBack() async throws {
        StubProtocol.reset { request in
            switch request.url?.lastPathComponent {
            case "RequestsAsk", "RequestsLook":
                (200, [:], Data(#"{"result":{"version":"2","rows":[{"kind":"tv","id":9,"title":"Fargo","year":2014,"state":"sending"}]}}"#.utf8), nil)
            case "RequestsRemove":
                (200, [:], Data(#"{"result":{"version":"3","rows":[]}}"#.utf8), nil)
            default:
                (200, [:], Data(#"{"result":{"version":"1","rows":[]}}"#.utf8), nil)
            }
        }
        let model = requestsModel()
        await model.read()
        #expect(model.list?.version == "1")
        let hit = try JSONDecoder().decode(RequestHit.self, from: Data(#"{"kind":"tv","id":9,"title":"Fargo","year":2014,"poster":"/f.jpg"}"#.utf8))
        await model.ask(hit)
        #expect(model.row(hit.key)?.state == .sending && model.mine == [hit.key] && model.busy.isEmpty)
        await model.look(hit.key)
        await model.remove(hit.key)
        #expect(model.row(hit.key) == nil && model.mine.isEmpty && model.failures.isEmpty)
        let sent = StubProtocol.requests
        #expect(sent.map(\.url.lastPathComponent) == ["Requests", "RequestsAsk", "RequestsLook", "RequestsRemove"])
        let bodies = try sent.map { try JSONDecoder().decode([JSONValue].self, from: $0.body) }
        #expect(bodies[0] == [.string("")])
        #expect(bodies[1] == [.object(["kind": .string("tv"), "id": .number(9), "title": .string("Fargo"), "year": .number(2014), "poster": .string("/f.jpg")])])
        #expect(bodies[3] == [.string("tv"), .number(9)])
        // Go reads the number as a whole one.
        #expect(String(decoding: sent[3].body, as: UTF8.self) == #"["tv",9]"#)
    }

    /// Nothing new keeps the list, and so does a reading that fails; a change that isn't taken says why.
    @Test @MainActor func whatWasShownStays() async throws {
        StubProtocol.reset { _ in (200, [:], Data(#"{"result":{"version":"1","rows":[{"kind":"movies","id":7,"title":"Heat","state":"coming"}]}}"#.utf8), nil) }
        let model = requestsModel()
        await model.read()
        StubProtocol.reset { _ in (200, [:], Data(#"{"result":{"version":"1","same":true,"rows":[]}}"#.utf8), nil) }
        await model.read()
        #expect(try JSONDecoder().decode([JSONValue].self, from: StubProtocol.requests[0].body) == [.string("1")])
        #expect(model.list?.rows.count == 1 && model.comingCount == 1)
        StubProtocol.reset { _ in (400, [:], Data(#"{"error":"It's already on its way"}"#.utf8), nil) }
        await model.read()
        #expect(model.list?.rows.count == 1 && model.error == nil)
        let key = RequestKey(kind: .movies, id: 7)
        await model.remove(key)
        #expect(model.list?.rows.count == 1 && model.failures[key] == "It's already on its way" && model.busy.isEmpty)
    }

    @Test @MainActor func aSearchSaysWhatItFoundOrWhyNot() async throws {
        StubProtocol.reset { _ in (200, [:], Data(#"{"result":{"hits":[{"kind":"movies","id":7,"title":"Heat"},{"kind":"person","id":3,"title":"Someone"}]}}"#.utf8), nil) }
        let model = requestsModel()
        await model.find(" heat ")
        #expect(model.hits.map(\.title) == ["Heat"] && model.foundFor == "heat" && model.findError == nil)
        #expect(try JSONDecoder().decode([JSONValue].self, from: StubProtocol.requests[0].body) == [.string("heat")])
        StubProtocol.reset { _ in (200, [:], Data(#"{"result":{"hits":[],"trouble":"silent"}}"#.utf8), nil) }
        await model.find("heat 2")
        #expect(model.hits.isEmpty && model.findError == "Seerr Isn’t Answering")
        await model.find("  ")
        #expect(model.foundFor == nil && model.findError == nil && StubProtocol.requests.count == 1)
    }
}
