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

/// One result as a small plant.
struct GoalResultPlant: View {
    let result: GoalResult
    let variety: GoalPlantVariety
    /// Progress in the current period.
    let fraction: Double
    let isLatest: Bool

    var body: some View {
        VStack(spacing: 2) {
            Group {
                switch result.state {
                case .completed: plant(1)
                case .active: plant(max(fraction, 0.1))
                case .missed: plant(0.1).opacity(0.5)
                case .paused: Capsule().fill(AppTheme.secondary).frame(width: 12, height: 2)
                }
            }
            // The plant's own frame is wider than what it draws.
            .frame(width: 30, height: 52)
            Text("Now").font(.caption).foregroundStyle(AppTheme.secondary).fixedSize().opacity(isLatest ? 1 : 0)
        }
        .accessibilityHidden(true)
    }

    private func plant(_ fraction: Double) -> some View {
        GoalPlantView(variety: variety, fraction: fraction, isComplete: result.state == .completed, size: 52, showsTick: false)
    }
}

/// The goal's name, large enough to wrap instead of being cut short in the title bar.
struct GoalHeading: View {
    let goal: Goal
    var caption: String?

    var body: some View {
        Section {
            VStack(alignment: .leading, spacing: 4) {
                if let caption { Text(caption).font(.subheadline).foregroundStyle(AppTheme.secondary) }
                Text(goal.title).font(.system(.title, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
                    .accessibilityAddTraits(.isHeader)
            }
        }
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets(top: 0, leading: 6, bottom: 0, trailing: 6))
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

/// A flower for a goal that was hit, or a sprout for one still growing. Matches `WarmIcon`.
struct GoalFlowerIcon: View {
    let variety: GoalPlantVariety
    var isBloom = true

    var body: some View {
        ZStack {
            if isBloom { GoalFlower(variety: variety, size: 30) } else { GoalSprout(size: 26) }
        }
        .frame(width: 42, height: 42)
        .background(AppTheme.iconBackground, in: RoundedRectangle(cornerRadius: 14))
        .accessibilityHidden(true)
    }
}

/// A list row with a flower, laid out like the app's other icon rows.
struct GoalFlowerRow: View {
    let variety: GoalPlantVariety
    var isBloom = true
    let title: String
    let subtitle: String
    var names: String?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        HStack(spacing: 16) {
            if !dynamicTypeSize.isAccessibilitySize { GoalFlowerIcon(variety: variety, isBloom: isBloom) }
            VStack(alignment: .leading, spacing: 4) {
                Text(title).font(.headline).foregroundStyle(AppTheme.ink)
                Text(subtitle).font(.subheadline).foregroundStyle(AppTheme.secondary)
                if let names { Text(names).font(.caption).foregroundStyle(AppTheme.secondary) }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
        .frame(minHeight: 56)
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }
}

/// Floats a small reward up from where it is placed, each time `trigger` changes.
struct GoalReward<Content: View>: View {
    let trigger: Int
    @ViewBuilder let content: Content

    var body: some View {
        content
            .font(.system(.title3, design: .rounded, weight: .bold))
            .foregroundStyle(AppTheme.accent)
            .fixedSize()
            .frame(width: 0, height: 0)
            .keyframeAnimator(initialValue: GoalRewardMotion(), trigger: trigger) { content, motion in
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
}

private struct GoalRewardMotion { var rise: CGFloat = 0, opacity = 0.0 }

extension Goal {
    /// How often this goal was hit. Only for goals with at least one win.
    var winText: String {
        guard repeating else {
            let day = APIDate.parse(lastCompletedAt)?.formatted(date: .abbreviated, time: .omitted)
            return day.map { "Hit on \($0)" } ?? "Goal hit"
        }
        let times = wins == 1 ? "Hit once" : "Hit \(wins) times"
        return bestStreak > 1 ? "\(times) · best run \(bestStreak) \(period.noun)s" : times
    }
}

/// Logs in one tap when the next step is obvious, and opens the log sheet otherwise.
struct GoalQuickButton: View {
    let goal: Goal
    let model: GoalsViewModel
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

    private var reward: some View {
        GoalReward(trigger: taps) {
            if goal.measure == .count { Text("+1") } else { Image(systemName: "leaf.fill") }
        }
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
                .foregroundStyle(AppTheme.accent)
                .frame(width: 48, height: 44)
                .background(AppTheme.sage, in: Capsule())
                // Keeps the button visible on a card that has filled with sage.
                .overlay { Capsule().stroke(AppTheme.surface, lineWidth: 2) }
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
