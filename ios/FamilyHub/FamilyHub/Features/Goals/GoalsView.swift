import SwiftUI
import FamilyHubKit

struct GoalsView: View {
    @Bindable var model: GoalsViewModel
    @Bindable var navigation: AppNavigation
    @State private var scope = GoalScope.mine
    @State private var activeSheet: ActiveSheet?
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private enum ActiveSheet: Identifiable, Hashable {
        case create, checkIn, log(String)
        var id: Self { self }
    }

    var body: some View {
        NavigationStack(path: $navigation.goalsPath) {
            StateContentView(state: model.state, retry: { await model.load() }) { _ in
                List {
                    if model.refreshError != nil {
                        Section {
                            HStack {
                                Text("Couldn’t refresh goals").font(.subheadline).foregroundStyle(AppTheme.secondary)
                                Spacer()
                                Button("Retry") { Task { await model.load() } }
                            }
                        }
                        .listRowBackground(AppTheme.surface)
                    }
                    Section {
                        SegmentedControl(options: GoalScope.allCases, selection: $scope, label: \.title)
                        if !model.myActiveGoals.isEmpty {
                            Button { activeSheet = .checkIn } label: { Label("Start check-in", systemImage: "arrow.right.circle") }
                                .buttonStyle(AppSecondaryButtonStyle())
                                .accessibilityIdentifier("Start goals check-in")
                        }
                    }
                    .listRowBackground(Color.clear)
                    .listRowSeparator(.hidden)
                    .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
                    goalSections
                    Section {
                        NavigationLink(value: GoalsDestination.past) {
                            GoalFlowerRow(variety: .daisy, title: "Wins", subtitle: winsSubtitle)
                        }
                        .accessibilityIdentifier("Goal wins")
                    }
                    .listRowBackground(AppTheme.surface)
                }
                .appListStyle()
                .animation(reduceMotion ? nil : .snappy, value: listOrder)
                .refreshable { await model.load() }
            }
            .groupedBackground()
            .navigationTitle("Goals")
            .toolbar {
                Button("New Goal", systemImage: "plus") { activeSheet = .create }
                    .disabled(model.users.isEmpty)
            }
            .navigationDestination(for: GoalsDestination.self) { destination in
                switch destination {
                case .detail(let id): GoalDetailView(goalID: id, model: model, navigation: navigation)
                case .past: PastGoalsView(model: model, scope: $scope)
                }
            }
            .errorAlert(showsErrors ? $model.actionError : .constant(nil))
        }
        .sheet(item: $activeSheet) { sheet in
            switch sheet {
            case .create: GoalFormView(model: model)
            case .checkIn: GoalCheckInView(model: model)
            case .log(let id): GoalLogSheet(goalID: id, model: model)
            }
        }
        .task(id: navigation.rootRefreshID(for: .goals)) { await model.load() }
        .onChange(of: navigation.selectedTab) { _, tab in
            if tab == .goals { Task { await model.load() } }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active && navigation.selectedTab == .goals { Task { await model.load() } }
        }
        .onAppear { openRequestedCheckIn() }
        .onChange(of: navigation.goalCheckInID) { _, _ in openRequestedCheckIn() }
    }

    /// Today, the detail screen and each sheet show their own errors.
    private var showsErrors: Bool {
        activeSheet == nil && navigation.selectedTab == .goals && navigation.goalsPath.isEmpty
    }

    private struct GoalGroup {
        let title: String
        let goals: [Goal]
    }

    private func groups(_ goals: [Goal]) -> [GoalGroup] {
        let current = GoalCadence.allCases.map { cadence in
            GoalGroup(title: "This \(cadence.noun)", goals: goals.filter { $0.period == cadence && $0.status != .upcoming && $0.status != .paused })
        }
        let later = [GoalGroup(title: "Coming up", goals: goals.filter { $0.status == .upcoming }),
                     GoalGroup(title: "Paused", goals: goals.filter { $0.status == .paused })]
        return (current + later).filter { !$0.goals.isEmpty }
    }

    /// Changes when a goal is added, removed or moves to another section, but not when progress is logged.
    private var listOrder: [String] { model.openGoals(scope).map { "\($0.id) \($0.status.rawValue)" } }

    private func openRequestedCheckIn() {
        guard navigation.goalCheckInID != nil else { return }
        navigation.goalCheckInID = nil
        activeSheet = .checkIn
    }

    private var winsSubtitle: String {
        let count = model.wins(scope).reduce(0) { $0 + $1.wins }
        return count == 0 ? "Goals you hit will collect here" : count == 1 ? "1 goal hit" : "\(count) goals hit"
    }

    private var emptyTitle: String {
        if scope == .everyone { return "Nothing growing yet" }
        return model.wins(.mine).isEmpty ? "Plant your first goal" : "Plant your next goal"
    }

    @ViewBuilder
    private var goalSections: some View {
        let goals = model.openGoals(scope)
        if goals.isEmpty {
            Section {
                ContentUnavailableView {
                    Label {
                        Text(emptyTitle)
                    } icon: {
                        GoalPlantView(variety: .daisy, fraction: 0.4, isComplete: false, size: 120, sways: true)
                    }
                } description: {
                    Text(scope == .mine
                         ? "Pick one small thing you’d like to do more of, on your own or together. It grows as you do."
                         : "Goals anyone in the family adds will grow here.")
                } actions: {
                    Button("Add a goal") { activeSheet = .create }.buttonStyle(AppCommitButtonStyle()).disabled(model.users.isEmpty)
                }
            }
            .listRowBackground(Color.clear)
        }
        ForEach(groups(goals), id: \.title) { group in
            Section(group.title) {
                LazyVGrid(columns: columns, spacing: 12) {
                    ForEach(group.goals) { goal in
                        GoalTile(goal: goal, names: scope == .everyone || goal.assigneeIDs.count > 1 ? model.names(goal) : nil, model: model) {
                            navigation.goalsPath.append(.detail(goal.id))
                        } openLog: {
                            activeSheet = .log(goal.id)
                        }
                    }
                }
            }
            .listRowBackground(Color.clear)
            .listRowSeparator(.hidden)
            .listRowInsets(EdgeInsets())
        }
    }

    private var columns: [GridItem] {
        dynamicTypeSize.isAccessibilitySize ? [GridItem(.flexible())] : [GridItem(.adaptive(minimum: 150), spacing: 12, alignment: .top)]
    }
}

/// A flower for every win, then one-off goals that ended without being hit.
struct PastGoalsView: View {
    let model: GoalsViewModel
    @Binding var scope: GoalScope
    private static let bunchLimit = 27

    var body: some View {
        let wins = model.wins(scope)
        let growing = wins.filter { !$0.archived && $0.status != .completed && $0.status != .missed }
        let done = wins.filter { win in !growing.contains { $0.id == win.id } }
        let ended = model.goals.filter { !$0.archived && $0.status == .missed && $0.wins == 0 && (scope == .everyone || model.isMine($0)) }
        List {
            Section { SegmentedControl(options: GoalScope.allCases, selection: $scope, label: \.title) }
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets())
            if wins.isEmpty {
                ContentUnavailableView("Your wins will show here", systemImage: "star", description: Text("Each goal you hit is kept, even after you delete it."))
                    .listRowBackground(Color.clear)
            } else {
                Section { summary(wins) }.listRowBackground(AppTheme.surface)
            }
            section("Still growing", goals: growing)
            section("All done", goals: done)
            section("Ended", goals: ended)
        }
        .appListStyle()
        .navigationTitle("Wins")
    }

    private func summary(_ wins: [Goal]) -> some View {
        let total = wins.reduce(0) { $0 + $1.wins }
        let flowers = GoalPlantVariety.bunch(wins.map { (variety: $0.variety, count: $0.wins) }, limit: Self.bunchLimit)
        return VStack(spacing: 4) {
            GoalBunch(flowers: flowers).id(scope).padding(.bottom, 6)
            Text(total == 1 ? "1 goal hit" : "\(total) goals hit")
                .font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
            Text(total > Self.bunchLimit ? "More than fit in one bunch" : "One flower for each")
                .font(.subheadline).foregroundStyle(AppTheme.secondary)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 12)
        .accessibilityElement(children: .combine)
    }

    @ViewBuilder
    private func section(_ title: String, goals: [Goal]) -> some View {
        if !goals.isEmpty {
            Section(title) {
                ForEach(goals) { goal in
                    NavigationLink(value: GoalsDestination.detail(goal.id)) {
                        GoalFlowerRow(variety: goal.variety, isBloom: goal.wins > 0, title: goal.title,
                                      subtitle: goal.wins > 0 ? goal.winText : goal.summaryText,
                                      names: scope == .everyone ? model.names(goal) : nil)
                    }
                }
            }
            .listRowBackground(AppTheme.surface)
        }
    }
}

/// A bunch of flowers in three staggered rows that pop up one after another.
private struct GoalBunch: View {
    let flowers: [GoalPlantVariety]
    @State private var isShown = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    private static let size = CGSize(width: 290, height: 120)

    var body: some View {
        ZStack {
            ForEach(flowers.indices, id: \.self) { index in
                let point = position(index)
                Capsule()
                    .fill(GoalPalette.leaf.opacity(0.5))
                    .frame(width: 2, height: Self.size.height - point.y)
                    .position(x: point.x, y: (Self.size.height + point.y) / 2)
            }
            ForEach(flowers.indices, id: \.self) { index in
                GoalFlower(variety: flowers[index], size: 28)
                    .scaleEffect(isShown || reduceMotion ? 1 : 0.01)
                    .animation(reduceMotion ? nil : .spring(duration: 0.5, bounce: 0.45).delay(Double(index) * 0.03), value: isShown)
                    .position(position(index))
            }
        }
        .frame(width: Self.size.width, height: Self.size.height)
        .onAppear { isShown = true }
        .accessibilityHidden(true)
    }

    private func position(_ index: Int) -> CGPoint {
        let row = index % 3
        let column = index / 3
        let columns = (flowers.count + 2) / 3
        let across = (CGFloat(column) - CGFloat(columns - 1) / 2) * 29
        let x = Self.size.width / 2 + across + (row == 1 ? 13 : 0)
        let y = 96 - CGFloat(row) * 30 - (column % 2 == 1 ? 6 : 0)
        return CGPoint(x: x, y: y)
    }
}
