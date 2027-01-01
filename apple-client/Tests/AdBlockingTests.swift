import Foundation
import Testing
@testable import HomelabClient

/// AdGuard Home's page › Ad Blocking: each answer the computer can give
/// (core.Blocking), and the pauses it takes (core.Pauses).
@Suite("Ad blocking")
struct AdBlockingTests {
    private func read(_ json: String) throws -> AdBlocking {
        try JSONDecoder.homelab().decode(AdBlocking.self, from: Data(json.utf8))
    }

    @Test func everyAnswerIsRead() throws {
        #expect(try read(#"{"on":true}"#).state == .on)
        #expect(try read(#"{"on":false}"#).state == .off)
        #expect(try read(#"{"on":false,"until":"2027-01-01T04:00:00Z"}"#).state == .paused(until: Date(timeIntervalSince1970: 1_798_776_000)))
        #expect(try read(#"{"on":false,"problem":"signin"}"#).state == .refusedSignIn)
        #expect(try read(#"{"on":false,"problem":"silent"}"#).state == .silent)
    }

    @Test func aPauseWithNoReadableEndIsNotCalledOff() {
        #expect(throws: DecodingError.self) { try read(#"{"on":false,"until":"soon"}"#) }
    }

    @Test func theStateIsAWordAndNoneWhenUnknown() throws {
        #expect(try read(#"{"on":true}"#).word == "On")
        #expect(try read(#"{"on":false}"#).word == "Off")
        #expect(try read(#"{"on":false,"problem":"silent"}"#).word == nil)
    }

    @Test func everyPauseIsOneTheComputerTakes() {
        #expect(AdPause.allCases.map(\.rawValue) == [5, 30, 60])
        #expect(AdPause.allCases.map(\.title) == ["5 min", "30 min", "1 hour"])
    }
}
