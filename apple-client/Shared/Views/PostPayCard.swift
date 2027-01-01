import SwiftUI

/// After payday, the Dashboard's first card: the household's own sum line by
/// line, for as many paychecks as are picked. A line opens what it is made
/// of; a card opens its account, where what it owes is typed in.
struct PostPayCard: View {
    let view: FinancesPlanView
    let finances: FinancesViewModel
    @State private var wanted = 1
    @State private var open: Set<String> = []

    var body: some View {
        let count = view.postPay.count
        if count > 0 {
            let n = min(max(wanted, 1), count)
            let s = view.postPay[n - 1]
            VStack(alignment: .leading, spacing: 0) {
                header(n: n, of: count)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: amount(s.left))
                        .font(.system(.largeTitle, design: .rounded).weight(.bold))
                        .monospacedDigit()
                        .foregroundStyle(s.left < 0 ? Theme.danger : Theme.ink)
                        .lineLimit(1)
                        .minimumScaleFactor(0.5)
                        .contentTransition(.numericText())
                    Text(verbatim: "In checking on \(day(s.date)), cards and bills paid")
                        .font(.subheadline)
                        .foregroundStyle(Theme.secondaryInk)
                    if let savings = s.savings {
                        Text(verbatim: "\(amount(savings.then)) in savings")
                            .font(.subheadline)
                            .foregroundStyle(Theme.secondaryInk)
                    }
                }
                .padding(.horizontal, 16)
                .padding(.bottom, 12)
                .accessibilityElement(children: .combine)
                line("Checking now", s.now)
                parts("pay", PostPay.paychecks(PostPay.times(s.pay)), s.pay, comesIn: true)
                parts("other", "Other money in", s.other, comesIn: true)
                parts("bills", "Bills", s.bills, comesIn: false)
                parts("saved", "Savings and investments", s.saved, comesIn: false)
                ForEach(s.cards) { card in
                    cardLine(card)
                }
            }
            .card()
            .animation(.smooth(duration: 0.25), value: n)
            .animation(.smooth(duration: 0.25), value: open)
        }
    }

    private func header(n: Int, of count: Int) -> some View {
        HStack(spacing: 4) {
            Text("After payday").font(.headline).foregroundStyle(Theme.ink)
            Spacer(minLength: 8)
            step("minus", "One paycheck fewer", disabled: n <= 1) { wanted = n - 1 }
            Text(verbatim: PostPay.paychecks(n))
                .font(.subheadline.weight(.medium))
                .monospacedDigit()
                .foregroundStyle(Theme.ink)
            step("plus", "One paycheck more", disabled: n >= count) { wanted = n + 1 }
        }
        .padding(.leading, 16)
        .padding(.trailing, 4)
        .padding(.top, 4)
    }

    private func step(_ symbol: String, _ label: LocalizedStringKey, disabled: Bool, _ action: @escaping @MainActor () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.body.weight(.semibold))
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .foregroundStyle(disabled ? Theme.secondaryInk.opacity(0.5) : Theme.accent)
        .disabled(disabled)
        .accessibilityLabel(label)
    }

    private func line(_ title: String, _ value: Double) -> some View {
        row { Text(verbatim: title).foregroundStyle(Theme.ink) } value: { value }
    }

    /// One line of the sum; opened, the parts it is made of.
    @ViewBuilder
    private func parts(_ id: String, _ title: String, _ list: [PostPay.Part], comesIn: Bool) -> some View {
        if !list.isEmpty {
            let isOpen = open.contains(id)
            Button {
                if isOpen { open.remove(id) } else { open.insert(id) }
            } label: {
                row {
                    HStack(spacing: 6) {
                        Text(verbatim: title).foregroundStyle(Theme.ink)
                        Image(systemName: "chevron.down")
                            .font(.caption.weight(.semibold))
                            .foregroundStyle(Theme.secondaryInk)
                            .rotationEffect(.degrees(isOpen ? 180 : 0))
                            .accessibilityHidden(true)
                    }
                } value: { comesIn ? PostPay.sum(list) : -PostPay.sum(list) }
            }
            .buttonStyle(.plain)
            .accessibilityHint(isOpen ? "Hides what it is made of" : "Shows what it is made of")
            if isOpen {
                ForEach(list) { part in
                    HStack(alignment: .firstTextBaseline) {
                        Text(verbatim: part.times > 1 ? "\(part.name), \(part.times) times" : part.name)
                        Spacer(minLength: 8)
                        Text(verbatim: amount(comesIn ? part.amount : -part.amount)).monospacedDigit()
                    }
                    .font(.subheadline)
                    .foregroundStyle(Theme.secondaryInk)
                    .padding(.leading, 32)
                    .padding(.trailing, 16)
                    .padding(.vertical, 6)
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    @ViewBuilder
    private func cardLine(_ card: PostPay.Part) -> some View {
        if let account = view.plan.accounts.first(where: { $0.id == card.id }) {
            NavigationLink {
                AccountDetailView(account: account, finances: finances)
            } label: {
                row {
                    HStack(spacing: 10) {
                        LogoCircle(account: account, size: 26)
                        Text(verbatim: card.name).foregroundStyle(Theme.ink).lineLimit(1)
                    }
                } value: { -card.amount }
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens its page")
        } else {
            line(card.name, -card.amount)
        }
    }

    private func row(@ViewBuilder _ title: () -> some View, value: () -> Double) -> some View {
        VStack(spacing: 0) {
            Divider().overlay(Theme.separator)
            HStack {
                title()
                Spacer(minLength: 8)
                Text(verbatim: amount(value())).monospacedDigit().foregroundStyle(Theme.ink)
            }
            .padding(.horizontal, 16)
            .frame(minHeight: 44)
        }
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }

    /// Nothing owed reads $0.00, never −$0.00.
    private func amount(_ value: Double) -> String { amountText(value == 0 ? 0 : value, view.plan.currency, finances) }

    private func day(_ date: Date?) -> String {
        date?.formatted(.dateTime.weekday(.wide).month(.wide).day()) ?? "payday"
    }
}
