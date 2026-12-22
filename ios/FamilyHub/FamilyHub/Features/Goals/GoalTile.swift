import SwiftUI
import FamilyHubKit

/// A goal card that opens the goal, with a quick action in its corner.
struct GoalTile: View {
    let goal: Goal
    let names: String?
    let model: GoalsViewModel
    let open: () -> Void
    let openLog: () -> Void

    var body: some View {
        // The card and its quick action are separate buttons.
        Button(action: open) { GoalCard(goal: goal, names: names) }
            .buttonStyle(.plain)
            .accessibilityLabel(spokenText)
            .overlay(alignment: .topTrailing) {
                if model.isMine(goal) {
                    GoalQuickButton(goal: goal, model: model, openSheet: openLog).padding(8)
                }
            }
    }

    private var spokenText: String {
        var parts: [String?] = [goal.title]
        if let period = goal.focusPeriod {
            if goal.measure != .done { parts.append(goal.progressText(period)) }
            parts.append(goal.paceText(period))
        }
        parts += [names, goal.streakText, goal.recentText]
        return parts.compactMap { $0 }.joined(separator: ", ")
    }
}

/// A small card that fills as its goal's flower grows. The form also uses it as a preview.
struct GoalCard: View {
    let goal: Goal
    let names: String?
    @ScaledMetric(relativeTo: .headline) private var height: CGFloat = 156
    @Environment(\.colorSchemeContrast) private var contrast

    private var period: GoalPeriod? { goal.focusPeriod }
    private var card: RoundedRectangle { RoundedRectangle(cornerRadius: 28) }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                GoalRing(goal: goal, period: period)
                if goal.streakText != nil {
                    HStack(spacing: 3) {
                        Image(systemName: "flame.fill")
                        Text("\(goal.streak)")
                    }
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(AppTheme.clay)
                }
            }
            .frame(minHeight: 44)
            Spacer(minLength: 8)
            HStack(alignment: .bottom, spacing: 4) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(goal.title).font(.headline).foregroundStyle(AppTheme.ink).lineLimit(3)
                    if let detail { Text(detail).font(.footnote) }
                    if let names { Text(names).font(.caption).lineLimit(1) }
                }
                .multilineTextAlignment(.leading)
                .foregroundStyle(AppTheme.secondary)
                .frame(maxWidth: .infinity, alignment: .leading)
                GoalPlantView(goal: goal, period: period, size: 64, showsTick: false)
                    .padding(.horizontal, -8)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, minHeight: height, alignment: .topLeading)
        .background { GoalFill(goal: goal, period: period) }
        .clipShape(card)
        .overlay { if contrast == .increased { card.stroke(Color.primary, lineWidth: 1) } }
        .contentShape(card)
    }

    /// Progress while the goal is running, and otherwise what is happening with it.
    private var detail: String? {
        guard let period else { return nil }
        let isRunning = period.current && !period.isComplete && goal.status == .active && goal.measure != .done
        return isRunning ? goal.progressText(period) : goal.paceText(period)
    }
}

/// The large version of a goal's card, for screens about one goal.
struct GoalHero: View {
    let goal: Goal
    let period: GoalPeriod?
    @Environment(\.colorSchemeContrast) private var contrast

    private var card: RoundedRectangle { RoundedRectangle(cornerRadius: 28) }

    var body: some View {
        VStack(spacing: 4) {
            if let period {
                GoalPlantView(goal: goal, period: period, size: 148, showsTick: false).padding(.bottom, 6)
                Text(goal.progressText(period)).font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
                Text(goal.paceText(period)).foregroundStyle(AppTheme.secondary)
            } else {
                // The goal has finished, so only its result is left to show.
                GoalPlantView(variety: goal.variety, fraction: 1, isComplete: goal.wins > 0, size: 148, showsTick: false).padding(.bottom, 6)
                Text(goal.wins > 0 ? goal.winText : "This goal has finished").font(.headline).foregroundStyle(AppTheme.ink)
            }
            if let streak = goal.streakText {
                Label(streak, systemImage: "flame.fill").font(.subheadline.weight(.semibold)).foregroundStyle(AppTheme.clay)
            }
        }
        .multilineTextAlignment(.center)
        .padding(.horizontal, 16)
        .padding(.vertical, 18)
        .frame(maxWidth: .infinity)
        .background { GoalFill(goal: goal, period: period) }
        .clipShape(card)
        .overlay { if contrast == .increased { card.stroke(Color.primary, lineWidth: 1) } }
        .accessibilityElement(children: .combine)
    }
}

/// The card surface, with a sage wave that rises with progress.
private struct GoalFill: View {
    let goal: Goal
    let period: GoalPeriod?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var level: Double {
        guard let period else { return goal.wins > 0 ? 1.1 : 0 }
        return period.isComplete ? 1.1 : 0.72 * min(max(period.fraction, 0), 1)
    }

    var body: some View {
        ZStack {
            AppTheme.surface
            GoalWave(level: level).fill(AppTheme.sage)
        }
        .animation(reduceMotion ? nil : .spring(duration: 0.8, bounce: 0.35), value: level)
    }
}

/// The amount logged so far, inside a ring that closes when the goal is hit.
private struct GoalRing: View {
    let goal: Goal
    let period: GoalPeriod?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isComplete: Bool { period?.isComplete ?? false }
    private var fraction: Double { isComplete ? 1 : min(max(period?.fraction ?? 0, 0), 1) }

    var body: some View {
        ZStack {
            Circle().fill(isComplete ? AppTheme.accent : AppTheme.surface)
            Circle().inset(by: 1.5).stroke(AppTheme.border, lineWidth: 3)
            Circle().inset(by: 1.5).trim(from: 0, to: fraction)
                .stroke(AppTheme.accent, style: StrokeStyle(lineWidth: 3, lineCap: .round))
                .rotationEffect(.degrees(-90))
            Group {
                if isComplete {
                    Image(systemName: "checkmark").foregroundStyle(AppTheme.onAccent)
                } else if goal.measure == .done {
                    Image(systemName: "leaf").foregroundStyle(AppTheme.accent)
                } else {
                    Text(amount).foregroundStyle(AppTheme.ink).contentTransition(.numericText())
                }
            }
            .font(.system(size: 14, weight: .bold, design: .rounded))
            .lineLimit(1)
            .minimumScaleFactor(0.6)
            .padding(5)
        }
        .frame(width: 38, height: 38)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.3), value: fraction)
    }

    /// Large numbers do not fit, so they show as a percentage.
    private var amount: String {
        guard let period else { return "" }
        if goal.measure == .value || period.progress >= 100 { return "\(Int(fraction * 100))%" }
        return GoalNumber.text(period.progress)
    }
}

/// Fills from the bottom up to `level`, where 1 is the top edge.
private struct GoalWave: Shape {
    var level: Double
    var animatableData: Double {
        get { level }
        set { level = newValue }
    }

    func path(in rect: CGRect) -> Path {
        let top = rect.maxY - rect.height * CGFloat(level)
        return Path { path in
            guard level > 0 else { return }
            path.move(to: CGPoint(x: rect.minX, y: top))
            path.addCurve(to: CGPoint(x: rect.maxX, y: top),
                          control1: CGPoint(x: rect.minX + rect.width * 0.35, y: top - 10),
                          control2: CGPoint(x: rect.minX + rect.width * 0.65, y: top + 10))
            path.addLine(to: CGPoint(x: rect.maxX, y: rect.maxY))
            path.addLine(to: CGPoint(x: rect.minX, y: rect.maxY))
            path.closeSubpath()
        }
    }
}
