import SwiftUI
import FamilyHubKit

struct GoalDetailView: View {
    let goalID: String
    @Bindable var model: GoalsViewModel
    let navigation: AppNavigation
    @State private var history: [GoalPeriod] = []
    @State private var historyFailed = false
    @State private var activeSheet: ActiveSheet?
    @State private var confirmDelete = false
    /// False until a missing goal has been looked for on the server.
    @State private var hasChecked = false
    @Environment(\.dismiss) private var dismiss

    private enum ActiveSheet: String, Identifiable {
        case log, edit
        var id: String { rawValue }
    }

    var body: some View {
        List {
            if let goal = model.goal(id: goalID) {
                summary(goal)
                if goal.measure == .milestones, let period = goal.focusPeriod { milestones(goal, period: period) }
                if goal.repeating { consistency(goal) }
                historySection(goal)
                if !goal.archived { actions(goal) }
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
        .navigationTitle(model.goal(id: goalID)?.title ?? "Goal")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if model.goal(id: goalID)?.archived == false {
                Button("Edit") { activeSheet = .edit }
            }
        }
        .sheet(item: $activeSheet) { sheet in
            switch sheet {
            case .log: GoalLogSheet(goalID: goalID, model: model)
            case .edit: GoalFormView(model: model, goal: model.goal(id: goalID))
            }
        }
        .errorAlert(activeSheet == nil && navigation.selectedTab == .goals ? $model.actionError : .constant(nil))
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

    private func summary(_ goal: Goal) -> some View {
        Section {
            if let period = goal.focusPeriod {
                VStack(spacing: 10) {
                    GoalRing(fraction: period.fraction, isComplete: period.isComplete, symbol: goal.measure.symbol, size: 132)
                    Text(goal.progressText(period)).font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
                    Text(goal.paceText(period)).foregroundStyle(AppTheme.secondary)
                }
                .multilineTextAlignment(.center)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 12)
                .accessibilityElement(children: .combine)
            }
            if model.isMine(goal), !goal.loggablePeriods.isEmpty {
                Button("Log progress") { activeSheet = .log }.buttonStyle(AppPrimaryButtonStyle())
            }
            LabeledContent("Who", value: model.names(goal))
            LabeledContent("When", value: goal.summaryText)
            if !goal.notes.isEmpty { Text(goal.notes).foregroundStyle(AppTheme.ink) }
        }
        .listRowBackground(AppTheme.surface)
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

    private func consistency(_ goal: Goal) -> some View {
        Section("Consistency") {
            if goal.recent.count > 1 {
                HStack {
                    GoalDots(results: goal.recent)
                    Spacer()
                    if let text = goal.recentText { Text(text).font(.subheadline).foregroundStyle(AppTheme.secondary) }
                }
            }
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
                    LabeledContent {
                        Label(outcome(period.state), systemImage: symbol(period.state)).foregroundStyle(AppTheme.secondary)
                    } label: {
                        Text(goal.periodLabel(period)).foregroundStyle(AppTheme.ink)
                        if goal.measure != .done { Text(goal.progressText(period)) }
                    }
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

    private func symbol(_ state: GoalPeriodState) -> String {
        switch state {
        case .completed: return "checkmark.circle.fill"
        case .paused: return "pause.circle"
        case .missed, .active: return "circle"
        }
    }

    private func actions(_ goal: Goal) -> some View {
        Section {
            if goal.repeating {
                Button(goal.status == .paused ? "Resume goal" : "Pause goal", systemImage: goal.status == .paused ? "play" : "pause") {
                    Task { await model.setPaused(goal, paused: goal.status != .paused) }
                }
            }
            Button("Delete goal", systemImage: "trash", role: .destructive) { confirmDelete = true }
                .foregroundStyle(AppTheme.destructive)
        } footer: {
            if goal.repeating { Text("Pausing keeps your run safe while you’re away or unwell.") }
        }
        .listRowBackground(AppTheme.surface)
    }
}
