import Foundation
import Testing
@testable import HomelabClient

/// After payday, as the computer adds it up (finance.PostPay); this app only shows it.
@Suite("After payday")
struct PostPayTests {
    private func view(_ postPay: String) throws -> FinancesPlanView {
        let json = #"{"today":"2026-10-30","checking":"chk","start":{},"plan":{"people":[],"payments":[],"accounts":[],"cushion":0},"periods":[]\#(postPay)}"#
        return try JSONDecoder.homelab().decode(FinancesPlanView.self, from: Data(json.utf8))
    }

    @Test func itReadsTheComputersSum() throws {
        let v = try view(#"""
        ,"postPay":[{"date":"2026-11-06","checks":1,"now":1000,"pay":[{"id":"sam","name":"Sam's paycheck","times":1,"amount":2000}],"other":[],
          "bills":[{"id":"hoa","name":"HOA","times":1,"amount":300}],"saved":[{"id":"save","name":"Savings","times":1,"amount":200}],
          "cards":[{"id":"visa","name":"Visa","times":1,"amount":425},{"id":"amex","name":"Amex","times":1,"amount":50}],"left":2025,"savings":{"now":5000,"then":5200}}]
        """#)
        let s = try #require(v.postPay.first)
        #expect(s.checks == 1 && s.date == LocalDay.parse("2026-11-06") && s.savings?.then == 5200)
        // The lines shown come to the figure shown.
        #expect(s.now + PostPay.sum(s.pay) + PostPay.sum(s.other) - PostPay.sum(s.bills) - PostPay.sum(s.saved) - PostPay.sum(s.cards) == s.left)
    }

    @Test func anOlderComputerSendsNone() throws {
        #expect(try view("").postPay.isEmpty)
        #expect(try view(#","postPay":"odd""#).postPay.isEmpty)
    }

    @Test func itsWords() {
        #expect(PostPay.paychecks(1) == "1 paycheck" && PostPay.paychecks(2) == "2 paychecks")
    }
}
