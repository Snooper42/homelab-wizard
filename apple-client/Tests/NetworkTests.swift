import CryptoKit
import CoreGraphics
import Foundation
import ImageIO
import SwiftUI
import Testing
@testable import HomelabClient

// MARK: - The network rules

/// Answers requests in place of the network, and records what was asked.
final class StubProtocol: URLProtocol, @unchecked Sendable {
    struct Seen: Sendable {
        let url: URL
        let method: String
        let authorization: String?
        let body: Data
    }

    /// (status, headers, body, the answer's own URL or nil for the request's)
    typealias Answer = (Int, [String: String], Data, URL?)

    nonisolated(unsafe) static var answer: @Sendable (URLRequest) -> Answer = { _ in (200, [:], Data(), nil) }
    nonisolated(unsafe) static var seen: [Seen] = []
    /// Hosts that don't answer at all, as a computer away from this network.
    nonisolated(unsafe) static var unreachable: Set<String> = []
    private static let lock = NSLock()

    static func reset(unreachable: Set<String> = [], _ answer: @escaping @Sendable (URLRequest) -> Answer) {
        lock.withLock {
            self.answer = answer
            self.unreachable = unreachable
            seen = []
        }
    }

    static var requests: [Seen] { lock.withLock { seen } }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }

    override func startLoading() {
        var body = request.httpBody ?? Data()
        if body.isEmpty, let stream = request.httpBodyStream {
            stream.open()
            var buffer = [UInt8](repeating: 0, count: 4096)
            while stream.hasBytesAvailable {
                let n = stream.read(&buffer, maxLength: buffer.count)
                if n <= 0 { break }
                body.append(buffer, count: n)
            }
            stream.close()
        }
        // The answer sees the body too: the stream above can be read only once.
        var request = self.request
        request.httpBody = body
        if Self.lock.withLock({ Self.unreachable.contains(request.url?.host ?? "") }) {
            client?.urlProtocol(self, didFailWithError: URLError(.cannotConnectToHost))
            return
        }
        let (status, headers, data, url) = Self.lock.withLock {
            Self.seen.append(Seen(url: request.url!, method: request.httpMethod ?? "GET",
                                  authorization: request.value(forHTTPHeaderField: "Authorization"), body: body))
            return Self.answer(request)
        }
        let response = HTTPURLResponse(url: url ?? request.url!, statusCode: status, httpVersion: "HTTP/1.1", headerFields: headers)!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: data)
        client?.urlProtocolDidFinishLoading(self)
    }

    override func stopLoading() {}
}

@Suite("Network rules", .serialized)
struct NetworkRuleTests {
    private static let token = "q2Vx8f_Lr-3n0TQ1ZkYb9w4sAeJm7HcPuDgRiNoXtW0"
    private static let origin = "https://mac.tail1234.ts.net:8099"

    private func client(paired: Bool = true) -> (APIClient, FakeCredentialStore) {
        let store = FakeCredentialStore(paired
            ? DeviceCredential(endpoint: try! ServerEndpoint.parse(Self.origin).endpoint, token: Self.token,
                               deviceID: "abc123", deviceName: "Test", pairedAt: Date())
            : nil)
        return (APIClient(keychain: store, protocolClasses: [StubProtocol.self]), store)
    }

    private static func json(_ text: String) -> Data { Data(text.utf8) }

    @Test func theTokenGoesToItsOriginInTheHeader() async throws {
        StubProtocol.reset { _ in (200, ["Content-Type": "application/json"], Self.json(#"{"id":"abc123","name":"Test","canChange":true}"#), nil) }
        let (api, _) = client()
        let me = try await api.me()
        #expect(me.canChange)
        let seen = try #require(StubProtocol.requests.first)
        #expect(seen.url.absoluteString == Self.origin + "/api/me")
        #expect(seen.authorization == "Bearer \(Self.token)")
    }

    @Test func explainingALogSendsOnlyTheAppAndReadsTheModelsWords() async throws {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":{"text":"It started, then couldn't reach its database.","model":"llama3.2"}}"#), nil) }
        let (api, _) = client()
        let said = try await api.explainLogs(appID: "immich")
        #expect(said.text == "It started, then couldn't reach its database.")
        #expect(said.model == "llama3.2")
        let seen = try #require(StubProtocol.requests.first)
        #expect(seen.url.path == "/api/call/ExplainLogs")
        #expect(try JSONDecoder().decode([JSONValue].self, from: seen.body) == [.string("immich")])

        StubProtocol.reset { _ in (200, [:], Data(), nil) }
        await #expect(throws: APIError.self) { try await api.explainLogs(appID: "../etc") }
        #expect(StubProtocol.requests.isEmpty)
    }

    @Test @MainActor func explainThisShowsTheWordsOrWhyNot() async throws {
        let app = try JSONDecoder.homelab().decode(AppStatus.self, from: Self.json(#"{"id":"immich","name":"Immich","state":"running"}"#))
        let (api, _) = client()
        let vm = ProblemsViewModel(app: app, api: api)
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":{"text":"All is well.","model":"llama3.2"}}"#), nil) }
        await vm.explain()
        #expect(vm.explanation == LogExplanation(text: "All is well.", model: "llama3.2"))
        #expect(vm.explainError == nil && !vm.explaining)

        vm.closeExplanation()
        StubProtocol.reset { _ in (500, [:], Self.json(#"{"error":"Kitchen was paired as a wall screen: explain an app's log from a phone"}"#), nil) }
        await vm.explain()
        #expect(vm.explanation == nil)
        #expect(vm.explainError?.contains("wall screen") == true)
    }

    @Test func notPairedSendsNothing() async {
        StubProtocol.reset { _ in (200, [:], Data(), nil) }
        let (api, _) = client(paired: false)
        await #expect(throws: APIError.notPaired) { try await api.me() }
        #expect(StubProtocol.requests.isEmpty)
    }

    @Test func statusesMeanWhatTheComputerMeans() async {
        let (api, _) = client()
        StubProtocol.reset { _ in (401, [:], Self.json(#"{"error":"this phone is not paired"}"#), nil) }
        await #expect(throws: APIError.unauthorized) { try await api.me() }

        StubProtocol.reset { _ in (403, [:], Self.json(#"{"error":"this phone can look but not change anything"}"#), nil) }
        await #expect(throws: APIError.forbidden("this phone can look but not change anything")) {
            try await api.perform(.restart, appID: "immich")
        }

        StubProtocol.reset { _ in (500, [:], Self.json(#"{"error":"exit status 1","log":["$ homelab restart immich","no such container"]}"#), nil) }
        await #expect(throws: APIError.actionFailed(message: "exit status 1", log: ["$ homelab restart immich", "no such container"])) {
            try await api.perform(.restart, appID: "immich")
        }
    }

    @Test func aRedirectIsRefused() async {
        StubProtocol.reset { _ in (302, ["Location": "https://evil.example/steal"], Data(), nil) }
        let (api, _) = client()
        await #expect(throws: APIError.redirectRefused) { try await api.me() }
        #expect(StubProtocol.requests.allSatisfy { $0.url.host == "mac.tail1234.ts.net" })
    }

    @Test func anAnswerFromAnotherOriginIsRefused() async {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"id":"x","name":"x"}"#), URL(string: "https://evil.example/api/me")) }
        let (api, _) = client()
        await #expect(throws: APIError.originMismatch) { try await api.me() }
    }

    @Test func aMethodNameCannotChangeThePath() async {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null}"#), nil) }
        let (api, _) = client()
        await #expect(throws: APIError.invalidMethodName) { try await api.call("Status/../../evil", as: JSONValue.self) }
        await #expect(throws: APIError.invalidAppID) { try await api.perform(.stop, appID: "../x") }
        #expect(StubProtocol.requests.isEmpty)
    }

    @Test func callsSendTheirArgumentsAsAnArray() async throws {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":["ok"]}"#), nil) }
        let (api, _) = client()
        let log = try await api.perform(.restart, appID: "immich")
        #expect(log == ["ok"])
        let seen = try #require(StubProtocol.requests.first)
        #expect(seen.url.path == "/api/call/AppAction")
        #expect(seen.method == "POST")
        #expect(try JSONDecoder().decode([String].self, from: seen.body) == ["immich", "restart"])
    }

    @Test func aWallScreenPairsAsAKiosk() async throws {
        let endpoint = try ServerEndpoint.parse(Self.origin).endpoint
        let code = try #require(PairingCode("ABCD2345"))
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"token":"\#(Self.token)","device":{"id":"abc123","name":"Hall","canChange":false}}"#), nil) }
        let (api, _) = client(paired: false)
        let device = try await api.pair(code: code, deviceName: "Hall", at: endpoint, kiosk: true)
        #expect(!device.canChange)
        let body = try JSONDecoder().decode([String: JSONValue].self, from: try #require(StubProtocol.requests.first).body)
        #expect(body["kiosk"] == .bool(true))
    }

    @Test func pairingStoresOnlyAWellFormedToken() async throws {
        let endpoint = try ServerEndpoint.parse(Self.origin).endpoint
        let code = try #require(PairingCode("ABCD2345"))

        StubProtocol.reset { _ in (200, [:], Self.json(#"{"token":"bad token","device":{"id":"abc123","name":"Phone","canChange":false}}"#), nil) }
        let (api, store) = client(paired: false)
        await #expect(throws: APIError.invalidResponse) { try await api.pair(code: code, deviceName: "Phone", at: endpoint) }
        #expect(!store.hasCredential)
        let sent = try #require(StubProtocol.requests.first)
        #expect(sent.authorization == nil) // pairing sends no token
        let body = try JSONDecoder().decode([String: JSONValue].self, from: sent.body)
        #expect(body["code"] == .string("ABCD2345") && body["kiosk"] == .bool(false))

        StubProtocol.reset { _ in (200, [:], Self.json(#"{"token":"\#(Self.token)","device":{"id":"abc123","name":"Phone","canChange":false}}"#), nil) }
        _ = try await api.pair(code: code, deviceName: "Phone", at: endpoint)
        #expect(store.hasCredential)
        #expect(try store.loadCredential()?.endpoint == endpoint)
    }
}

// Live events run against the same stub, so they're in the same
// serialized suite: two suites must not set its answers at once.
extension NetworkRuleTests {
    private static let statusJSON = #"{"apps":[{"id":"immich","name":"Immich","state":"running"}],"missing":0,"unmatched":0,"savings":0}"#

    /// Waits up to 5 seconds for `condition`.
    @MainActor
    private func eventually(_ condition: @MainActor () -> Bool) async -> Bool {
        for _ in 0..<100 {
            if condition() { return true }
            try? await Task.sleep(for: .milliseconds(50))
        }
        return condition()
    }

    private static func answer(events: StubProtocol.Answer) -> @Sendable (URLRequest) -> StubProtocol.Answer {
        { request in
            switch request.url?.path {
            case "/api/events": return events
            case "/api/call/LastStatus": return (200, [:], json(#"{"result":null}"#), nil)
            case "/api/call/Status": return (200, [:], json(#"{"result":\#(statusJSON)}"#), nil)
            default: return (404, [:], json(#"{"error":"not here"}"#), nil)
            }
        }
    }

    @Test @MainActor func aChangeWithoutStatusReadsStatus() async {
        StubProtocol.reset(Self.answer(events: (200, ["Content-Type": "text/event-stream"],
                                                 Self.json(": following\n\ndata: {\"apps\":[\"immich\"]}\n\n"), nil)))
        let (api, _) = client()
        let live = LiveEventManager(api: api)
        live.start()
        #expect(await eventually { live.status?.apps.first?.id == "immich" })
        #expect(StubProtocol.requests.contains { $0.url.path == "/api/call/Status" })
        #expect(StubProtocol.requests.filter { $0.url.path == "/api/events" }.allSatisfy { $0.authorization == "Bearer \(Self.token)" })
        live.clear()
        #expect(live.status == nil)
        #expect(live.connection == .idle)
    }

    @Test @MainActor func aRefusedStreamUnpairsInsteadOfRetrying() async {
        StubProtocol.reset(Self.answer(events: (401, [:], Self.json(#"{"error":"this phone is not paired"}"#), nil)))
        let (api, _) = client()
        let live = LiveEventManager(api: api)
        final class Flag { var on = false }
        let unpaired = Flag()
        live.onUnauthorized = { unpaired.on = true }
        live.start()
        #expect(await eventually { unpaired.on })
        if case .stopped = live.connection {} else { Issue.record("not stopped: \(live.connection)") }
        let tries = StubProtocol.requests.filter { $0.url.path == "/api/events" }.count
        try? await Task.sleep(for: .milliseconds(1500))
        #expect(StubProtocol.requests.filter { $0.url.path == "/api/events" }.count == tries) // no retry
        live.clear()
    }

    @Test @MainActor func aStreamThatIsNotSSEIsNotTrusted() async {
        StubProtocol.reset(Self.answer(events: (200, ["Content-Type": "text/html"], Self.json("<html>"), nil)))
        let (api, _) = client()
        let live = LiveEventManager(api: api)
        live.start()
        #expect(await eventually {
            if case .reconnecting = live.connection { return true }
            return false
        })
        live.clear()
    }

    @Test @MainActor func nothingIsKeptWhileStopped() throws {
        let (api, _) = client()
        let live = LiveEventManager(api: api)
        let status = try JSONDecoder.homelab().decode(HomelabStatus.self, from: Self.json(Self.statusJSON))
        live.ingest(status) // a late answer after a lock
        #expect(live.status == nil)
    }
}

// Whole-homelab jobs, against the same stub (so in the serialized suite).
extension NetworkRuleTests {
    @MainActor
    private func tasks(canChange: Bool, allow: Bool = true) -> (HomelabTasksViewModel, APIClient) {
        let (api, _) = client()
        let device = try! JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":\#(canChange)}"#.utf8))
        let vm = HomelabTasksViewModel(api: api, device: { device }, authorize: { _ in allow }, didFinish: { _ in })
        return (vm, api)
    }

    private static func homelabArgs(_ seen: StubProtocol.Seen) throws -> [JSONValue] {
        try JSONDecoder().decode([JSONValue].self, from: seen.body)
    }

    // Connect apps: the links as they come, then the whole answer; refused or cut off, it says so and isn't taken for done.
    @Test @MainActor func connectingAppsFollowsItsLines() async throws {
        let (api, _) = client()
        let device = try JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":true,"computer":{"version":"1","methods":["Wire","WireSeerr","FixQbitPassword"]}}"#.utf8))
        var asked: [String] = []
        let vm = ConnectAppsViewModel(api: api, device: { device }, authorize: { asked.append($0); return true })
        #expect(vm.canConnect && !vm.hasRun)
        let one = #"{"text":"Prowlarr → Sonarr","state":"done","app":"prowlarr"}"#, two = #"{"text":"qBittorrent","state":"failed","app":"qbittorrent","fix":"qbit-password"}"#
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"event":"link","data":\#(one)}"# + "\n" + #"{"result":[\#(one),\#(two)]}"# + "\n"), nil) }
        await vm.connect()
        #expect(StubProtocol.requests.map(\.url.path) == ["/api/call/Wire"] && asked.count == 1)
        #expect(vm.links.map(\.app) == ["prowlarr", "qbittorrent"] && vm.hasRun && !vm.isRunning && vm.error == nil)

        // Its fix, then connected again.
        await vm.fix("qbit-password")
        #expect(StubProtocol.requests.map(\.url.path).suffix(2) == ["/api/call/FixQbitPassword", "/api/call/Wire"])
        await vm.fix("rm -rf")
        #expect(StubProtocol.requests.count == 3)

        // The sign-in goes with the call, and nowhere else.
        await vm.signSeerrIn(user: " admin ", password: "made-up")
        #expect(try Self.homelabArgs(try #require(StubProtocol.requests.last)) == [.string("admin"), .string("made-up")])
        await vm.signSeerrIn(user: "  ", password: "made-up")
        #expect(StubProtocol.requests.count == 4)

        StubProtocol.reset { _ in (200, [:], Self.json(#"{"event":"link","data":\#(one)}"# + "\n"), nil) }
        await vm.connect()
        #expect(vm.error != nil && vm.links.count == 1)
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"error":"Docker isn't running"}"# + "\n"), nil) }
        await vm.connect()
        #expect(vm.error == "Docker isn't running" && vm.links.isEmpty)
        StubProtocol.reset { _ in (403, [:], Self.json(#"{"error":"This device can only look"}"#), nil) }
        await vm.connect()
        #expect(vm.error?.contains("only look") == true && !vm.isRunning)
    }

    // Adding an app: planned first, asked for what it needs, then followed to its end; a lost link isn't called a failure.
    @Test @MainActor func addingAnApp() async throws {
        let (api, _) = client()
        var asked: [String] = [], refreshed = 0
        let vm = InstallViewModel(app: "mealie", api: api, authorize: { asked.append($0); return true }, didFinish: { refreshed += 1 })
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":{"ready":true,"start":[],"skips":[{"app":"mealie","reason":"set MEALIE_PASSWORD in .env first"}]}}"#), nil) }
        await vm.read()
        #expect(vm.asks == ["MEALIE_PASSWORD"] && !vm.canInstall && asked.isEmpty)
        await vm.install(name: "Mealie")
        #expect(StubProtocol.requests.count == 1)

        vm.typed["MEALIE_PASSWORD"] = "made-up"
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":{"ready":true,"start":["mealie"],"skips":[]}}"#), nil) }
        await vm.read()
        #expect(vm.canInstall && vm.asks == ["MEALIE_PASSWORD"])
        #expect(try Self.homelabArgs(try #require(StubProtocol.requests.last)) == [.array([.string("mealie")]), .object(["MEALIE_PASSWORD": .string("made-up")])])

        StubProtocol.reset { _ in (200, [:], Self.json(#"{"event":"progress","data":{"step":1,"steps":3,"name":"env","done":false}}"# + "\n" + #"{"result":[{"id":"mealie","name":"Mealie"}]}"# + "\n"), nil) }
        await vm.install(name: "Mealie")
        #expect(StubProtocol.requests.map(\.url.path) == ["/api/call/Install"] && asked == ["Install Mealie."])
        #expect(vm.phase == .done([StartedApp(id: "mealie", name: "Mealie", url: nil, next: nil)]) && vm.typed.isEmpty && refreshed == 1)

        // Cut off on its way: the computer runs it to its end.
        let cut = InstallViewModel(app: "mealie", api: api, authorize: { _ in true }, didFinish: {})
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":{"ready":true,"start":["mealie"]}}"#), nil) }
        await cut.read()
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"event":"progress","data":{"step":1,"steps":3,"name":"env","done":false}}"# + "\n"), nil) }
        await cut.install(name: "Mealie")
        #expect(cut.phase == .carryingOn && cut.error == nil)
    }

    @Test @MainActor func lookingForProblemsNeverApplies() async throws {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":["Would restart immich"]}"#), nil) }
        let (vm, _) = tasks(canChange: true)
        await vm.run(.fix)
        let seen = try #require(StubProtocol.requests.first)
        #expect(seen.url.path == "/api/call/Homelab")
        #expect(try Self.homelabArgs(seen) == [.string("fix"), .string(""), .bool(false)])
        #expect(vm.output?.isPreview == true)

        // Only Fix These applies, and only then.
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":["Restarted immich"]}"#), nil) }
        await vm.run(.fix, apply: true)
        #expect(try Self.homelabArgs(try #require(StubProtocol.requests.first)) == [.string("fix"), .string(""), .bool(true)])
        #expect(vm.output?.isPreview == false)
    }

    @Test @MainActor func updateAllListsFirst() async throws {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":["$ homelab update --all","These 2 apps have updates: Photos, Movies."]}"#), nil) }
        let (vm, _) = tasks(canChange: true)
        await vm.run(.updateAll)
        #expect(try Self.homelabArgs(try #require(StubProtocol.requests.first)) == [.string("update-all"), .string(""), .bool(false)])
        #expect(vm.output?.isPreview == true && vm.output?.title == "Update Apps")
        #expect(HomelabTask.updateAll.applyTitle == "Update All")

        // Only Update All applies.
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":["Updated: Photos, Movies."]}"#), nil) }
        await vm.run(.updateAll, apply: true)
        #expect(try Self.homelabArgs(try #require(StubProtocol.requests.first)) == [.string("update-all"), .string(""), .bool(true)])
        #expect(vm.output?.isPreview == false && vm.output?.title == "Updated")
    }

    // Check Now runs the computer's checks, only from a device that may make changes, and says why when it can't.
    @Test @MainActor func checkNowRunsTheChecks() async throws {
        func actions(canChange: Bool) throws -> AppActionsViewModel {
            let (api, _) = client()
            let device = try JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":\#(canChange),"computer":{"version":"0.68.0","methods":["CheckNow"],"features":[]}}"#.utf8))
            return AppActionsViewModel(api: api, liveEvents: LiveEventManager(api: api), device: { device }, authorize: { _ in false })
        }
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":{"checks":3}}"#), nil) }
        let looker = try actions(canChange: false)
        await looker.checkNow()
        #expect(!looker.canCheckNow && StubProtocol.requests.isEmpty)

        let vm = try actions(canChange: true)
        await vm.checkNow()
        #expect(try #require(StubProtocol.requests.first).url.path == "/api/call/CheckNow")
        #expect(vm.checkError == nil && !vm.isChecking)

        StubProtocol.reset { _ in (500, [:], Self.json(#"{"error":"the checks took too long: try again"}"#), nil) }
        await vm.checkNow()
        #expect(vm.checkError != nil && !vm.isChecking)
    }

    // From a computer that gives plans, Update All is a row per app: read, never applied, until Update All.
    @Test @MainActor func updateAllIsARowPerApp() async throws {
        let before = #"{"result":{"apps":[{"id":"immich","name":"Immich","news":"new","running":"v2.1.0","newest":"v2.2.0","image":"ready"},{"id":"mealie","name":"Mealie","news":"","image":"current"}],"held":[]}}"#
        let after = #"{"result":{"apps":[{"id":"immich","name":"Immich","news":"current","running":"v2.2.0","image":"current"},{"id":"mealie","name":"Mealie","news":"","image":"current"}],"held":[]}}"#
        StubProtocol.reset { _ in (200, [:], Self.json(before), nil) }
        let (api, _) = client()
        let device = try JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":true,"computer":{"version":"0.68.0","methods":["Homelab","UpdatePlan","FixPlan"],"features":[]}}"#.utf8))
        let vm = HomelabTasksViewModel(api: api, device: { device }, authorize: { _ in true }, didFinish: { _ in })
        await vm.run(.updateAll)
        #expect(StubProtocol.requests.map(\.url.path) == ["/api/call/UpdatePlan"])
        #expect(vm.output?.isPreview == true && vm.output?.plan?.rows.map(\.button) == ["Update"] && vm.output?.title == "1 Update Ready")

        StubProtocol.reset { request in
            request.url?.path == "/api/call/Homelab" ? (200, [:], Self.json(#"{"result":null,"log":["Updated: Immich."]}"#), nil) : (200, [:], Self.json(after), nil)
        }
        await vm.run(.updateAll, apply: true)
        #expect(StubProtocol.requests.map(\.url.path) == ["/api/call/Homelab", "/api/call/UpdatePlan"])
        #expect(vm.output?.isPreview == false && vm.output?.plan?.rows.map(\.status) == ["Updated"] && vm.output?.title == "Updated 1 App")

        // An app's own button updates it alone; refused, it says so and offers it again.
        StubProtocol.reset { _ in (200, [:], Self.json(before), nil) }
        await vm.run(.updateAll)
        StubProtocol.reset { _ in (500, [:], Self.json(#"{"error":"exit status 1","log":["no space left on device"]}"#), nil) }
        await vm.update(try #require(vm.output?.plan?.rows.first))
        #expect(StubProtocol.requests.map(\.url.path) == ["/api/call/AppAction"])
        #expect(try Self.homelabArgs(try #require(StubProtocol.requests.first)) == [.string("immich"), .string("update")])
        #expect(vm.output?.title == "1 App Didn't Update" && vm.output?.plan?.rows.first?.button == "Try Again" && vm.output?.lines.contains("no space left on device") == true)
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":["Updated: Immich."]}"#), nil) }
        await vm.update(try #require(vm.output?.plan?.rows.first))
        #expect(vm.output?.title == "Updated 1 App" && vm.output?.isPreview == false && vm.updating == nil && vm.running == nil)
    }

    @Test @MainActor func aLookOnlyDeviceOrARefusedPromptSendsNothing() async {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null}"#), nil) }
        let (lookOnly, _) = tasks(canChange: false)
        await lookOnly.run(.backup)
        let (refused, _) = tasks(canChange: true, allow: false)
        await refused.run(.backup)
        #expect(StubProtocol.requests.isEmpty)
        #expect(refused.running == nil)
    }
}

// App actions, against the same stub.
extension NetworkRuleTests {
    @MainActor
    private func actions(canChange: Bool) -> AppActionsViewModel {
        let (api, _) = client()
        let device = try! JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":\#(canChange)}"#.utf8))
        return AppActionsViewModel(api: api, liveEvents: LiveEventManager(api: api), device: { device }, authorize: { _ in true })
    }

    private static func apps(_ json: String) -> [AppStatus] { try! JSONDecoder.homelab().decode([AppStatus].self, from: Data(json.utf8)) }

    private static func appActions() -> [[JSONValue]] {
        StubProtocol.requests.filter { $0.url.path == "/api/call/AppAction" }.compactMap { try? JSONDecoder().decode([JSONValue].self, from: $0.body) }
    }

    @Test @MainActor func stopWaitsForConfirmation() async {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null,"log":[]}"#), nil) }
        let vm = actions(canChange: true)
        let app = Self.apps(#"[{"id":"immich","name":"Immich","state":"running"}]"#)[0]
        vm.request(.stop, on: app)
        #expect(vm.confirmation?.action == .stop)
        try? await Task.sleep(for: .milliseconds(200))
        #expect(Self.appActions().isEmpty) // nothing sent before confirming
    }

    @Test @MainActor func aRestartAsksFirstWhileSomebodyPlays() async {
        StubProtocol.reset { request in
            (200, [:], Self.json(request.url?.path == "/api/call/Playing" ? #"{"result":2}"# : #"{"result":null,"log":[]}"#), nil)
        }
        let vm = actions(canChange: true)
        let app = Self.apps(#"[{"id":"navidrome","name":"Navidrome","state":"running"}]"#)[0]
        await vm.readPlaying(app)
        #expect(vm.playing["navidrome"] == 2)
        vm.request(.restart, on: app)
        #expect(vm.confirmation?.button == "Restart Navidrome")
        #expect(vm.confirmation?.message == "2 playing now: that stops.")
        vm.confirmation = nil
        vm.request(.stop, on: app)
        #expect(vm.confirmation?.message == "2 playing now: that stops. Navidrome stays stopped until you start it again.")
        #expect(Self.appActions().isEmpty)
    }

    @Test @MainActor func whatPlaysIsAskedOnlyOfAComputerThatSaysIt() async {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":2}"#), nil) }
        let vm = actions(canChange: true)
        let app = Self.apps(#"[{"id":"navidrome","name":"Navidrome","state":"running"}]"#)[0]
        await vm.watchPlaying(app)
        #expect(StubProtocol.requests.isEmpty)
        #expect(vm.playing.isEmpty)
    }

    @Test @MainActor func aLookOnlyDeviceSendsNoAction() async {
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"result":null}"#), nil) }
        let vm = actions(canChange: false)
        let app = Self.apps(#"[{"id":"immich","name":"Immich","state":"running"}]"#)[0]
        await vm.run(.restart, on: app)
        #expect(Self.appActions().isEmpty)
        #expect(vm.available(for: app).isEmpty)
    }

    @Test @MainActor func aGroupStopsAtTheFirstFailure() async {
        StubProtocol.reset { request in
            guard request.url?.path == "/api/call/AppAction" else { return (404, [:], Self.json(#"{"error":"not here"}"#), nil) }
            let body = (try? JSONDecoder().decode([String].self, from: request.httpBody ?? Data())) ?? []
            if body.first == "b" { return (500, [:], Self.json(#"{"error":"exit status 1","log":["no such container"]}"#), nil) }
            return (200, [:], Self.json(#"{"result":null,"log":[]}"#), nil)
        }
        let vm = actions(canChange: true)
        let list = Self.apps(#"[{"id":"a","name":"A","state":"running"},{"id":"b","name":"B","state":"running"},{"id":"c","name":"C","state":"running"}]"#)
        await vm.runGroup(.restart, on: list)
        let sent = Self.appActions().compactMap { args -> String? in if case .string(let id)? = args.first { return id } else { return nil } }
        #expect(sent == ["a", "b"])                  // c is never tried
        #expect(vm.pending["b"]?.failure != nil)     // b says why
        #expect(vm.pending["a"] == nil)
        #expect(!vm.isBusy)
    }
}

// Finances saves, against the same stub.
extension NetworkRuleTests {
    private static let financesView = #"""
    {"result":{"today":"2026-11-05","checking":"chk","start":{"chk":2400},"periods":[],"readOnly":false,
     "plan":{"rev":"r7","people":[],"accounts":[{"id":"chk","name":"Everyday","kind":"checking","balance":2400,"history":[{"date":"2026-10-01","annual":1}]}],
             "payments":[],"cushion":0,"logos":{"chase":"data:image/png;base64,AAAA"},"unknownFutureField":{"kept":true}}}}
    """#

    @MainActor
    private func financesModel() -> FinancesViewModel {
        let (api, _) = client()
        let device = try! JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":false,"finances":"edit"}"#.utf8))
        return FinancesViewModel(api: api, device: { device }, authorize: { _ in true })
    }

    @Test @MainActor func aBalanceGoesBackWithTheWholePlanAndItsRev() async throws {
        StubProtocol.reset { request in
            switch request.url?.path {
            case "/api/call/Finances", "/api/call/SaveFinances": return (200, [:], Self.json(Self.financesView), nil)
            default: return (404, [:], Self.json(#"{"error":"not here"}"#), nil)
            }
        }
        let model = financesModel()
        await model.loadPlan()
        #expect(model.canEdit)
        let account = try #require(model.plan?.plan.accounts.first)
        #expect(await model.setBalance(of: account, to: 2512.5))

        let save = try #require(StubProtocol.requests.first { $0.url.path == "/api/call/SaveFinances" })
        let args = try JSONDecoder().decode([JSONValue].self, from: save.body)
        let sent = try #require(args.first)
        #expect(sent["rev"] == .string("r7"))                                   // the rev it was read at
        #expect(sent["unknownFutureField"] == .object(["kept": .bool(true)]))   // nothing lost
        #expect(sent["logos"] != nil)
        guard case .array(let accounts)? = sent["accounts"] else { Issue.record("no accounts"); return }
        #expect(accounts[0]["balance"] == .number(2512.5))
        #expect(accounts[0]["history"] != nil)
    }

    @Test @MainActor func aStaleSaveIsRefusedAndTheLatestRead() async throws {
        StubProtocol.reset { request in
            switch request.url?.path {
            case "/api/call/Finances": return (200, [:], Self.json(Self.financesView), nil)
            case "/api/call/SaveFinances":
                return (500, [:], Self.json(#"{"error":"Finances were changed on another device after this was read."}"#), nil)
            default: return (404, [:], Self.json(#"{"error":"not here"}"#), nil)
            }
        }
        let model = financesModel()
        await model.loadPlan()
        let account = try #require(model.plan?.plan.accounts.first)
        #expect(await model.setBalance(of: account, to: 1) == false)
        #expect(model.saveError?.contains("another device") == true)
        // Read again after the refusal: the latest, not this device's stale copy.
        #expect(StubProtocol.requests.filter { $0.url.path == "/api/call/Finances" }.count == 2)
    }
}

// Away from home through the tunnel (ADR-0023): the phone agrees a key at
// pairing, and a read that can't reach home goes out sealed, with the
// household's service token; an answer from home, even a refusal, never
// sends it out.
extension NetworkRuleTests {
    private static let awayURL = "https://homelab-away.example.com/api/tunnel"

    @Test func pairingAgreesTheKeyForAwayFromHome() async throws {
        let endpoint = try ServerEndpoint.parse(Self.origin).endpoint
        let code = try #require(PairingCode("ABCD2345"))
        let computer = Curve25519.KeyAgreement.PrivateKey()
        let computerPublic = computer.publicKey.rawRepresentation.base64EncodedString()
        StubProtocol.reset { _ in
            (200, [:], Self.json(#"{"token":"\#(Self.token)","device":{"id":"abc123","name":"Phone","canChange":false},"tunnelKey":"\#(computerPublic)","away":{"url":"\#(Self.awayURL)","clientId":"client-1.access","clientSecret":"secret-1"}}"#), nil)
        }
        let (api, store) = client(paired: false)
        _ = try await api.pair(code: code, deviceName: "Phone", at: endpoint)
        let body = try JSONDecoder().decode([String: JSONValue].self, from: try #require(StubProtocol.requests.first).body)
        guard case .string(let sent) = body["key"] else { Issue.record("no key sent"); return }
        let phonePublic = try #require(Data(base64Encoded: sent))
        // The computer's side of the agreement gives the key the phone kept.
        let expected = try TunnelSeal.key(phone: computer, computer: phonePublic, deviceID: "abc123")
        let away = try #require(try store.loadCredential()?.away)
        #expect(away.key == expected.withUnsafeBytes { Data($0) })
        #expect(away.url.absoluteString == Self.awayURL && away.clientID == "client-1.access" && away.clientSecret == "secret-1")
    }

    @Test func aWallScreenSendsNoKeyAndKeepsNoWayOut() async throws {
        let endpoint = try ServerEndpoint.parse(Self.origin).endpoint
        let code = try #require(PairingCode("ABCD2345"))
        StubProtocol.reset { _ in (200, [:], Self.json(#"{"token":"\#(Self.token)","device":{"id":"abc123","name":"Hall","canChange":false}}"#), nil) }
        let (api, store) = client(paired: false)
        _ = try await api.pair(code: code, deviceName: "Hall", at: endpoint, kiosk: true)
        let body = try JSONDecoder().decode([String: JSONValue].self, from: try #require(StubProtocol.requests.first).body)
        #expect(body["key"] == nil)
        #expect(try store.loadCredential()?.away == nil)
    }

    /// A phone paired with a way out, and the key the computer shares.
    private func awayClient() throws -> (APIClient, SymmetricKey) {
        let key = SymmetricKey(size: .bits256)
        let away = try #require(AwayCredential.make(key: key.withUnsafeBytes { Data($0) }, url: Self.awayURL, clientID: "client-1.access", clientSecret: "secret-1"))
        let store = FakeCredentialStore(DeviceCredential(endpoint: try ServerEndpoint.parse(Self.origin).endpoint, token: Self.token,
                                                         deviceID: "abc123", deviceName: "Test", pairedAt: Date(), away: away))
        return (APIClient(keychain: store, protocolClasses: [StubProtocol.self]), key)
    }

    /// The computer's answer through the tunnel: the request opened with
    /// key, checked, and `result` sealed back, bound to it.
    private static func tunnelAnswer(_ request: URLRequest, key: SymmetricKey, result: String) -> StubProtocol.Answer {
        guard request.value(forHTTPHeaderField: "CF-Access-Client-Id") == "client-1.access",
              request.value(forHTTPHeaderField: "CF-Access-Client-Secret") == "secret-1",
              request.value(forHTTPHeaderField: "Authorization") == nil,
              let body = request.httpBody,
              let sealed = try? JSONDecoder().decode([String: String].self, from: body),
              sealed["device"] == "abc123", let nonce = sealed["nonce"], let box = sealed["box"],
              let n = Data(base64Encoded: nonce), let b = Data(base64Encoded: box),
              let plain = try? TunnelSeal.open(b, nonce: n, key: key, ad: TunnelSeal.requestAD(deviceID: "abc123")),
              let ask = try? JSONDecoder().decode([String: JSONValue].self, from: plain),
              ask["token"] == .string(token), ask["method"] == .string("Status")
        else { return (403, [:], Data(), nil) }
        let answer = Data(#"{"status":200,"result":\#(result)}"#.utf8)
        guard let out = try? TunnelSeal.seal(answer, key: key, ad: TunnelSeal.answerAD(deviceID: "abc123", requestNonce: nonce)) else { return (500, [:], Data(), nil) }
        let reply = #"{"nonce":"\#(out.nonce.base64EncodedString())","box":"\#(out.box.base64EncodedString())"}"#
        return (200, [:], Data(reply.utf8), nil)
    }

    @Test func aReadThatCannotReachHomeGoesThroughTheTunnel() async throws {
        let (api, key) = try awayClient()
        let status = #"{"apps":[{"id":"immich","name":"Immich","state":"running"}],"missing":0,"unmatched":0,"savings":0}"#
        StubProtocol.reset(unreachable: ["mac.tail1234.ts.net"]) { request in
            request.url?.host == "homelab-away.example.com" ? Self.tunnelAnswer(request, key: key, result: status) : (500, [:], Data(), nil)
        }
        let answer = try await api.status()
        #expect(answer.apps.first?.id == "immich")
        let tunnel = try #require(StubProtocol.requests.first)
        #expect(tunnel.url.absoluteString == Self.awayURL)
        // The device token went only inside the sealed box.
        #expect(tunnel.authorization == nil && !String(decoding: tunnel.body, as: UTF8.self).contains(Self.token))
    }

    /// Home answering `status`, as the companion does at home.
    private static func homeAnswer(_ status: String) -> @Sendable (URLRequest) -> StubProtocol.Answer {
        { request in
            request.url?.host == "mac.tail1234.ts.net" ? (200, [:], json(#"{"result":\#(status)}"#), nil) : (500, [:], Data(), nil)
        }
    }

    @Test func afterTheTunnelAnsweredItGoesFirstForAWhile() async throws {
        let (api, key) = try awayClient()
        let status = #"{"apps":[{"id":"immich","name":"Immich","state":"running"}],"missing":0,"unmatched":0,"savings":0}"#
        StubProtocol.reset(unreachable: ["mac.tail1234.ts.net"]) { request in
            request.url?.host == "homelab-away.example.com" ? Self.tunnelAnswer(request, key: key, result: status) : (500, [:], Data(), nil)
        }
        _ = try await api.status()
        // Home could answer now, but the network didn't change: the tunnel is asked.
        StubProtocol.reset { request in
            request.url?.host == "homelab-away.example.com" ? Self.tunnelAnswer(request, key: key, result: status) : Self.homeAnswer(status)(request)
        }
        _ = try await api.status()
        #expect(StubProtocol.requests.map(\.url.host) == ["homelab-away.example.com"])
    }

    @Test func aNetworkChangeTriesHomeFirstAgain() async throws {
        let (api, key) = try awayClient()
        let status = #"{"apps":[{"id":"immich","name":"Immich","state":"running"}],"missing":0,"unmatched":0,"savings":0}"#
        StubProtocol.reset(unreachable: ["mac.tail1234.ts.net"]) { request in
            request.url?.host == "homelab-away.example.com" ? Self.tunnelAnswer(request, key: key, result: status) : (500, [:], Data(), nil)
        }
        _ = try await api.status()
        // Back on the home Wi-Fi: the phone notices, and home is asked first.
        StubProtocol.reset(Self.homeAnswer(status))
        await api.networkChanged()
        let answer = try await api.status()
        #expect(answer.apps.first?.id == "immich")
        #expect(StubProtocol.requests.map(\.url.host) == ["mac.tail1234.ts.net"])
    }

    @Test func onlyAChangeOfNetworkCounts() {
        let wifi = NetworkKind(reachable: true, wifi: true, cellular: false, wired: false, other: false)
        let cellular = NetworkKind(reachable: true, wifi: false, cellular: true, wired: false, other: false)
        let vpnOnWifi = NetworkKind(reachable: true, wifi: true, cellular: false, wired: false, other: true)
        #expect(NetworkKind.isChange(from: nil, to: wifi) == false) // the first reading
        #expect(NetworkKind.isChange(from: wifi, to: wifi) == false)
        #expect(NetworkKind.isChange(from: wifi, to: cellular))
        #expect(NetworkKind.isChange(from: wifi, to: vpnOnWifi)) // Proton VPN coming on
        #expect(NetworkKind.isChange(from: cellular, to: NetworkKind(reachable: false, wifi: false, cellular: false, wired: false, other: false)))
    }

    @Test func anAnswerFromHomeNeverGoesOut() async throws {
        let (api, _) = try awayClient()
        StubProtocol.reset { _ in (403, [:], Self.json(#"{"error":"this phone can look but not change anything"}"#), nil) }
        await #expect(throws: APIError.self) { _ = try await api.status() }
        #expect(StubProtocol.requests.allSatisfy { $0.url.host != "homelab-away.example.com" })
    }

    @Test func aChangedAnswerThroughTheTunnelIsRefused() async throws {
        let (api, key) = try awayClient()
        StubProtocol.reset(unreachable: ["mac.tail1234.ts.net"]) { request in
            guard request.url?.host == "homelab-away.example.com" else { return (500, [:], Data(), nil) }
            var answer = Self.tunnelAnswer(request, key: key, result: "null")
            // The box, sealed for another request.
            answer.2 = Data(#"{"nonce":"MzMzMzMzMzMzMzMz","box":"AAAAAAAAAAAAAAAAAAAAAA=="}"#.utf8)
            return answer
        }
        await #expect(throws: APIError.invalidResponse) { _ = try await api.status() }
    }

    @Test func onlyATunnelAddressIsKept() {
        let key = Data(repeating: 1, count: 32)
        #expect(AwayCredential.make(key: key, url: Self.awayURL, clientID: "a", clientSecret: "b") != nil)
        #expect(AwayCredential.make(key: key, url: "http://homelab-away.example.com/api/tunnel", clientID: "a", clientSecret: "b") == nil)
        #expect(AwayCredential.make(key: key, url: "https://homelab-away.example.com/api/call/Status", clientID: "a", clientSecret: "b") == nil)
        #expect(AwayCredential.make(key: key, url: "https://user@homelab-away.example.com/api/tunnel", clientID: "a", clientSecret: "b") == nil)
        #expect(AwayCredential.make(key: Data(repeating: 1, count: 16), url: Self.awayURL, clientID: "a", clientSecret: "b") == nil)
    }
}

// Away mode (ADR-0023): only a phone given the way out keeps the apps on
// the internet, each is asked at its own address with nothing of the
// homelab's, and Status knows when nothing answers at all.
extension NetworkRuleTests {
    private static let awayApps = [AwayApp(id: "immich", name: "Immich", address: URL(string: "https://photos.example.com")!)]

    /// A phone paired with the way out.
    private func awayStore() throws -> FakeCredentialStore {
        let away = try #require(AwayCredential.make(key: Data(repeating: 7, count: 32), url: Self.awayURL, clientID: "client-1.access", clientSecret: "secret-1"))
        return FakeCredentialStore(DeviceCredential(endpoint: try ServerEndpoint.parse(Self.origin).endpoint, token: Self.token,
                                                    deviceID: "abc123", deviceName: "Test", pairedAt: Date(), away: away))
    }

    @Test func onlyAPhoneWithTheWayOutKeepsAppsForAwayMode() async throws {
        let (home, homeStore) = client()
        await home.rememberAwayApps(Self.awayApps)
        #expect(try homeStore.loadAwayApps().isEmpty)
        #expect(await home.awayApps().isEmpty)

        let store = try awayStore()
        let api = APIClient(keychain: store, protocolClasses: [StubProtocol.self])
        await api.rememberAwayApps(Self.awayApps)
        #expect(await api.awayApps() == Self.awayApps)
    }

    @Test func eachAppIsAskedAtItsOwnAddressWithNothingOfTheHomelabs() async throws {
        let api = APIClient(keychain: try awayStore(), protocolClasses: [StubProtocol.self])
        let apps = Self.awayApps + [AwayApp(id: "audiobookshelf", name: "Audiobookshelf", address: URL(string: "https://books.example.com")!)]
        StubProtocol.reset(unreachable: ["books.example.com"]) { request in
            request.url?.host == "photos.example.com" ? (401, [:], Data(), nil) : (500, [:], Data(), nil)
        }
        let answers = await api.awayAnswers(apps)
        #expect(answers == ["immich": true, "audiobookshelf": false])
        let asked = try #require(StubProtocol.requests.first)
        #expect(asked.url.host == "photos.example.com" && asked.method == "HEAD" && asked.authorization == nil)
    }

    @Test @MainActor func statusKnowsWhenNothingAnswers() async throws {
        let api = APIClient(keychain: try awayStore(), protocolClasses: [StubProtocol.self])
        let live = LiveEventManager(api: api)
        StubProtocol.reset(unreachable: ["mac.tail1234.ts.net", "homelab-away.example.com"]) { _ in (500, [:], Data(), nil) }
        await live.refreshNow()
        #expect(live.cannotReach)
        // The computer answering, even with an error, isn't Away mode.
        StubProtocol.reset { _ in (500, [:], Self.json(#"{"error":"busy"}"#), nil) }
        await live.refreshNow()
        #expect(!live.cannotReach)
    }
}

// What the computer can do (unison-handoff.md section 4): a call the
// computer says it doesn't answer isn't sent; the phone says to update the
// computer instead. A computer older than that says nothing, and every call
// goes as before.
extension NetworkRuleTests {
    @Test func aCallTheComputerLacksSaysToUpdateItAndIsNotSent() async throws {
        let (api, _) = client()
        StubProtocol.reset { request in
            switch request.url?.path {
            case "/api/me": (200, [:], Self.json(#"{"id":"abc123","name":"Test","canChange":true,"computer":{"version":"0.27.9","methods":["Status"],"features":["tunnel"]}}"#), nil)
            default: (200, [:], Self.json(#"{"result":{"apps":[],"missing":0,"unmatched":0,"savings":0}}"#), nil)
            }
        }
        _ = try await api.me()
        await #expect(throws: APIError.computerTooOld(version: "0.27.9")) {
            _ = try await api.call("Catalog", as: JSONValue.self)
        }
        #expect(!StubProtocol.requests.contains { $0.url.path == "/api/call/Catalog" })
        _ = try await api.status()
        #expect(StubProtocol.requests.contains { $0.url.path == "/api/call/Status" })
        #expect(APIError.computerTooOld(version: "0.27.9").errorDescription == "Update Homelab Wizard on the computer to use this: it has 0.27.9.")
    }

    @Test func aComputerThatSaysNothingIsAskedEverything() async throws {
        let (api, _) = client()
        StubProtocol.reset { request in
            request.url?.path == "/api/me"
                ? (200, [:], Self.json(#"{"id":"abc123","name":"Test","canChange":true}"#), nil)
                : (200, [:], Self.json(#"{"result":null}"#), nil)
        }
        _ = try await api.me()
        _ = try await api.call("Catalog", as: JSONValue.self)
        #expect(StubProtocol.requests.contains { $0.url.path == "/api/call/Catalog" })
    }
}

// What the computer can do, on screen: what it doesn't answer isn't
// offered, and an app's page says to update the computer; one that says
// nothing about itself is offered everything, as before.
extension NetworkRuleTests {
    @MainActor
    private func actions(computer: String?) -> AppActionsViewModel {
        let (api, _) = client()
        let extra = computer.map { #","computer":\#($0)"# } ?? ""
        let device = try! JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":true\#(extra)}"#.utf8))
        return AppActionsViewModel(api: api, liveEvents: LiveEventManager(api: api), device: { device }, authorize: { _ in true })
    }

    @Test @MainActor func whatTheComputerLacksIsNotOffered() {
        let app = Self.apps(#"[{"id":"immich","name":"Immich","state":"running"}]"#)[0]
        let old = actions(computer: #"{"version":"0.27.9","methods":["Status","Logs"],"features":[]}"#)
        #expect(old.available(for: app).isEmpty && !old.canChangeApps)
        #expect(!old.canStopForAWhile && old.settings(for: app).isEmpty)
        #expect(old.updateHint(for: app) == "Update Homelab Wizard on the computer to start and stop apps from here: it has 0.27.9.")
        #expect(old.lookOnlyHint(for: app) == nil) // it may change; the computer can't yet

        let new = actions(computer: #"{"version":"0.28.0","methods":["AppAction","SetAppSetting","StopUntil"],"features":[]}"#)
        #expect(new.available(for: app).contains(.stop) && new.canStopForAWhile && !new.settings(for: app).isEmpty)
        #expect(new.updateHint(for: app) == nil)

        let silent = actions(computer: nil)
        #expect(silent.available(for: app).contains(.restart) && silent.canStopForAWhile && !silent.settings(for: app).isEmpty)
        #expect(silent.updateHint(for: app) == nil)
    }

    // Home only: the switch only where the computer says it takes "away".
    @Test @MainActor func reachOnlyWhereTheComputerTakesIt() {
        let app = Self.apps(#"[{"id":"paperless","name":"Paperless-ngx","state":"running","reach":"home"}]"#)[0]
        let without = actions(computer: #"{"version":"0.28.0","methods":["SetAppSetting"],"features":["tunnel"]}"#)
        #expect(!without.settings(for: app).contains(.away) && without.settings(for: app).contains(.alerts))
        let with = actions(computer: #"{"version":"0.29.0","methods":["SetAppSetting"],"features":["tunnel","away"]}"#)
        #expect(with.settings(for: app).last == .away)
        #expect(!actions(computer: nil).settings(for: app).contains(.away))
    }
}

// What was done: the phone asks the computer's record for one
// app's, or everything matching a search, and reads its lines as Go sends them.
extension NetworkRuleTests {
    @Test func historyAsksForOneAppsOrASearchAndReadsTheLines() async throws {
        let (api, _) = client()
        StubProtocol.reset { _ in
            (200, [:], Self.json(#"{"result":[{"id":5,"at":"2026-11-09T21:00:00.123456789Z","kind":"heal","app":"immich","who":"the watchdog","text":"Restarted Immich: it stopped answering"},{"id":4,"at":"0001-01-01T00:00:00Z","kind":"settings","who":"Sam's iPhone","text":"Changed settings: QUIET_HOURS"}]}"#), nil)
        }
        let entries = try await api.history(appID: "immich")
        #expect(entries.count == 2 && entries[0].text == "Restarted Immich: it stopped answering" && entries[0].byWho == "by the watchdog")
        #expect(entries[0].at != nil && entries[1].at == nil && entries[1].app.isEmpty)
        let asked = try #require(StubProtocol.requests.first)
        #expect(asked.url.path == "/api/call/History")
        #expect(try JSONDecoder().decode([JSONValue].self, from: asked.body) == [.string("immich"), .string(""), .number(0)])

        _ = try await api.history(search: "  iphone  ")
        let searched = try #require(StubProtocol.requests.last)
        #expect(try JSONDecoder().decode([JSONValue].self, from: searched.body) == [.string(""), .string("iphone"), .number(0)])

        await #expect(throws: APIError.invalidAppID) { _ = try await api.history(appID: "../etc") }
    }
}

// A stopped app on the phone (For Account 2): a device
// allowed changes is offered Start, one that only looks is told to start it
// from the computer, and a running app is offered neither. As on the
// computer's page for a phone (`.lookonly` in web/src/status/AppList.tsx).
extension NetworkRuleTests {
    @Test @MainActor func aStoppedAppSaysWhatToDo() {
        let apps = Self.apps(#"[{"id":"mealie","name":"Mealie","state":"stopped"},{"id":"immich","name":"Immich","state":"running"}]"#)
        let may = actions(canChange: true), looks = actions(canChange: false)
        #expect(may.stoppedOffer(for: apps[0]) == .start)
        #expect(looks.stoppedOffer(for: apps[0]) == .fromComputer)
        #expect(AppActionsViewModel.StoppedOffer.fromComputer.words == "Start it from the computer")
        #expect(may.stoppedOffer(for: apps[1]) == nil && looks.stoppedOffer(for: apps[1]) == nil)
        // Allowed changes, but the computer can't start apps from a phone yet: its page says to update it instead.
        let old = actions(computer: #"{"version":"0.27.9","methods":["Status","Logs"],"features":[]}"#)
        #expect(old.stoppedOffer(for: apps[0]) == nil && old.updateHint(for: apps[0]) != nil)
    }
}

// A member's private Finances (2E step 4c): on her own phone, the plain
// calls aren't sent once the computer keeps hers sealed; they show locked
// until her passphrase (or code, or Face ID) opens them, and lock again.
// The envelope is the page's own (PrivateSealVectors.json, made up).
extension NetworkRuleTests {
    @MainActor
    private func memberModel() throws -> FinancesViewModel {
        let (api, _) = client()
        let device = try JSONDecoder().decode(DeviceInfo.self, from: Data(#"{"id":"abc123","name":"Test","canChange":true,"finances":"edit","person":"anna","personName":"Anna"}"#.utf8))
        let file = FileManager.default.temporaryDirectory.appendingPathComponent("private-\(UUID().uuidString).sealed")
        return FinancesViewModel(api: api, device: { device }, authorize: { _ in true },
                                 offline: OfflineFinances(file: file, key: { nil }),
                                 privateKey: PrivateFinancesKey(service: "test.private-finances.\(UUID().uuidString)"))
    }

    @Test @MainActor func aMembersPrivateFinancesOpenOnlyWithWhatIsHers() async throws {
        let url = try #require(Bundle.module.url(forResource: "PrivateSealVectors", withExtension: "json"))
        let vectors = try JSONDecoder().decode(JSONValue.self, from: Data(contentsOf: url))
        guard case .object(var envelope)? = vectors["byPassphrase"], case .string(let passphrase)? = vectors["passphrase"] else {
            Issue.record("no envelope in the vectors")
            return
        }
        envelope["rev"] = .string("s1")
        let sealed = String(decoding: try JSONEncoder().encode(JSONValue.object(["result": .object(envelope)])), as: UTF8.self)
        StubProtocol.reset { request in
            switch request.url?.path {
            case "/api/call/FinancesSealed": return (200, [:], Self.json(sealed), nil)
            case "/api/call/Finances", "/api/call/FinancesLedger", "/api/call/FinancesWall":
                return (500, [:], Self.json(#"{"error":"your Finances are private: they open on your own phone, with Face ID or your recovery code, not from the computer"}"#), nil)
            case "/api/call/FinancesShared": return (200, [:], Self.json(#"{"result":{"currency":"USD","shares":[]}}"#), nil)
            default: return (404, [:], Self.json(#"{"error":"not here"}"#), nil)
            }
        }
        let model = try memberModel()
        await model.loadPlan()
        #expect(model.privacy == .locked)
        #expect(model.plan == nil && model.planError == nil)
        #expect(model.opensByPassphrase)
        #expect(!model.faceIDOpens)

        #expect(await model.unlockPrivate(passphrase: "not the passphrase at all", keepForFaceID: false) == false)
        #expect(model.privateError?.contains("passphrase") == true)
        #expect(model.privacy == .locked)

        #expect(await model.unlockPrivate(passphrase: passphrase, keepForFaceID: false))
        #expect(model.privacy == .open && model.privateError == nil)
        if FinanceProjection.available {
            #expect(model.plan?.plan.accounts.first?.name == "Checking")
            #expect(model.canEdit)
        }

        model.lockPrivate()
        #expect(model.privacy == .locked)
        #expect(model.plan == nil && model.ledger == nil)

        // The money card isn't one: the computer can't sum hers up, and says nothing about it.
        await model.load()
        #expect(model.money == nil && model.error == nil)
        // Her plain Finances were never asked for: the computer keeps none.
        #expect(!StubProtocol.requests.contains { $0.url.path == "/api/call/Finances" || $0.url.path == "/api/call/FinancesLedger" })
    }

    @Test func thePrivateRefusalIsKnown() {
        #expect(FinancesViewModel.isPrivateRefusal(.server(status: 500, message: "your Finances are private: they open on your own phone")))
        #expect(!FinancesViewModel.isPrivateRefusal(.server(status: 500, message: "Finances were changed on another device")))
        #expect(!FinancesViewModel.isPrivateRefusal(.forbidden("this phone cannot see Finances")))
        #expect(FinancesViewModel.words(PrivateFinances.Problem.changed)?.contains("another of your devices") == true)
        #expect(FinancesViewModel.words(PrivateSeal.Problem.wrongCode)?.contains("recovery code") == true)
    }
}

// Make Them Private… and Turn Privacy Off… from her phone: only what the
// computer can't open is sent while they're private; turned off, her plan
// and ledger go back to it plain, and its plain Finances are read again.
extension NetworkRuleTests {
    @Test @MainActor func herFinancesAreMadePrivateAndPlainAgainFromHerPhone() async throws {
        StubProtocol.reset { request in
            switch request.url?.path {
            case "/api/call/FinancesSealed": return (200, [:], Self.json(#"{"result":null}"#), nil)
            case "/api/call/Finances": return (200, [:], Self.json(Self.financesView), nil)
            case "/api/call/FinancesLedger":
                return (200, [:], Self.json(#"{"result":{"rev":"l1","transactions":[{"id":"t1","date":"2026-11-02","account":"chk","amount":-9.5,"payee":"Made-up Bakery"}]}}"#), nil)
            case "/api/call/SaveFinancesSealed": return (200, [:], Self.json(#"{"result":{"rev":"s1"}}"#), nil)
            case "/api/call/UnsealFinances": return (200, [:], Self.json(#"{"result":true}"#), nil)
            case "/api/call/FinancesShared", "/api/call/FinancesWall": return (200, [:], Self.json(#"{"result":null}"#), nil)
            default: return (404, [:], Self.json(#"{"error":"not here"}"#), nil)
            }
        }
        let model = try memberModel()
        await model.loadPlan()
        await model.loadLedger()
        #expect(model.privacy == .plain)
        #expect(model.canMakePrivate)

        #expect(await model.makePrivate(code: PrivateSeal.newCode(), passphrase: "a made-up passphrase", keepForFaceID: false))
        #expect(model.privacy == .open)
        let sent = try #require(StubProtocol.requests.first { $0.url.path == "/api/call/SaveFinancesSealed" })
        let body = String(decoding: sent.body, as: UTF8.self)
        #expect(body.hasPrefix(#"["new","#), "turned on as new")
        for plain in ["Everyday", "Made-up Bakery", "unknownFutureField"] {
            #expect(!body.contains(plain), "\(plain) went to the computer readable")
        }
        #expect(!model.canMakePrivate)
        #expect(model.ledger?.transactions.first?.payee == "Made-up Bakery", "hers, opened on the phone")

        #expect(await model.turnPrivacyOff())
        #expect(model.privacy == .plain)
        let off = try #require(StubProtocol.requests.first { $0.url.path == "/api/call/UnsealFinances" })
        let args = try JSONDecoder().decode([JSONValue].self, from: off.body)
        #expect(args.first == .string("s1"), "built on the rev it was saved at")
        #expect(args.count == 3 && args[1]["accounts"] != nil && args[2]["transactions"] != nil)
        #expect(args[1]["rev"] == nil, "her plan without a rev of its own")
        #expect(model.plan?.plan.accounts.first?.name == "Everyday", "the plain Finances, read again")
    }
}
