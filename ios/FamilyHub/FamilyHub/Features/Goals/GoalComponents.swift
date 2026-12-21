import SwiftUI
import FamilyHubKit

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
            GoalPlantView(goal: goal, period: goal.focusPeriod)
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
    /// Matches the button to a goal card. Rows use the standard colour.
    var variety: GoalPlantVariety?
    let openSheet: () -> Void

    /// Counts saved taps, so a refresh does not replay the animation.
    @State private var taps = 0
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isQuick: Bool { goal.measure == .count || goal.measure == .done }

    var body: some View {
        // The reward outlives the button, which goes away when the goal is hit.
        ZStack {
            button
            reward
        }
    }

    private struct RewardMotion { var rise: CGFloat = 0, opacity = 0.0 }

    private var reward: some View {
        Group {
            if goal.measure == .count { Text("+1") } else { Image(systemName: "leaf.fill") }
        }
        .font(.system(.title3, design: .rounded, weight: .bold))
        .foregroundStyle(AppTheme.accent)
        .fixedSize()
        .frame(width: 0, height: 0)
        .keyframeAnimator(initialValue: RewardMotion(), trigger: taps) { content, motion in
            content.offset(y: -motion.rise).opacity(motion.opacity)
        } keyframes: { _ in
            KeyframeTrack(\.rise) {
                LinearKeyframe(14, duration: 0.1)
                CubicKeyframe(42, duration: 0.7)
            }
            KeyframeTrack(\.opacity) {
                LinearKeyframe(1, duration: 0.1)
                LinearKeyframe(1, duration: 0.35)
                LinearKeyframe(0, duration: 0.35)
            }
        }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }

    @ViewBuilder
    private var button: some View {
        if let period = goal.focusPeriod, goal.loggablePeriods.contains(where: { $0.id == period.id }), !period.isComplete {
            Button {
                guard isQuick else { return openSheet() }
                Task {
                    if await model.quickLog(goal), !reduceMotion { taps += 1 }
                }
            } label: {
                Group {
                    if goal.measure == .count {
                        Text("+1").font(.headline)
                    } else {
                        Image(systemName: goal.measure == .done ? "checkmark" : "square.and.pencil").font(.headline)
                    }
                }
                .foregroundStyle(variety == nil ? AppTheme.accent : AppTheme.ink)
                .frame(width: variety == nil ? 48 : 44, height: 44)
                .background(variety.map { AppTheme.surface.mix(with: $0.petal, by: 0.6) } ?? AppTheme.sage, in: Capsule())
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
                            GoalPlantView(variety: celebration.variety, fraction: 1, isComplete: true, size: 52)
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
            .overlay {
                if let celebration = model.celebration, !reduceMotion {
                    GoalPetalBurst(variety: celebration.variety).id(celebration.id)
                }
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
