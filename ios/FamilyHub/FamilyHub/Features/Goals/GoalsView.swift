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
                            FeatureEntryLabel(title: "Wins", subtitle: winsSubtitle, systemImage: "star")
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
        let groups = groups(goals)
        ForEach(groups, id: \.title) { group in
            Section(group.title) {
                LazyVGrid(columns: columns, spacing: 12) {
                    ForEach(group.goals) { goal in
                        GoalTile(goal: goal, names: scope == .everyone || goal.assigneeIDs.count > 1 ? model.names(goal) : nil, model: model) {
                            navigation.goalsPath.append(.detail(goal.id))
                        } openLog: {
                            activeSheet = .log(goal.id)
                        }
                    }
                    if group.title == groups.last?.title { plantAnother }
                }
            }
            .listRowBackground(Color.clear)
            .listRowSeparator(.hidden)
            .listRowInsets(EdgeInsets())
        }
    }

    private var columns: [GridItem] {
        dynamicTypeSize.isAccessibilitySize ? [GridItem(.flexible())] : [GridItem(.adaptive(minimum: 150), spacing: 12)]
    }

    private var plantAnother: some View {
        Button { activeSheet = .create } label: {
            VStack(spacing: 6) {
                Image(systemName: "leaf").font(.title3)
                Text("Plant another").font(.subheadline.weight(.medium))
            }
            .foregroundStyle(AppTheme.secondary)
            .frame(maxWidth: .infinity, minHeight: 156, maxHeight: .infinity)
            .overlay { RoundedRectangle(cornerRadius: 24).strokeBorder(AppTheme.border, style: StrokeStyle(lineWidth: 2, dash: [6, 5])) }
            .contentShape(RoundedRectangle(cornerRadius: 24))
        }
        .buttonStyle(.plain)
        .disabled(model.users.isEmpty)
        .accessibilityLabel("Plant another goal")
    }
}

/// Wins first, then one-off goals that ended without being hit.
struct PastGoalsView: View {
    let model: GoalsViewModel
    @Binding var scope: GoalScope

    var body: some View {
        let wins = model.wins(scope)
        let ended = model.goals.filter { !$0.archived && $0.status == .missed && (scope == .everyone || model.isMine($0)) }
        List {
            Section { SegmentedControl(options: GoalScope.allCases, selection: $scope, label: \.title) }
                .listRowBackground(Color.clear)
            if wins.isEmpty {
                ContentUnavailableView("Your wins will show here", systemImage: "star", description: Text("Each goal you hit is kept, even after you delete it."))
                    .listRowBackground(Color.clear)
            } else {
                Section("Wins") { ForEach(wins) { row($0, detail: winText($0)) } }.listRowBackground(AppTheme.surface)
            }
            if !ended.isEmpty {
                Section("Ended") { ForEach(ended) { row($0, detail: $0.summaryText) } }.listRowBackground(AppTheme.surface)
            }
        }
        .appListStyle()
        .navigationTitle("Wins")
    }

    private func row(_ goal: Goal, detail: String) -> some View {
        NavigationLink(value: GoalsDestination.detail(goal.id)) {
            VStack(alignment: .leading, spacing: 4) {
                Text(goal.title).font(.headline).foregroundStyle(AppTheme.ink)
                Text(detail).font(.subheadline).foregroundStyle(AppTheme.secondary)
                if scope == .everyone { Text(model.names(goal)).font(.caption).foregroundStyle(AppTheme.secondary) }
            }
            .padding(.vertical, 4)
        }
    }

    private func winText(_ goal: Goal) -> String {
        let day = APIDate.parse(goal.lastCompletedAt)?.formatted(date: .abbreviated, time: .omitted) ?? ""
        guard goal.repeating else { return "Hit on \(day)" }
        let times = goal.wins == 1 ? "Hit once" : "Hit \(goal.wins) times"
        return goal.bestStreak > 1 ? "\(times) · best run \(goal.bestStreak) \(goal.period.noun)s" : times
    }
}
