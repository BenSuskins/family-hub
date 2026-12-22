import SwiftUI
import FamilyHubKit

extension Goal {
    /// The chosen period, or the one a check-in starts on.
    func loggablePeriod(_ id: String?) -> GoalPeriod? {
        loggablePeriods.first { $0.id == id } ?? checkInPeriod
    }
}

/// Everything needed to log and undo progress on one goal. Used in the log sheet and the check-in.
struct GoalLogSections: View {
    let goal: Goal
    let model: GoalsViewModel
    @State private var periodID: String?

    var body: some View {
        GoalLogControls(goal: goal, model: model, periodID: $periodID)
        GoalLogEntries(goal: goal, model: model, periodID: periodID)
    }
}

/// The goal's flower, with the controls that make it grow.
struct GoalLogControls: View {
    let goal: Goal
    let model: GoalsViewModel
    @Binding var periodID: String?
    @State private var amount = ""
    /// Counts saved taps on +1, so a refresh does not replay the animation.
    @State private var taps = 0
    @FocusState private var amountIsFocused: Bool
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var isSaving: Bool { model.savingGoalIDs.contains(goal.id) }

    var body: some View {
        let period = goal.loggablePeriod(periodID)
        if let period, goal.loggablePeriods.count > 1 {
            Section {
                Picker("Log for", selection: Binding(get: { period.id }, set: { periodID = $0 })) {
                    ForEach(goal.loggablePeriods) { item in Text(goal.periodLabel(item)).tag(item.id) }
                }
                .pickerStyle(.segmented)
            } footer: {
                if !period.current { Text("This \(goal.period.noun) has ended, but late progress still counts for 48 hours.") }
            }
            .listRowBackground(Color.clear)
            .listRowInsets(EdgeInsets())
        }
        Section {
            GoalHero(goal: goal, period: period ?? goal.focusPeriod)
            if let period, goal.measure != .milestones { controls(period) }
        }
        .listRowBackground(Color.clear)
        .listRowSeparator(.hidden)
        .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 12, trailing: 0))
        if let period, goal.measure == .milestones {
            Section("Steps") { ForEach(goal.milestones) { step($0, period: period) } }
                .listRowBackground(AppTheme.surface)
        }
    }

    @ViewBuilder
    private func controls(_ period: GoalPeriod) -> some View {
        if goal.measure == .done {
            if period.isComplete, let entry = period.entries.last {
                Button("Not done after all") { Task { await model.undoProgress(goalID: goal.id, entryID: entry.id) } }
                    .buttonStyle(AppSecondaryButtonStyle())
                    .disabled(isSaving)
            } else {
                Button("Mark as done") { Task { await model.log(goal, period: period) } }
                    .buttonStyle(AppPrimaryButtonStyle())
                    .disabled(isSaving)
            }
        } else {
            let layout = dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(spacing: 8)) : AnyLayout(HStackLayout(spacing: 8))
            layout {
                if goal.measure == .count { addOne(period) }
                TextField(goal.measure == .count ? "Amount" : "Now at", text: $amount)
                    .keyboardType(.numbersAndPunctuation)
                    .focused($amountIsFocused)
                    .submitLabel(.done)
                    .onSubmit { Task { await logAmount(period) } }
                    .padding(.horizontal, 18)
                    .frame(maxWidth: .infinity, minHeight: 52)
                    .background(AppTheme.surface, in: Capsule())
                    .accessibilityLabel(goal.unit.isEmpty ? "Amount" : "Amount in \(goal.unit)")
                if goal.measure == .count {
                    Button("Add") { Task { await logAmount(period) } }
                        .buttonStyle(AppSecondaryButtonStyle())
                        .disabled(isSaving || parsedAmount == nil)
                } else {
                    Button("Update") { Task { await logAmount(period) } }
                        .buttonStyle(AppPrimaryButtonStyle())
                        .disabled(isSaving || parsedAmount == nil)
                }
            }
        }
    }

    private func addOne(_ period: GoalPeriod) -> some View {
        Button("+1") {
            Task {
                if await model.log(goal, period: period, amount: 1), !reduceMotion { taps += 1 }
            }
        }
        .buttonStyle(AppPrimaryButtonStyle())
        .disabled(isSaving)
        .accessibilityLabel("Add 1 to \(goal.title)")
        .overlay(alignment: .top) { GoalReward(trigger: taps) { Text("+1") } }
    }

    private func step(_ milestone: GoalMilestone, period: GoalPeriod) -> some View {
        let entry = period.entries.first { $0.milestoneID == milestone.id }
        return Button {
            Task {
                if let entry { await model.undoProgress(goalID: goal.id, entryID: entry.id) }
                else { await model.log(goal, period: period, milestoneID: milestone.id) }
            }
        } label: {
            HStack(spacing: 12) {
                CheckCircleView(isSelected: entry != nil, color: AppTheme.accent)
                Text(milestone.title).foregroundStyle(entry == nil ? AppTheme.ink : AppTheme.secondary)
                Spacer()
            }
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(isSaving)
        .accessibilityAddTraits(entry != nil ? .isSelected : [])
    }

    private var parsedAmount: Double? {
        guard let value = GoalNumber.parse(amount), goal.measure == .value || value > 0 else { return nil }
        return value
    }

    private func logAmount(_ period: GoalPeriod) async {
        guard let parsedAmount, !isSaving else { return }
        if await model.log(goal, period: period, amount: parsedAmount) {
            amount = ""
            amountIsFocused = false
        }
    }
}

/// What was logged in a period, newest first. Goals ticked off in one go have nothing to list.
struct GoalLogEntries: View {
    let goal: Goal
    let model: GoalsViewModel
    let periodID: String?

    var body: some View {
        if goal.measure == .count || goal.measure == .value, let period = goal.loggablePeriod(periodID), !period.entries.isEmpty {
            Section("Logged") {
                ForEach(period.entries.reversed()) { entry in
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(amount(entry)).foregroundStyle(AppTheme.ink)
                            Text(caption(entry)).font(.caption).foregroundStyle(AppTheme.secondary)
                        }
                        Spacer()
                        Button("Undo") { Task { await model.undoProgress(goalID: goal.id, entryID: entry.id) } }
                            .buttonStyle(.borderless)
                            .disabled(model.savingGoalIDs.contains(goal.id))
                            .accessibilityLabel("Undo \(amount(entry))")
                    }
                }
            }
            .listRowBackground(AppTheme.surface)
        }
    }

    private func amount(_ entry: GoalEntry) -> String {
        goal.measure == .count ? "+\(goal.amountText(entry.amount))" : goal.amountText(entry.amount)
    }

    private func caption(_ entry: GoalEntry) -> String {
        let day = APIDate.parse(entry.createdAt)?.formatted(.dateTime.weekday().day().month()) ?? ""
        guard goal.assigneeIDs.count > 1, let name = model.users[entry.userID]?.name else { return day }
        return "\(name) · \(day)"
    }
}

struct GoalLogSheet: View {
    let goalID: String
    @Bindable var model: GoalsViewModel
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Form {
                if let goal = model.goal(id: goalID) { GoalLogSections(goal: goal, model: model) }
            }
            .appListStyle()
            .navigationTitle(model.goal(id: goalID)?.title ?? "Goal")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) { Button("Done") { dismiss() } }
            }
            .errorAlert($model.actionError)
        }
        .goalCelebration(model)
        .presentationDetents([.medium, .large])
    }
}
