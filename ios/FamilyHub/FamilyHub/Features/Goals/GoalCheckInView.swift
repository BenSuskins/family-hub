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
        Form {
            if let goal = model.goal(id: step.id) {
                Section {
                    VStack(alignment: .leading, spacing: 6) {
                        Text("Goal \(index + 1) of \(count)").font(.subheadline).foregroundStyle(AppTheme.secondary)
                        Text(goal.title).font(.system(.title, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
                        if let streak = goal.streakText {
                            Label(streak, systemImage: "flame.fill").font(.subheadline.weight(.semibold)).foregroundStyle(AppTheme.clay)
                        }
                    }
                }
                .listRowBackground(Color.clear)
                GoalLogControls(goal: goal, model: model).id(goal.id)
            }
        }
        .appListStyle()
        .safeAreaInset(edge: .bottom) {
            HStack(spacing: 12) {
                if index > 0 { Button("Back") { index -= 1 }.buttonStyle(AppSecondaryButtonStyle()) }
                Button(index + 1 == count ? "Finish" : "Next") { index += 1 }.buttonStyle(AppPrimaryButtonStyle())
            }
            .padding(16)
            .background(AppTheme.background)
        }
    }

    private func recap(_ steps: [GoalCheckInStep]) -> some View {
        let results = steps.compactMap { step in model.goal(id: step.id).map { (goal: $0, outcome: step.outcome($0)) } }
        let hit = results.filter { $0.outcome == .hit }.map { $0.goal }
        let moved = results.filter { $0.outcome == .moved }.map { $0.goal }
        let next = results.filter { $0.outcome == .next }.map { $0.goal }
        return List {
            Section {
                VStack(spacing: 10) {
                    Image(systemName: "sparkles").font(.largeTitle).foregroundStyle(AppTheme.clay).accessibilityHidden(true)
                    Text("All checked in").font(.system(.title, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
                    Text(hit.isEmpty ? "A minute well spent. Here’s where things stand." : "Look what you’ve done.")
                        .foregroundStyle(AppTheme.secondary)
                }
                .multilineTextAlignment(.center)
                .frame(maxWidth: .infinity)
            }
            .listRowBackground(Color.clear)
            recapSection("Hit", goals: hit)
            recapSection("Moved forward", goals: moved)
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

    @ViewBuilder
    private func recapSection(_ title: String, goals: [Goal]) -> some View {
        if !goals.isEmpty {
            Section(title) {
                ForEach(goals) { GoalRow(goal: $0, names: nil).padding(.vertical, 4) }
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
