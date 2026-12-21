import SwiftUI
import FamilyHubKit

/// Controls for logging and undoing progress. Used in the log sheet and the check-in.
struct GoalLogControls: View {
    let goal: Goal
    let model: GoalsViewModel
    @State private var periodID: String?
    @State private var amount = ""
    @FocusState private var amountIsFocused: Bool

    private var period: GoalPeriod? {
        goal.loggablePeriods.first { $0.id == periodID } ?? goal.checkInPeriod
    }
    private var isSaving: Bool { model.savingGoalIDs.contains(goal.id) }

    var body: some View {
        if let period {
            if goal.loggablePeriods.count > 1 {
                Section {
                    Picker("Log for", selection: Binding(get: { period.id }, set: { periodID = $0 })) {
                        ForEach(goal.loggablePeriods) { item in Text(goal.periodLabel(item)).tag(item.id) }
                    }
                    .pickerStyle(.segmented)
                } footer: {
                    if !period.current { Text("This \(goal.period.noun) has ended, but late progress still counts for 48 hours.") }
                }
                .listRowBackground(Color.clear)
            }
            Section {
                HStack(spacing: 16) {
                    GoalRing(fraction: period.fraction, isComplete: period.isComplete, symbol: goal.measure.symbol, size: 76)
                    VStack(alignment: .leading, spacing: 4) {
                        Text(goal.progressText(period)).font(.title3.weight(.semibold)).foregroundStyle(AppTheme.ink)
                        Text(goal.paceText(period)).foregroundStyle(AppTheme.secondary)
                    }
                }
                .padding(.vertical, 6)
                .accessibilityElement(children: .combine)
                controls(period)
            }
            .listRowBackground(AppTheme.surface)
            if goal.measure == .count || goal.measure == .value {
                entries(period)
            }
        } else {
            Section {
                Text(goal.focusPeriod.map(goal.paceText) ?? "This goal has finished.").foregroundStyle(AppTheme.secondary)
            }
            .listRowBackground(AppTheme.surface)
        }
    }

    @ViewBuilder
    private func controls(_ period: GoalPeriod) -> some View {
        switch goal.measure {
        case .count, .value:
            HStack {
                TextField(goal.measure == .count ? "Amount, or leave blank for 1" : "Latest value", text: $amount)
                    .keyboardType(.numbersAndPunctuation)
                    .focused($amountIsFocused)
                    .submitLabel(.done)
                    .onSubmit { Task { await logAmount(period) } }
                if !goal.unit.isEmpty { Text(goal.unit).foregroundStyle(AppTheme.secondary) }
                Button(goal.measure == .count ? "Add" : "Update") { Task { await logAmount(period) } }
                    .buttonStyle(AppCommitButtonStyle())
                    .disabled(isSaving || parsedAmount == nil)
            }
        case .done:
            if period.isComplete, let entry = period.entries.last {
                Button("Not done after all") { Task { await model.undoProgress(goalID: goal.id, entryID: entry.id) } }
                    .disabled(isSaving)
            } else {
                Button("Mark as done") { Task { await model.log(goal, period: period) } }
                    .buttonStyle(AppPrimaryButtonStyle())
                    .disabled(isSaving)
            }
        case .milestones:
            ForEach(goal.milestones) { milestone in
                let entry = period.entries.first { $0.milestoneID == milestone.id }
                Button {
                    Task {
                        if let entry { await model.undoProgress(goalID: goal.id, entryID: entry.id) }
                        else { await model.log(goal, period: period, milestoneID: milestone.id) }
                    }
                } label: {
                    HStack(spacing: 12) {
                        CheckCircleView(isSelected: entry != nil, color: AppTheme.accent)
                        Text(milestone.title).foregroundStyle(AppTheme.ink)
                        Spacer()
                    }
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(isSaving)
                .accessibilityAddTraits(entry != nil ? .isSelected : [])
            }
        }
    }

    @ViewBuilder
    private func entries(_ period: GoalPeriod) -> some View {
        if !period.entries.isEmpty {
            Section("Logged") {
                ForEach(period.entries.reversed()) { entry in
                    HStack {
                        VStack(alignment: .leading, spacing: 2) {
                            Text(goal.amountText(entry.amount)).foregroundStyle(AppTheme.ink)
                            Text(caption(entry)).font(.caption).foregroundStyle(AppTheme.secondary)
                        }
                        Spacer()
                        Button("Undo") { Task { await model.undoProgress(goalID: goal.id, entryID: entry.id) } }
                            .buttonStyle(.borderless)
                            .disabled(isSaving)
                            .accessibilityLabel("Undo \(goal.amountText(entry.amount))")
                    }
                }
            }
            .listRowBackground(AppTheme.surface)
        }
    }

    private func caption(_ entry: GoalEntry) -> String {
        let day = APIDate.parse(entry.createdAt)?.formatted(.dateTime.weekday().day().month()) ?? ""
        guard goal.assigneeIDs.count > 1, let name = model.users[entry.userID]?.name else { return day }
        return "\(name) · \(day)"
    }

    private var parsedAmount: Double? {
        if goal.measure == .count && amount.trimmingCharacters(in: .whitespaces).isEmpty { return 1 }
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

struct GoalLogSheet: View {
    let goalID: String
    @Bindable var model: GoalsViewModel
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Form {
                if let goal = model.goal(id: goalID) { GoalLogControls(goal: goal, model: model) }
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
