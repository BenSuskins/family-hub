import SwiftUI
import FamilyHubKit

/// Steps through the person's goals, then shows what moved.
struct GoalCheckInView: View {
    @Bindable var model: GoalsViewModel
    @State private var steps: [GoalCheckInStep]?
    @State private var index = 0
    private var pending: [GoalCheckInStep] { steps?.filter(\.needsUpdate) ?? [] }
    private var isLoaded: Bool {
        if case .loaded = model.state { return true }
        return false
    }
    @Environment(\.dismiss) private var dismiss

    var body: some View {
        NavigationStack {
            Group {
                if let steps {
                    if steps.isEmpty {
                        ContentUnavailableView("Nothing to check in on", systemImage: "target", description: Text("Add a goal and it will show up here."))
                    } else if index < pending.count {
                        step(pending[index], count: pending.count)
                    } else {
                        recap(steps)
                    }
                } else {
                    StateContentView(state: model.state, retry: { await model.load() }) { _ in ProgressView() }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .groupedBackground()
            .navigationTitle("Check-in")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Close") { dismiss() } }
            }
            .errorAlert($model.actionError)
        }
        .goalCelebration(model)
        .task {
            await model.load()
            begin()
        }
        .onChange(of: isLoaded) { _, _ in begin() }
    }

    /// Fixes the list once, so finishing a goal does not move the others.
    private func begin() {
        guard steps == nil, isLoaded else { return }
        steps = model.myActiveGoals.compactMap(GoalCheckInStep.init)
    }

    private func step(_ step: GoalCheckInStep, count: Int) -> some View {
        let goal = model.goal(id: step.id)
        return Form {
            if let goal {
                progress(count: count)
                GoalHeading(goal: goal, caption: "This \(goal.period.noun)")
                GoalLogSections(goal: goal, model: model).id(goal.id)
            }
        }
        .appListStyle()
        .scrollDismissesKeyboard(.interactively)
        .safeAreaInset(edge: .bottom) {
            HStack(spacing: 12) {
                if index > 0 { Button("Back") { index -= 1 }.buttonStyle(AppSecondaryButtonStyle()) }
                Button(nextTitle(step, goal: goal, count: count)) { index += 1 }.buttonStyle(AppPrimaryButtonStyle())
            }
            .padding(16)
            .background(AppTheme.background)
        }
    }

    private func nextTitle(_ step: GoalCheckInStep, goal: Goal?, count: Int) -> String {
        if index + 1 == count { return "Finish" }
        return goal.map { step.outcome($0) == .next } == true ? "Skip for now" : "Next"
    }

    private func progress(count: Int) -> some View {
        HStack(spacing: 6) {
            ForEach(0..<count, id: \.self) { item in
                Capsule().fill(item <= index ? AppTheme.accent : AppTheme.border).frame(maxWidth: 44).frame(height: 6)
            }
        }
        .frame(maxWidth: .infinity)
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets())
        .accessibilityElement()
        .accessibilityLabel("Goal \(index + 1) of \(count)")
    }

    private func recap(_ steps: [GoalCheckInStep]) -> some View {
        let results = steps.compactMap { step in model.goal(id: step.id).map { (goal: $0, outcome: step.outcome($0)) } }
        let hit = results.filter { $0.outcome == .hit }.map { $0.goal }
        let moved = results.filter { $0.outcome == .moved }.map { $0.goal }
        let next = results.filter { $0.outcome == .next }.map { $0.goal }
        return List {
            Section {
                VStack(spacing: 6) {
                    HStack(spacing: 0) {
                        ForEach(results.prefix(6).map { $0.goal }) { goal in
                            GoalPlantView(goal: goal, period: goal.focusPeriod, size: 64, showsTick: false)
                                .frame(width: 46, height: 64)
                        }
                    }
                    Text("All checked in").font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
                    Text(hit.isEmpty ? "A minute well spent. Here’s where things stand." : "Look what you’ve grown.")
                        .foregroundStyle(AppTheme.secondary)
                }
                .multilineTextAlignment(.center)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 12)
            }
            .listRowBackground(AppTheme.surface)
            recapSection("In bloom", goals: hit)
            recapSection("Growing", goals: moved)
            recapSection("Up next", goals: next)
        }
        .appListStyle()
        .safeAreaInset(edge: .bottom) {
            Button("Done") { dismiss() }
                .buttonStyle(AppPrimaryButtonStyle())
                .padding(16)
                .background(AppTheme.background)
        }
    }

    private func recapText(_ goal: Goal) -> String {
        guard let period = goal.focusPeriod else { return goal.summaryText }
        return period.isComplete || goal.measure == .done ? goal.paceText(period) : goal.progressText(period)
    }

    @ViewBuilder
    private func recapSection(_ title: String, goals: [Goal]) -> some View {
        if !goals.isEmpty {
            Section(title) {
                ForEach(goals) { goal in
                    GoalFlowerRow(variety: goal.variety, isBloom: goal.focusPeriod?.isComplete == true, title: goal.title, subtitle: recapText(goal))
                }
            }
            .listRowBackground(AppTheme.surface)
        }
    }
}

/// Where a goal stood when the check-in began.
struct GoalCheckInStep: Identifiable {
    enum Outcome { case hit, moved, next }

    let id: String
    /// Goals already hit skip straight to the recap.
    let needsUpdate: Bool
    private let entryIDs: Set<String>

    init?(_ goal: Goal) {
        guard !goal.loggablePeriods.isEmpty else { return nil }
        id = goal.id
        needsUpdate = goal.loggablePeriods.contains { !$0.isComplete }
        entryIDs = Self.entryIDs(goal)
    }

    func outcome(_ goal: Goal) -> Outcome {
        if goal.focusPeriod?.isComplete == true { return .hit }
        return Self.entryIDs(goal).subtracting(entryIDs).isEmpty ? .next : .moved
    }

    private static func entryIDs(_ goal: Goal) -> Set<String> {
        Set(goal.openPeriods.flatMap(\.entries).map(\.id))
    }
}
