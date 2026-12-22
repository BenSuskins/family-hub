import SwiftUI
import FamilyHubKit

struct GoalDetailView: View {
    let goalID: String
    @Bindable var model: GoalsViewModel
    let navigation: AppNavigation
    @State private var history: [GoalPeriod] = []
    @State private var historyFailed = false
    @State private var periodID: String?
    @State private var isEditing = false
    @State private var confirmDelete = false
    /// False until a missing goal has been looked for on the server.
    @State private var hasChecked = false
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        List {
            if let goal = model.goal(id: goalID) {
                GoalHeading(goal: goal)
                progress(goal)
                if goal.repeating && goal.recent.count > 1 { recent(goal) }
                historySection(goal)
                if !goal.notes.isEmpty {
                    Section("Why it matters") { Text(goal.notes).italic().foregroundStyle(AppTheme.ink) }
                        .listRowBackground(AppTheme.surface)
                }
                if canLog(goal) { GoalLogEntries(goal: goal, model: model, periodID: selectedPeriod(goal)) }
                details(goal)
            } else {
                Group {
                    if hasChecked {
                        ContentUnavailableView {
                            Label("Goal not available", systemImage: "target")
                        } description: {
                            Text("It may have been deleted, or the server can’t be reached.")
                        } actions: {
                            Button("Retry") { Task { await model.load() } }
                        }
                    } else {
                        ProgressView().frame(maxWidth: .infinity)
                    }
                }
                .listRowBackground(Color.clear)
            }
        }
        .appListStyle()
        .scrollDismissesKeyboard(.interactively)
        .navigationTitle("Goal")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if model.goal(id: goalID)?.archived == false {
                Button("Edit") { isEditing = true }
            }
        }
        .sheet(isPresented: $isEditing) { GoalFormView(model: model, goal: model.goal(id: goalID)) }
        .errorAlert(!isEditing && navigation.selectedTab == .goals ? $model.actionError : .constant(nil))
        .confirmationDialog("Delete this goal?", isPresented: $confirmDelete, titleVisibility: .visible) {
            Button("Delete", role: .destructive) {
                Task {
                    if let goal = model.goal(id: goalID), await model.delete(goal) { dismiss() }
                }
            }
        } message: {
            Text("Anything you’ve already hit stays in Wins.")
        }
        .task(id: goalID) {
            // A notification can open a goal that was added after the last load.
            if model.goal(id: goalID) == nil { await model.load() }
            hasChecked = true
        }
        // Reload when progress, a pause or an edit changes the goal.
        .task(id: model.goal(id: goalID)) { await loadHistory() }
    }

    private func loadHistory() async {
        do {
            history = try await model.apiClient.fetchGoalHistory(id: goalID)
            historyFailed = false
        } catch {
            if !Task.isCancelled { historyFailed = true }
        }
    }

    private func canLog(_ goal: Goal) -> Bool { model.isMine(goal) && !goal.loggablePeriods.isEmpty }

    /// This screen opens on the current period. A check-in starts on one that is about to close.
    private func selectedPeriod(_ goal: Goal) -> String? { periodID ?? goal.focusPeriod?.id }

    @ViewBuilder
    private func progress(_ goal: Goal) -> some View {
        if canLog(goal) {
            GoalLogControls(goal: goal, model: model, periodID: Binding(get: { selectedPeriod(goal) }, set: { periodID = $0 }))
        } else {
            Section { GoalHero(goal: goal, period: goal.focusPeriod) }
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets())
            if goal.measure == .milestones, let period = goal.focusPeriod { milestones(goal, period: period) }
        }
    }

    private func milestones(_ goal: Goal, period: GoalPeriod) -> some View {
        Section("Steps") {
            ForEach(goal.milestones) { milestone in
                let isDone = period.entries.contains { $0.milestoneID == milestone.id }
                Label(milestone.title, systemImage: isDone ? "checkmark.circle.fill" : "circle")
                    .foregroundStyle(isDone ? AppTheme.secondary : AppTheme.ink)
                    .accessibilityValue(isDone ? "Done" : "Not done")
            }
        }
        .listRowBackground(AppTheme.surface)
    }

    private func recent(_ goal: Goal) -> some View {
        Section("Your last \(goal.recent.count) \(goal.period.noun)s") {
            HStack(spacing: 0) {
                ForEach(goal.recent, id: \.start) { result in
                    GoalResultPlant(result: result, variety: goal.variety, fraction: goal.focusPeriod?.fraction ?? 0,
                                    isLatest: result.start == goal.recent.last?.start)
                        .frame(maxWidth: .infinity)
                }
            }
            .padding(.vertical, 6)
            .accessibilityElement()
            .accessibilityLabel(goal.recentText ?? "Just getting started")
            if let text = goal.recentText { LabeledContent("In bloom", value: text) }
            LabeledContent("Current run", value: length(goal.streak, goal))
            LabeledContent("Best run", value: length(goal.bestStreak, goal))
        }
        .listRowBackground(AppTheme.surface)
    }

    private func length(_ count: Int, _ goal: Goal) -> String {
        "\(count) \(goal.period.noun)\(count == 1 ? "" : "s")"
    }

    @ViewBuilder
    private func historySection(_ goal: Goal) -> some View {
        let past = history.filter { period in !goal.openPeriods.contains { $0.id == period.id } }
        if !past.isEmpty || historyFailed {
            Section("History") {
                if historyFailed {
                    HStack {
                        Text("Couldn’t load history").foregroundStyle(AppTheme.secondary)
                        Spacer()
                        Button("Retry") { Task { await loadHistory() } }
                    }
                }
                ForEach(past) { period in
                    GoalFlowerRow(variety: goal.variety, isBloom: period.isComplete, title: goal.periodLabel(period),
                                  subtitle: goal.measure == .done ? outcome(period.state) : "\(outcome(period.state)) · \(goal.progressText(period))")
                }
            }
            .listRowBackground(AppTheme.surface)
        }
    }

    private func outcome(_ state: GoalPeriodState) -> String {
        switch state {
        case .completed: return "Hit"
        case .paused: return "Paused"
        case .missed, .active: return "Not this time"
        }
    }

    private func details(_ goal: Goal) -> some View {
        Section {
            LabeledContent("Who", value: model.names(goal))
            LabeledContent("When", value: goal.summaryText)
            if goal.repeating && !goal.archived {
                Button(goal.status == .paused ? "Resume goal" : "Pause goal", systemImage: goal.status == .paused ? "play" : "pause") {
                    Task { await model.setPaused(goal, paused: goal.status != .paused) }
                }
            }
            if !goal.archived {
                Button("Delete goal", systemImage: "trash", role: .destructive) { confirmDelete = true }
                    .foregroundStyle(AppTheme.destructive)
            }
        } header: {
            Text("Details")
        } footer: {
            if goal.repeating && !goal.archived { Text("Pausing keeps your run safe while you’re away or unwell.") }
        }
        .listRowBackground(AppTheme.surface)
    }
}
