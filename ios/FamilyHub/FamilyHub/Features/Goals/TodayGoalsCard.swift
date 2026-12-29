import SwiftUI
import FamilyHubKit

/// The signed-in person's unfinished goals, with one-tap logging. Hidden when there are none.
struct TodayGoalsCard: View {
    @Bindable var model: GoalsViewModel
    let navigation: AppNavigation
    @State private var loggingGoal: LoggingGoal?

    private struct LoggingGoal: Identifiable { let id: String }
    private static let limit = 3

    /// Keeps a goal on the card straight after it is hit, so it can be undone.
    private var goals: [Goal] {
        model.myActiveGoals.filter { $0.focusPeriod?.isComplete == false || $0.id == model.undo?.goalID }
    }

    var body: some View {
        if !model.myActiveGoals.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                HomeSectionHeader(title: "My goals") {
                    Button { navigation.selectedTab = .goals } label: {
                        Text("View all").font(.subheadline.weight(.medium)).foregroundStyle(AppTheme.accent)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("View all goals")
                }
                VStack(spacing: 0) {
                    if goals.isEmpty {
                        Label("Every goal hit. Enjoy it.", systemImage: "checkmark.circle.fill")
                            .foregroundStyle(AppTheme.secondary)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(16)
                    }
                    ForEach(Array(goals.prefix(Self.limit).enumerated()), id: \.element.id) { index, goal in
                        if index > 0 { Divider().padding(.leading, AppMetrics.dividerInset(after: AppMetrics.iconTile)) }
                        HStack(spacing: 8) {
                            Button { loggingGoal = LoggingGoal(id: goal.id) } label: {
                                GoalRow(goal: goal).contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            GoalQuickButton(goal: goal, model: model) { loggingGoal = LoggingGoal(id: goal.id) }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                    }
                    if let undo = model.undo {
                        Divider()
                        HStack {
                            Text("Logged \(undo.title)").font(.subheadline).foregroundStyle(AppTheme.secondary).lineLimit(1)
                            Spacer()
                            Button("Undo") { Task { await model.undoProgress(goalID: undo.goalID, entryID: undo.entryID) } }
                                .font(.subheadline.weight(.semibold))
                                .frame(minHeight: 44)
                                .accessibilityLabel("Undo \(undo.title)")
                        }
                        .padding(.horizontal, 16)
                    }
                }
                .groupedCard()
                .pageMargin()
            }
            .errorAlert(loggingGoal == nil && navigation.selectedTab == .today ? $model.actionError : .constant(nil))
            .sheet(item: $loggingGoal) { GoalLogSheet(goalID: $0.id, model: model) }
        }
    }
}
