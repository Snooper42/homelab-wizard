import Foundation
import Testing
@testable import HomelabClient

// Status › Subscriptions: each paid service once, Library services apart, as the computer's.
@Suite("Subscriptions")
struct SubscriptionsTests {
    private let catalog: AppCatalog = {
        try! JSONDecoder.homelab().decode(AppCatalog.self, from: Data(#"""
        {"categories":[{"id":"security","label":"Security"},{"id":"media","label":"Media"},{"id":"documents","label":"Documents"},{"id":"cloud","label":"Cloud & Files"}],
         "apps":[{"id":"vaultwarden","name":"Vaultwarden","category":"security"},{"id":"crowdsec","name":"CrowdSec","category":"security"},
                 {"id":"navidrome","name":"Navidrome","category":"media"},{"id":"feishin","name":"Feishin","category":"media"},
                 {"id":"paperless-ngx","name":"Paperless-ngx","category":"documents"},{"id":"nextcloud","name":"Nextcloud","category":"cloud"},
                 {"id":"filebrowser","name":"File Browser","category":"cloud"}]}
        """#.utf8))
    }()

    private let offers = [
        SubscriptionOffer(apps: ["vaultwarden"], replaces: "1Password Families", kind: "Direct", monthly: 4.99, annual: 59.88),
        // Two rows for one service: counted once, its apps together, the counted row's price.
        SubscriptionOffer(apps: ["crowdsec"], replaces: "Cloudflare Pro", kind: "Equivalent", monthly: 25, annual: 240, counted: true),
        SubscriptionOffer(apps: ["vaultwarden"], replaces: "Cloudflare Pro (WAF)", kind: "Equivalent", monthly: 20, annual: 200, counted: false),
        SubscriptionOffer(apps: ["navidrome"], replaces: "Spotify Premium Family", kind: "Library", monthly: 21.99, annual: 263.88),
        SubscriptionOffer(apps: ["feishin"], replaces: "Spotify Premium Family", kind: "Library", monthly: 21.99, annual: 263.88),
        // Priced only by the year: a twelfth a month.
        SubscriptionOffer(apps: ["paperless-ngx"], replaces: "Evernote Advanced", kind: "Direct", monthly: 0, annual: 249.99),
        // Not run: could be, with both its apps.
        SubscriptionOffer(apps: ["filebrowser", "nextcloud"], replaces: "Dropbox Plus", kind: "Equivalent", monthly: 9.99, annual: 119.88),
    ]

    @Test func eachServiceOnceLibraryApart() {
        let s = SubscriptionsSummary.from(offers: offers, running: ["vaultwarden", "crowdsec", "navidrome", "feishin", "paperless-ngx"], catalog: catalog)
        #expect(s.now.map(\.service) == ["Spotify Premium Family", "Evernote Advanced", "Cloudflare Pro", "1Password Families"])
        let cloudflare = s.now.first { $0.service == "Cloudflare Pro" }
        #expect(cloudflare?.annual == 240 && cloudflare?.apps == ["crowdsec", "vaultwarden"])
        #expect(s.now.first?.apps == ["navidrome", "feishin"])
        // Library apart from the total.
        #expect(s.counted == 3 && abs(s.year - (59.88 + 240 + 249.99)) < 0.001)
        #expect(abs(s.month - (4.99 + 25 + 249.99 / 12)) < 0.001)
        // Spotify is still a tile, just not in the total.
        #expect(s.now.contains { $0.service == "Spotify Premium Family" })
        #expect(s.lead == "$550 a year · $50.82 a month")
        #expect(s.more.map(\.service) == ["Dropbox Plus"] && s.could == 119.88)
        // Where it comes from: Security (CrowdSec and Vaultwarden) first, then Documents.
        #expect(s.parts.map(\.label) == ["Security", "Documents"])
    }

    @Test func nothingRunYet() {
        let s = SubscriptionsSummary.from(offers: offers, running: [], catalog: catalog)
        #expect(s.now.isEmpty && s.year == 0 && s.parts.isEmpty)
        // A service once even among the ones that could be.
        #expect(s.more.filter { $0.service == "Spotify Premium Family" }.count == 1)
        #expect(s.lead == "$0 a year · $0.00 a month")
    }

    // Free software: what's ticked counts in the total, Adobe's never more than all of Creative Cloud, and only an https
    // source opens.
    @Test func freeSoftwareCountsWhatYouUse() throws {
        let free = try JSONDecoder.homelab().decode([FreeOffer].self, from: Data(#"""
        [{"replaces":"Photoshop and Lightroom","group":"Adobe","monthly":19.99,"annual":239.88,"used":true,"apps":[{"name":"GIMP","url":"https://github.com/GNOME/gimp","here":true},{"name":"Odd","url":"javascript:alert(1)"}]},
         {"replaces":"Illustrator","group":"Adobe","annual":275.88,"used":true,"apps":null},
         {"replaces":"InDesign","group":"Adobe","annual":275.88,"used":true},
         {"replaces":"AutoCAD LT","group":"CAD and 3D","annual":540,"used":false}]
        """#.utf8))
        #expect(free[0].apps.map { $0.link != nil } == [true, false] && free[0].apps[0].here && free[1].apps.isEmpty)
        let groups = FreeOffer.groups(free)
        #expect(groups.map(\.label) == ["Adobe", "CAD and 3D"] && groups.map(\.year) == [779.88, 0])
        let s = SubscriptionsSummary.from(offers: offers, running: ["vaultwarden"], catalog: catalog)
        let all = s.adding(free: free)
        #expect(abs(all.year - s.year - 779.88) < 0.001 && abs(all.month - s.month - 779.88 / 12) < 0.001)
        #expect(all.parts.map(\.label) == ["Free software", "Security"] && all.now == s.now)
        // None ticked: the page as it was, with no part of nothing.
        #expect(s.adding(free: [free[3]]) == s && s.adding(free: []) == s)
    }

    @Test func theRowsAsTheComputerSendsThem() throws {
        let rows = try JSONDecoder.homelab().decode([SubscriptionOffer].self, from: Data(#"[{"apps":["immich"],"replaces":"Google One 2 TB (photos)","kind":"Equivalent","monthly":9.99,"annual":99.99,"condition":"","counted":true},{"replaces":"Old"}]"#.utf8))
        #expect(rows[0].service == "Google One 2 TB" && rows[0].counted)
        #expect(rows[1].apps.isEmpty && rows[1].annual == 0 && !rows[1].counted)
        #expect(SubscriptionsSummary.money(1457.2) == "$1,457" && SubscriptionsSummary.money(21.99) == "$21.99")
        // A year's sums in whole dollars, small ones too.
        #expect(SubscriptionsSummary.dollars(60) == "$60" && SubscriptionsSummary.dollars(1457.2) == "$1,457" && SubscriptionsSummary.dollars(99.99) == "$100")
    }
}
