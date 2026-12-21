import SwiftUI
import FamilyHubKit

extension GoalMeasure {
    var symbol: String {
        switch self {
        case .count: return "number"
        case .done: return "checkmark"
        case .milestones: return "checklist"
        case .value: return "chart.line.uptrend.xyaxis"
        }
    }
}

/// Fills as progress is logged and shows a tick when it closes.
struct GoalRing: View {
    let fraction: Double
    let isComplete: Bool
    var symbol = "target"
    var size: CGFloat = 52
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        ZStack {
            Circle().stroke(AppTheme.border, lineWidth: size * 0.12)
            Circle()
                .trim(from: 0, to: isComplete ? 1 : min(max(fraction, 0), 1))
                .stroke(AppTheme.accent, style: StrokeStyle(lineWidth: size * 0.12, lineCap: .round))
                .rotationEffect(.degrees(-90))
            Image(systemName: isComplete ? "checkmark" : symbol)
                .font(.system(size: size * 0.32, weight: .bold))
                .foregroundStyle(isComplete ? AppTheme.accent : AppTheme.secondary)
                .symbolEffect(.bounce, value: reduceMotion ? false : isComplete)
        }
        .padding(size * 0.06)
        .frame(width: size, height: size)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.3), value: fraction)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.3), value: isComplete)
        .accessibilityHidden(true)
    }
}

/// Recent results, oldest first. Each state has its own shape, so colour is not the only cue.
struct GoalDots: View {
    let results: [GoalResult]

    var body: some View {
        HStack(spacing: 5) {
            ForEach(results, id: \.start) { result in
                Group {
                    switch result.state {
                    case .completed: Circle().fill(AppTheme.accent)
                    case .missed: Circle().strokeBorder(AppTheme.secondary, lineWidth: 1.5)
                    case .paused: Capsule().fill(AppTheme.secondary).frame(height: 2)
                    case .active: Circle().strokeBorder(AppTheme.accent, style: StrokeStyle(lineWidth: 1.5, dash: [2, 2]))
                    }
                }
                .frame(width: 10, height: 10)
            }
        }
        .accessibilityHidden(true)
    }
}

struct GoalRow: View {
    let goal: Goal
    let names: String?

    var body: some View {
        HStack(spacing: 14) {
            GoalRing(fraction: goal.focusPeriod?.fraction ?? 0, isComplete: goal.focusPeriod?.isComplete ?? false, symbol: goal.measure.symbol)
            VStack(alignment: .leading, spacing: 3) {
                Text(goal.title).font(.headline).foregroundStyle(AppTheme.ink)
                if let period = goal.focusPeriod {
                    if goal.measure != .done {
                        Text(goal.progressText(period)).font(.subheadline).foregroundStyle(AppTheme.ink)
                    }
                    Text(goal.paceText(period)).font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
                if let names { Text(names).font(.caption).foregroundStyle(AppTheme.secondary) }
                if goal.repeating && goal.recent.count > 1 {
                    HStack(spacing: 8) {
                        GoalDots(results: goal.recent)
                        if let streak = goal.streakText {
                            Label(streak, systemImage: "flame.fill").font(.caption.weight(.semibold)).foregroundStyle(AppTheme.clay)
                        }
                    }
                    .padding(.top, 2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .accessibilityElement(children: .combine)
        .accessibilityValue(goal.recentText ?? "")
    }
}

/// Logs in one tap when the next step is obvious, and opens the log sheet otherwise.
struct GoalQuickButton: View {
    let goal: Goal
    let model: GoalsViewModel
    let openSheet: () -> Void

    private var isQuick: Bool { goal.measure == .count || goal.measure == .done }

    var body: some View {
        if let period = goal.focusPeriod, goal.loggablePeriods.contains(where: { $0.id == period.id }), !period.isComplete {
            Button {
                if isQuick { Task { await model.quickLog(goal) } } else { openSheet() }
            } label: {
                Group {
                    if goal.measure == .count {
                        Text("+1").font(.headline)
                    } else {
                        Image(systemName: goal.measure == .done ? "checkmark" : "square.and.pencil").font(.headline)
                    }
                }
                .foregroundStyle(AppTheme.accent)
                .frame(width: 48, height: 44)
                .background(AppTheme.sage, in: Capsule())
            }
            .buttonStyle(.plain)
            .disabled(model.savingGoalIDs.contains(goal.id))
            .accessibilityLabel(goal.measure == .count ? "Add 1 to \(goal.title)" : goal.measure == .done ? "Mark \(goal.title) done" : "Log progress for \(goal.title)")
        }
    }
}

struct GoalCelebrationModifier: ViewModifier {
    @Bindable var model: GoalsViewModel
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content
            .overlay(alignment: .top) {
                ZStack {
                    if let celebration = model.celebration {
                        HStack(spacing: 14) {
                            Image(systemName: "star.fill")
                                .font(.title2)
                                .foregroundStyle(AppTheme.clay)
                                .accessibilityHidden(true)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(celebration.title).font(.headline).foregroundStyle(AppTheme.ink)
                                Text(celebration.detail).font(.subheadline).foregroundStyle(AppTheme.secondary)
                            }
                            Spacer(minLength: 0)
                        }
                        .padding(16)
                        .background(AppTheme.surface, in: RoundedRectangle(cornerRadius: 24))
                        .shadow(color: .black.opacity(0.15), radius: 16, y: 6)
                        .padding(.horizontal, 16)
                        .padding(.top, 8)
                        .accessibilityElement(children: .combine)
                        .onTapGesture { model.celebration = nil }
                        .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
                    }
                }
                .animation(reduceMotion ? nil : .spring(duration: 0.5, bounce: 0.35), value: model.celebration)
            }
            .task(id: model.celebration?.id) {
                guard let celebration = model.celebration else { return }
                do { try await Task.sleep(for: .seconds(4)) } catch { return }
                if model.celebration?.id == celebration.id { model.celebration = nil }
            }
    }
}

extension View {
    func goalCelebration(_ model: GoalsViewModel) -> some View { modifier(GoalCelebrationModifier(model: model)) }
}
