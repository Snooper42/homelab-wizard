import Foundation
import Testing
@testable import HomelabClient

/// Settings › Alerts, as the computer answers it and as this app changes it.
@Suite("Alert settings")
struct AlertSettingsTests {
    /// AlertSettings' sample in the contract, which cmd/homelab writes.
    private static func sample() throws -> AlertSettings {
        let url = try #require(Bundle.module.url(forResource: "CompanionContract", withExtension: "json"))
        let whole = try #require(try JSONSerialization.jsonObject(with: Data(contentsOf: url)) as? [String: Any])
        let data = try JSONSerialization.data(withJSONObject: try #require(whole["alertSettings"]))
        return try JSONDecoder.homelab().decode(AlertSettings.self, from: data)
    }

    @Test func itReadsWhatTheComputerAnswers() throws {
        let s = try Self.sample()
        #expect(s.kinds.count == 9 && s.kinds[0].id == "down" && s.kinds[0].serious && !s.kinds[0].canWait)
        #expect(s.quiet == QuietHours("22-7") && s.screen && s.summaryHour == 18 && s.pausedUntil == nil && s.mayChange)
        let updates = try #require(s.kinds.first { $0.id == "updates" })
        #expect(updates.choice.summary && updates.chosen(screen: true) == "Daily Summary" && s.usesSummary)
        #expect(s.devices.count == 1 && s.devices[0].muted == ["weekly"] && s.devices[0].hidesDetails && !s.devices[0].noBadge)
    }

    @Test func aRowSaysWhatWasChosen() throws {
        var kind = try Self.sample().kinds[0]
        #expect(kind.chosen(screen: true) == "On")
        kind.choice.soundOff = true
        #expect(kind.chosen(screen: true) == "Silent")
        kind.choice.phonesOff = true
        #expect(kind.chosen(screen: true) == "Computer Only")
        // Nowhere left to come.
        #expect(kind.chosen(screen: false) == "Off")
        kind.choice.off = true
        #expect(kind.chosen(screen: true) == "Off")
    }

    @Test func quietHoursAreReadAndWrittenAsTheComputerKeepsThem() {
        #expect(QuietHours("13-15").text == "13-15")
        #expect(!QuietHours("off").isOn && QuietHours("off").text == "off")
        // Turned on again: the usual night.
        var off = QuietHours("off")
        off.isOn = true
        #expect(off.text == "22-7")
        #expect(QuietHours("7-7").text == "22-7" && QuietHours("").text == "22-7")
    }

    @Test func whatIsSentNamesEveryChoice() throws {
        var choice = AlertChoice()
        choice.soundOff = true
        let data = try JSONEncoder().encode(choice.json)
        #expect(try JSONDecoder().decode(AlertChoice.self, from: data) == choice)
        let device = try Self.sample().devices[0]
        #expect(device.json["private"] == .bool(true) && device.json["muted"] == .array([.string("weekly")]))
    }
}
