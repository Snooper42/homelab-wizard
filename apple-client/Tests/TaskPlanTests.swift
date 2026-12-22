import Foundation
import Testing
@testable import HomelabClient

// Update All's and Fix's rows, as the computer's sheets have them.
@Suite("Task plans")
struct TaskPlanTests {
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
        #expect(p.rest.map(\.name) == ["E", "C"] && p.rest.map(\.status) == ["Can't check", "Up to date"])
        #expect(p.restTitle == "1 up to date · 1 can't check" && p.held == "Held: Vaultwarden" && p.canApply)
    }

    @Test func nothingToUpdate() throws {
        let fine = try update(#"{"apps":[{"id":"a","name":"A","news":"current","image":"current"}],"held":[]}"#)
        #expect(fine.rows.isEmpty && fine.clear == "Every app up to date" && fine.allClear && !fine.canApply)
        // Not known is never said to be up to date, and can still be tried.
        let unknown = try update(#"{"apps":[{"id":"a","name":"A","news":""}],"held":[]}"#)
        #expect(unknown.clear == "No update found" && !unknown.allClear && unknown.canApply)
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
        #expect(ready.after(silent, done: "Updated", not: "Not updated").rows.map(\.status) == ["Can't check"])
    }
}
