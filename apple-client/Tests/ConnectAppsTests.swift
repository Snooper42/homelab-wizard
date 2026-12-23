import Foundation
import Testing
@testable import HomelabClient

// Connect apps' links, grouped as the computer's sheet groups them.
@Suite("Connect apps")
struct ConnectAppsTests {
    static let links = #"""
    [{"text":"Prowlarr → Sonarr","state":"done","app":"prowlarr","label":"Sonarr"},
     {"text":"Prowlarr → Radarr","state":"already","app":"prowlarr","label":"Radarr"},
     {"text":"Seerr signs in","state":"manual","app":"seerr","label":"Sign-in","fix":"seerr-signin","detail":"its first account needs a Jellyfin administrator"},
     {"text":"Seerr → Sonarr","state":"failed","app":"seerr","label":"Sonarr","blocked":true},
     {"text":"Seerr → Radarr","state":"failed","app":"seerr","label":"Radarr","blocked":true},
     {"text":"qBittorrent's password","state":"failed","app":"qbittorrent","label":"Sign-in","fix":"qbit-password","detail":"it refused QBITTORRENT_PASSWORD","settings":["QBITTORRENT_PASSWORD"]},
     {"text":"A folder of its own","state":"done"},{"text":"Another","state":"done"},{"text":"Later","state":"planned"}]
    """#

    @Test func whatNeedsYouFirst() throws {
        let s = ConnectSummary(try JSONDecoder.homelab().decode([WireLink].self, from: Data(Self.links.utf8)))
        #expect(s.troubles.map(\.app) == ["seerr", "qbittorrent"])
        // The cause, never a link it only holds up.
        #expect(s.troubles[0].cause.fix == "seerr-signin" && s.troubles[0].blocked.map(\.label) == ["Sonarr", "Radarr"])
        #expect(s.troubles.map(\.words) == ["Sign-in needed · 2 links blocked", "Sign in failed"])
        // An app's links under it; a link of no app alone; one still planned is in neither.
        #expect(s.connected.map(\.links.count) == [2, 1, 1] && s.count == 4)
        #expect(s.title(running: false) == "4 connected · 2 need attention" && s.title(running: true) == "4 connected…")
        #expect(ConnectSummary([]).title(running: false).isEmpty)
    }

    @Test func settingsByTheirNames() {
        let label: (String) -> String = { $0 == "QBITTORRENT_PASSWORD" ? "qBittorrent password" : $0 }
        #expect(ConnectSummary.plain("it refused QBITTORRENT_PASSWORD, twice", label: label) == "It refused qBittorrent password, twice")
        #expect(ConnectSummary.plain("an API key", label: label) == "An API key" && ConnectSummary.plain("", label: label).isEmpty)
    }

    @Test func aLineOfAJob() throws {
        func line(_ s: String) throws -> JobLine { try JSONDecoder().decode(JobLine.self, from: Data(s.utf8)) }
        #expect(try line(#"{"event":"link","data":{"text":"x"}}"#) == .event("link", .object(["text": .string("x")])))
        #expect(try line(#"{"result":null}"#) == .result(.null) && line(#"{"error":"no"}"#) == .failed("no"))
        #expect(JSONValue.object(["text": .string("x"), "state": .string("done")]).read(WireLink.self)?.isFine == true)
        #expect(JSONValue.string("x").read(WireLink.self) == nil)
    }
}

// Adding an app from the phone: what the plan asks for, and what it says.
@Suite("Adding an app")
struct InstallPlanTests {
    private func plan(_ s: String) throws -> InstallPlan { try JSONDecoder.homelab().decode(InstallPlan.self, from: Data(s.utf8)) }

    @Test func whatItAsksFor() throws {
        let p = try plan(#"""
        {"ready":true,"start":["gluetun"],"added":{"gluetun":"qbittorrent"},
         "skips":[{"app":"gluetun","reason":"set PROTONVPN_WIREGUARD_PRIVATE_KEY, TZ in .env first"},{"app":"qbittorrent","reason":"set TZ in .env first"},{"app":"x","reason":"it needs DOWNLOADS_ROOT on this machine"},{"app":"y","reason":"needs Gluetun"}],
         "problems":["port 80 is in use"],"memory":{"use":14336,"room":12288}}
        """#)
        #expect(p.asks == ["PROTONVPN_WIREGUARD_PRIVATE_KEY", "TZ"] && !p.starts("qbittorrent") && p.starts("gluetun"))
        #expect(p.why { $0 == "DOWNLOADS_ROOT" ? "Downloads folder" : $0 } == ["Port 80 is in use", "It needs Downloads folder on this machine"])
        #expect(p.tight == "Your apps would use 14 GB of the 12 GB there is for them")
        #expect(InstallPlan.isSecret("PROTONVPN_WIREGUARD_PRIVATE_KEY") && InstallPlan.isSecret("ADMIN_PASSWORD") && !InstallPlan.isSecret("TZ") && !InstallPlan.isSecret("KEYCLOAK_HOST"))
        let bare = try plan("{}")
        #expect(bare.asks.isEmpty && bare.tight == nil && !bare.starts("x") && bare.why { $0 }.isEmpty)
    }

    @Test func itsSteps() throws {
        func step(_ s: String) throws -> InstallStep { try JSONDecoder.homelab().decode(InstallStep.self, from: Data(s.utf8)) }
        let env = try step(#"{"step":1,"steps":4,"name":"env","done":false}"#), start = try step(#"{"step":4,"steps":4,"name":"start","apps":["mealie"],"done":true}"#)
        #expect(env.words { $0 } == "Saving your settings" && start.words { _ in "Mealie" } == "Starting Mealie")
        #expect(env.fraction == 0.2 && start.fraction == 0.8)
    }
}
