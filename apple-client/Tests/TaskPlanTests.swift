import Foundation
import Testing
@testable import HomelabClient

// Update All's and Fix's rows, as the computer's sheets have them.
@Suite("Task plans")
struct TaskPlanTests {
    @Test func anUpdateThatClosesASecurityHoleSaysSoFirst() throws {
        let plan = TaskPlan(try JSONDecoder.homelab().decode(UpdatePlan.self, from: Data(#"{"apps":[{"id":"a","name":"A","image":"ready"},{"id":"b","name":"B","news":"new","running":"1.0","newest":"1.1","image":"ready","fixes":["CVE-1"]},{"id":"c","name":"C","image":"ready","fixes":["CVE-1","CVE-2"]}],"held":[]}"#.utf8)))
        #expect(plan.rows.map(\.id) == ["c", "b", "a"])
        #expect(plan.rows.map(\.detail) == ["Closes 2 critical security holes", "1.0 → 1.1 · Closes a critical security hole", ""])
    }

    private func update(_ json: String) throws -> TaskPlan {
        TaskPlan(try JSONDecoder.homelab().decode(UpdatePlan.self, from: Data(json.utf8)))
    }
    private func fix(_ json: String) throws -> TaskPlan {
        TaskPlan(try JSONDecoder.homelab().decode(FixPlan.self, from: Data(json.utf8)))
    }

    @Test func anUpdateIsWhatTheRegistrySays() throws {
        let p = try update(#"{"apps":[{"id":"a","name":"A","news":"new","running":"1.0","newest":"1.1","image":"ready"},{"id":"b","name":"B","news":"","image":"ready"},{"id":"c","name":"C","news":"new","running":"2.0","newest":"3.0","image":"current"},{"id":"d","name":"D","news":"new","running":"4.0","newest":"4.1"},{"id":"e","name":"E","news":""}],"held":[{"id":"h","name":"Vaultwarden"}]}"#)
        #expect(p.rows.map(\.name) == ["A", "B", "D"])
        #expect(p.rows.map(\.detail) == ["1.0 → 1.1", "", "4.0 → 4.1"])
        #expect(p.rest.map(\.name) == ["E", "C"] && p.rest.map(\.status) == ["Couldn't be checked", "Up to date"])
        // Each has its own button, and one line says what to expect.
        #expect(p.rows.allSatisfy { $0.button == "Update" && $0.status.isEmpty } && p.rest.allSatisfy { $0.button == nil })
        #expect(p.updateTitle == "3 Updates Ready" && p.say == "Each app restarts as it updates")
        #expect(p.restTitle == "1 other app is up to date · 1 couldn't be checked" && p.held == "Updates off: Vaultwarden" && p.canApply)
    }

    @Test func nothingToUpdate() throws {
        let fine = try update(#"{"apps":[{"id":"a","name":"A","news":"current","image":"current"}],"held":[]}"#)
        #expect(fine.rows.isEmpty && fine.clear == "Everything is up to date" && fine.allClear && !fine.canApply && fine.say.isEmpty)
        #expect(fine.updateTitle == "Everything Is Up to Date" && fine.restTitle == "1 app is up to date")
        // Not known is never said to be up to date, and there is no update to press for, as on the computer.
        let unknown = try update(#"{"apps":[{"id":"a","name":"A","news":""}],"held":[]}"#)
        #expect(unknown.updateTitle == "No Updates Found" && unknown.clear == "Some apps couldn't be checked right now" && !unknown.allClear && !unknown.canApply)
    }

    @Test func fixSaysWhatIsWrongAndWhatItDoes() throws {
        let p = try fix(#"{"runtime":true,"items":[{"kind":"down","apps":[{"id":"a","name":"A"}]},{"kind":"changed","apps":[{"id":"b","name":"B"}]},{"kind":"jobs","jobs":["x","y"]},{"kind":"later","apps":[]}]}"#)
        #expect(p.rows.map(\.detail) == ["Not running", "Settings changed", "2 missing"])
        #expect(p.rows.map(\.status) == ["Start", "Restart", "Install"])
        #expect(p.rows.map(\.app) == ["a", "b", nil])
        #expect(try fix(#"{"runtime":false,"items":[]}"#).rows.map(\.name) == ["Containers"])
        let clear = try fix(#"{"runtime":true,"items":[]}"#)
        #expect(clear.clear == "All apps running" && !clear.canApply)
    }

    // Two old containers of one app: the one Docker refused says so, the other is gone.
    @Test func oldContainersAreARowEach() throws {
        func cleanup(_ json: String) throws -> TaskPlan { TaskPlan(try JSONDecoder.homelab().decode(CleanupPlan.self, from: Data(json.utf8))) }
        let one = #"{"name":"photos","image":"immich:v1","app":"immich","appName":"Immich"}"#, two = #"{"name":"photos-old","image":"immich:v0","app":"immich","appName":"Immich"}"#
        let before = try cleanup(#"{"containers":[\#(one),\#(two)]}"#)
        #expect(before.rows.map(\.detail) == ["immich:v1", "immich:v0"] && before.canApply && before.held == "Volumes and folders stay")
        let after = before.after(try cleanup(#"{"containers":[\#(two)]}"#), done: "Removed", not: "Not removed", each: true)
        #expect(after.rows.map(\.status) == ["Removed", "Not removed"])
        let none = try cleanup(#"{"containers":[]}"#)
        #expect(none.clear == "No old containers" && none.held.isEmpty && !none.canApply)
    }

    // Once it has run: a row still in the plan wasn't done.
    @Test func whatBecameOfEach() throws {
        let before = try fix(#"{"runtime":true,"items":[{"kind":"down","apps":[{"id":"a","name":"A"},{"id":"b","name":"B"}]}]}"#)
        let now = try fix(#"{"runtime":true,"items":[{"kind":"down","apps":[{"id":"b","name":"B"}]}]}"#)
        let after = before.after(now, done: "Fixed", not: "Didn't work")
        #expect(after.rows.map(\.status) == ["Fixed", "Didn't work"] && after.rows.map(\.tone) == [.good, .bad])
        // Started, but now not answering: not fixed. The runtime gone: nothing was.
        let worse = try fix(#"{"runtime":true,"items":[{"kind":"unwell","apps":[{"id":"a","name":"A"}]}]}"#)
        #expect(before.after(worse, done: "Fixed", not: "Didn't work").rows.map(\.status) == ["Didn't work", "Fixed"])
        let gone = try fix(#"{"runtime":false,"items":[]}"#)
        #expect(before.after(gone, done: "Fixed", not: "Didn't work").rows.allSatisfy { $0.tone == .bad })
        // A registry that doesn't answer afterwards: never said to be updated.
        let ready = try update(#"{"apps":[{"id":"a","name":"A","image":"ready"}],"held":[]}"#)
        let silent = try update(#"{"apps":[{"id":"a","name":"A"}],"held":[]}"#)
        #expect(ready.after(silent, done: "Updated", not: "Not updated").rows.map(\.status) == ["Couldn't be checked"])
    }

    // One app by its own button: Updated, or that it didn't and Try Again; the others wait, and Update All leaves it be.
    @Test func oneAppAtATime() throws {
        let two = try update(#"{"apps":[{"id":"a","name":"A","image":"ready"},{"id":"b","name":"B","image":"ready"}],"held":[]}"#)
        let one = two.updated("a", worked: true)
        #expect(one.rows.map(\.status) == ["Updated", ""] && one.rows.map(\.button) == [nil, "Update"] && one.updateTitle == "1 Update Ready" && !one.say.isEmpty)
        let failed = one.updated("b", worked: false)
        #expect(failed.rows.map(\.button) == [nil, "Try Again"] && failed.updateTitle == "1 App Didn't Update" && failed.say.isEmpty)
        let both = failed.updated("b", worked: true)
        #expect(both.updateTitle == "Updated 2 Apps" && both.rows.allSatisfy { $0.button == nil })
        // Update All after it, with the other registry silent: the one done stays done.
        let silent = try update(#"{"apps":[{"id":"a","name":"A"},{"id":"b","name":"B","image":"current"}],"held":[]}"#)
        #expect(one.after(silent, done: "Updated", not: "Not updated").rows.map(\.status) == ["Updated", "Updated"])
    }
}
