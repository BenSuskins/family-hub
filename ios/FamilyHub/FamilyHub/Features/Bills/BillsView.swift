import SwiftUI
import FamilyHubKit

/// What comes in, what goes out and what is left. Bills are direct debits, so nothing is marked as paid.
struct BillsView: View {
    let apiClient: any APIClientProtocol
    let model: BillsViewModel
    @AppStorage("billsPeriod") private var period = BillPeriod.monthly
    @State private var openCategories: Set<BillCategory> = []
    @State private var sheet: BillsSheet?
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        @Bindable var model = model
        StateContentView(state: model.state, retry: { await model.load() }, loadingTitle: "Loading bills") { book in
            let breakdown = BillBreakdown(book, period: period)
            List {
                summarySection(breakdown)
                peopleSection(breakdown)
                categorySection(breakdown)
            }
            .listStyle(.insetGrouped)
            .refreshable { await model.load() }
        }
        .appListStyle()
        .navigationTitle("Bills")
        .toolbar {
            if case .loaded = model.state {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("New bill", systemImage: "plus") { sheet = .bill(nil) }
                }
            }
        }
        .sheet(item: $sheet) { sheet in
            switch sheet {
            case .bill(let bill): BillFormView(model: model, bill: bill)
            case .pay(let userID): PayFormView(model: model, userID: userID)
            case .split: BillSplitView(model: model)
            }
        }
        // A form shows its own errors.
        .errorAlert(sheet == nil ? $model.actionError : .constant(nil))
        .task { await model.load() }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await model.load() } } }
    }

    private func summarySection(_ breakdown: BillBreakdown) -> some View {
        Section {
            BillsSummaryView(breakdown: breakdown).padding(.vertical, 8)
        } header: {
            SegmentedControl(options: BillPeriod.allCases, selection: $period, label: \.title)
                .labelsHidden()
                .textCase(nil)
                .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 16, trailing: 0))
        }
        .listRowBackground(AppTheme.surface)
    }

    private func peopleSection(_ breakdown: BillBreakdown) -> some View {
        Section {
            ForEach(breakdown.people) { person in
                Button { sheet = .pay(person.id) } label: {
                    BillLine(title: model.name(person.id), detail: detail(person), amount: result(person)) {
                        UserAvatar(user: model.user(person.id), size: AppMetrics.iconTile, apiClient: apiClient).accessibilityHidden(true)
                    }
                }
                .accessibilityHint("Changes take-home pay")
            }
            ForEach(model.usersToAdd) { user in
                Button("Add pay for \(user.name)", systemImage: "plus") { sheet = .pay(user.id) }
                    .foregroundStyle(AppTheme.accent)
            }
        } header: {
            HStack {
                Text("Each of you")
                Spacer()
                if breakdown.people.count > 1 {
                    Button("Split") { sheet = .split }.accessibilityLabel("Change how shared bills are split")
                }
            }
        } footer: {
            if let summary = model.splitSummary { Text(summary) }
        }
        .listRowBackground(AppTheme.surface)
    }

    private func categorySection(_ breakdown: BillBreakdown) -> some View {
        let categories = Set(breakdown.groups.map(\.category))
        let allOpen = categories.isSubset(of: openCategories)
        return Section {
            if breakdown.groups.isEmpty {
                Text("Add your direct debits to see where the money goes.").foregroundStyle(AppTheme.secondary)
            }
            ForEach(breakdown.groups) { group in
                DisclosureGroup(isExpanded: isOpen(group.category)) {
                    ForEach(group.bills) { bill in billButton(bill) }
                } label: {
                    BillCategoryLabel(group: group, total: breakdown.total)
                }
            }
            Button("Add a bill", systemImage: "plus") { sheet = .bill(nil) }.foregroundStyle(AppTheme.accent)
        } header: {
            HStack {
                Text("Where it goes")
                Spacer()
                if breakdown.groups.count > 1 {
                    Button(allOpen ? "Close all" : "Open all") {
                        withAnimation { openCategories = allOpen ? [] : categories }
                    }
                }
            }
        }
        .listRowBackground(AppTheme.surface)
    }

    private func billButton(_ bill: Bill) -> some View {
        Button { sheet = .bill(bill) } label: {
            VStack(alignment: .leading, spacing: 4) {
                Text(bill.name).foregroundStyle(AppTheme.ink)
                Text(bill.detail).font(.subheadline).foregroundStyle(AppTheme.secondary)
                if let userID = bill.userID {
                    Text("Only \(model.name(userID))").font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .accessibilityHint("Edits this bill")
    }

    private func isOpen(_ category: BillCategory) -> Binding<Bool> {
        Binding(
            get: { openCategories.contains(category) },
            set: { open in
                if open { openCategories.insert(category) } else { openCategories.remove(category) }
            }
        )
    }

    private func detail(_ person: BillBreakdown.Person) -> String {
        guard person.pay > 0 else { return "Add take-home pay" }
        return "\(Money.rounded(person.pay)) pay, \(Money.rounded(person.bills)) bills"
    }

    private func result(_ person: BillBreakdown.Person) -> String {
        guard person.pay > 0 else { return "\(Money.rounded(person.bills)) bills" }
        return "\(Money.rounded(abs(person.left))) \(person.left < 0 ? "short" : "left")"
    }
}

private enum BillsSheet: Identifiable {
    case bill(Bill?)
    case pay(String)
    case split

    var id: String {
        switch self {
        case .bill(let bill): return "bill-\(bill?.id ?? "new")"
        case .pay(let userID): return "pay-\(userID)"
        case .split: return "split"
        }
    }
}

private struct BillsSummaryView: View {
    let breakdown: BillBreakdown

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title).foregroundStyle(AppTheme.secondary)
            Text(Money.rounded(breakdown.pay > 0 ? abs(breakdown.left) : breakdown.total))
                .font(.system(.largeTitle, design: .rounded, weight: .bold))
                .foregroundStyle(breakdown.pay > 0 && breakdown.left < 0 ? AppTheme.destructive : AppTheme.ink)
                .contentTransition(.numericText())
            if breakdown.pay > 0 {
                ProgressView(value: min(1, Double(breakdown.total) / Double(breakdown.pay)))
                    .tint(breakdown.left < 0 ? AppTheme.destructive : AppTheme.accent)
                    .accessibilityHidden(true)
                Text("Bills take \(Money.rounded(breakdown.total)), \(percentage)% of your pay.")
                    .font(.subheadline).foregroundStyle(AppTheme.secondary)
            } else {
                Text("Add your pay to see what’s left.").font(.subheadline).foregroundStyle(AppTheme.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
    }

    private var title: String {
        guard breakdown.pay > 0 else { return "Bills in total" }
        return breakdown.left < 0 ? "Bills are more than your pay by" : "Left from \(Money.rounded(breakdown.pay)) after bills"
    }

    private var percentage: Int { Int((Double(breakdown.total) / Double(breakdown.pay) * 100).rounded()) }
}

private struct BillCategoryLabel: View {
    let group: BillBreakdown.Group
    let total: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            BillLine(title: group.category.title, detail: "\(group.bills.count) \(group.bills.count == 1 ? "bill" : "bills")", amount: Money.rounded(group.total)) {
                WarmIcon(symbol: group.category.symbol)
            }
            ProgressView(value: total > 0 ? min(1, Double(group.total) / Double(total)) : 0)
                .tint(AppTheme.accent)
                .accessibilityHidden(true)
        }
        .padding(.vertical, 4)
    }
}

/// A picture, two lines and an amount. The amount moves below the text at the largest text sizes.
private struct BillLine<Icon: View>: View {
    let title: String
    let detail: String
    let amount: String
    @ViewBuilder let icon: Icon
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        let large = dynamicTypeSize.isAccessibilitySize
        let layout = large ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 12))
        layout {
            if !large { icon }
            VStack(alignment: .leading, spacing: 4) {
                Text(title).font(.headline)
                Text(detail).font(.subheadline).foregroundStyle(AppTheme.secondary)
            }
            if !large { Spacer(minLength: 8) }
            Text(amount).font(.body.weight(.semibold)).monospacedDigit()
        }
        .foregroundStyle(AppTheme.ink)
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }
}
