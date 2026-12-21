import SwiftUI
import FamilyHubKit

/// A card that fills with colour as its goal's flower grows.
struct GoalTile: View {
    let goal: Goal
    let names: String?
    let model: GoalsViewModel
    let open: () -> Void
    let openLog: () -> Void
    @ScaledMetric(relativeTo: .headline) private var height: CGFloat = 156
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.colorSchemeContrast) private var contrast

    private var variety: GoalPlantVariety { GoalPlantVariety(goalID: goal.id) }
    private var period: GoalPeriod? { goal.focusPeriod }
    private var isComplete: Bool { period?.isComplete ?? false }
    private var fraction: Double { period?.fraction ?? 0 }
    private var card: RoundedRectangle { RoundedRectangle(cornerRadius: 24) }

    var body: some View {
        // The card and its quick action are separate buttons.
        Button(action: open) {
            content
                .frame(maxWidth: .infinity, minHeight: height, alignment: .topLeading)
                .background { fill }
                .clipShape(card)
                .overlay { if contrast == .increased { card.stroke(AppTheme.ink, lineWidth: 1) } }
                .contentShape(card)
        }
        .buttonStyle(.plain)
        .accessibilityLabel(spokenText)
        .overlay(alignment: .topTrailing) {
            if model.isMine(goal) {
                GoalQuickButton(goal: goal, model: model, variety: variety, openSheet: openLog).padding(8)
            }
        }
    }

    private var content: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                GoalTileRing(goal: goal, period: period)
                if goal.streakText != nil {
                    Label("\(goal.streak)", systemImage: "flame.fill")
                        .labelStyle(.titleAndIcon)
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(AppTheme.ink)
                }
            }
            .frame(minHeight: 44)
            Spacer(minLength: 8)
            HStack(alignment: .bottom, spacing: 4) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(goal.title).font(.headline).lineLimit(3)
                    if let detail { Text(detail).font(.footnote) }
                    if let names { Text(names).font(.caption).lineLimit(1) }
                }
                .multilineTextAlignment(.leading)
                .foregroundStyle(AppTheme.ink)
                .frame(maxWidth: .infinity, alignment: .leading)
                GoalPlantView(goal: goal, period: period, size: 64, showsTick: false)
                    .padding(.horizontal, -8)
            }
        }
        .padding(12)
    }

    private var fill: some View {
        ZStack {
            AppTheme.surface.mix(with: variety.petal, by: 0.13)
            GoalWave(level: isComplete ? 1.1 : 0.72 * min(max(fraction, 0), 1))
                .fill(AppTheme.surface.mix(with: variety.petal, by: 0.42))
            RadialGradient(colors: [.white.opacity(0.45), .clear], center: UnitPoint(x: 0.82, y: 0.7), startRadius: 0, endRadius: 80)
                .opacity(isComplete ? 1 : 0)
        }
        .saturation(goal.status == .paused ? 0.3 : 1)
        .animation(reduceMotion ? nil : .spring(duration: 0.8, bounce: 0.35), value: fraction)
        .animation(reduceMotion ? nil : .spring(duration: 0.8, bounce: 0.35), value: isComplete)
    }

    /// Progress while the goal is running, and otherwise what is happening with it.
    private var detail: String? {
        guard let period else { return nil }
        let isRunning = period.current && !period.isComplete && goal.status == .active && goal.measure != .done
        return isRunning ? goal.progressText(period) : goal.paceText(period)
    }

    private var spokenText: String {
        var parts: [String?] = [goal.title]
        if let period {
            if goal.measure != .done { parts.append(goal.progressText(period)) }
            parts.append(goal.paceText(period))
        }
        parts += [names, goal.streakText, goal.recentText]
        return parts.compactMap { $0 }.joined(separator: ", ")
    }
}

/// The amount logged so far, inside a ring that closes when the goal is hit.
private struct GoalTileRing: View {
    let goal: Goal
    let period: GoalPeriod?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isComplete: Bool { period?.isComplete ?? false }
    private var fraction: Double { isComplete ? 1 : min(max(period?.fraction ?? 0, 0), 1) }

    var body: some View {
        ZStack {
            Circle().fill(isComplete ? AppTheme.ink : AppTheme.surface)
            Circle().inset(by: 1.5).stroke(AppTheme.ink.opacity(0.18), lineWidth: 3)
            Circle().inset(by: 1.5).trim(from: 0, to: fraction)
                .stroke(AppTheme.ink, style: StrokeStyle(lineWidth: 3, lineCap: .round))
                .rotationEffect(.degrees(-90))
            Group {
                if isComplete {
                    Image(systemName: "checkmark").foregroundStyle(AppTheme.surface)
                } else if goal.measure == .done {
                    Image(systemName: "leaf").foregroundStyle(AppTheme.ink)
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
