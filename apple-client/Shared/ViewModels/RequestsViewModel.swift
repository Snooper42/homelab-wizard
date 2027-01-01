import Foundation
import Observation

/// Requests: what was asked for from any device, and where each stands, kept in step with the computer while it's looked
/// at. Nothing says Requested before the computer wrote it down.
@MainActor
@Observable
final class RequestsViewModel {
    private(set) var list: RequestList?
    /// Why the list couldn't be read, while there is none to show.
    private(set) var error: String?

    /// What a search found, and for which words. The last answer stays while the next one is looked up.
    private(set) var hits: [RequestHit] = []
    private(set) var foundFor: String?
    private(set) var findError: String?

    /// Being asked for, removed or looked for now, and why the last try of one wasn't taken.
    private(set) var busy: Set<RequestKey> = []
    private(set) var failures: [RequestKey: String] = [:]
    /// Asked for on this screen, so it offers Undo.
    private(set) var mine: Set<RequestKey> = []

    let posters: RequestPosters

    @ObservationIgnored private let api: APIClient
    /// Which reading or change went out last, and which was shown, so a late answer can't put back what was.
    @ObservationIgnored private var sent = 0
    @ObservationIgnored private var taken = 0

    /// Between two readings while the page shows. One with nothing new answers in a few bytes.
    static let every = Duration.seconds(4)

    init(api: APIClient) {
        self.api = api
        posters = RequestPosters(api: api)
    }

    var comingCount: Int { list?.rows(in: .coming).count ?? 0 }

    func row(_ key: RequestKey) -> RequestRow? { list?.rows.first { $0.key == key } }

    // MARK: Reading

    /// Reads what changed. One that fails keeps what was shown.
    func read() async {
        sent += 1
        let turn = sent
        do {
            take(try await api.requests(since: list?.version ?? ""), sent: turn)
        } catch {
            guard !Task.isCancelled, list == nil, turn == sent else { return }
            self.error = APIError.from(error).errorDescription
        }
    }

    /// Reads now and every few seconds until the task that asks is cancelled, as its page goes.
    func follow() async {
        while !Task.isCancelled {
            await read()
            try? await Task.sleep(for: Self.every)
        }
    }

    private func take(_ got: RequestList, sent turn: Int) {
        guard turn > taken else { return }
        taken = turn
        error = nil
        if !got.same, got != list { list = got }
    }

    // MARK: Changing

    func ask(_ hit: RequestHit) async {
        if await change(hit.key, { try await self.api.requestsAsk(hit) }) { mine.insert(hit.key) }
    }

    func remove(_ key: RequestKey) async {
        if await change(key, { try await self.api.requestsRemove(key) }) { mine.remove(key) }
    }

    func look(_ key: RequestKey) async {
        _ = await change(key, { try await self.api.requestsLook(key) })
    }

    /// One at a time for each; whether it was taken.
    private func change(_ key: RequestKey, _ call: () async throws -> RequestList) async -> Bool {
        guard !busy.contains(key) else { return false }
        busy.insert(key)
        failures[key] = nil
        defer { busy.remove(key) }
        do {
            let got = try await call()
            // Newer than any reading that went out before it answered.
            sent += 1
            take(got, sent: sent)
            return true
        } catch {
            let apiError = APIError.from(error)
            Log.ui.error("A request's change failed: \(apiError.logName, privacy: .public)")
            failures[key] = apiError.errorDescription
            return false
        }
    }

    // MARK: Finding

    /// Looks `query` up once the typing pauses. Cancelled as the next letter is typed.
    func find(_ query: String) async {
        let words = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !words.isEmpty else {
            hits = []
            foundFor = nil
            findError = nil
            mine = []
            return
        }
        try? await Task.sleep(for: .milliseconds(350))
        guard !Task.isCancelled else { return }
        do {
            let found = try await api.requestsFind(words)
            guard !Task.isCancelled else { return }
            hits = found.hits
            findError = found.trouble?.title
        } catch {
            guard !Task.isCancelled else { return }
            hits = []
            findError = APIError.from(error).errorDescription
        }
        foundFor = words
    }
}

/// The small pictures (`RequestsPoster`), each asked for once its row shows, the last few hundred kept, in memory only.
@MainActor
@Observable
final class RequestPosters {
    private var images: [String: DecodedIcon] = [:]

    @ObservationIgnored private let api: APIClient
    @ObservationIgnored private var asked: Set<String> = []
    @ObservationIgnored private var order: [String] = []

    static let maxKept = 300
    static let pixels = 240

    init(api: APIClient) { self.api = api }

    func image(_ name: String) -> DecodedIcon? { images[name] }

    /// Its row shows. One that doesn't come is asked for again when the row next shows.
    func want(_ name: String) async {
        guard !name.isEmpty, images[name] == nil, asked.insert(name).inserted else { return }
        defer { asked.remove(name) }
        guard let url = try? await api.call("RequestsPoster", [.string(name)], as: String.self),
              let image = await IconDecoder.cover(fromDataURL: url, maxPixels: Self.pixels)
        else { return }
        images[name] = image
        order.append(name)
        if order.count > Self.maxKept { images[order.removeFirst()] = nil }
    }
}

extension APIClient {
    func requests(since version: String) async throws -> RequestList {
        try await call("Requests", [.string(version)], as: RequestList.self)
    }

    func requestsFind(_ query: String) async throws -> RequestsFound {
        try await call("RequestsFind", [.string(query)], as: RequestsFound.self)
    }
}
