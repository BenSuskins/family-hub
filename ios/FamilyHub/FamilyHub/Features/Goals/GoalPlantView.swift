import SwiftUI
import FamilyHubKit

/// A flower that grows with a goal and blooms when it is hit.
struct GoalPlantView: View {
    let variety: GoalPlantVariety
    let fraction: Double
    let isComplete: Bool
    var isPaused = false
    var size: CGFloat = 60
    /// Off where a completed goal is already marked beside the plant.
    var showsTick = true
    /// Moves without stopping, so only use it where a single plant is on screen.
    var sways = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        swaying.keyframeAnimator(initialValue: CGSize(width: 1, height: 1), trigger: reduceMotion ? 0 : fraction) { content, scale in
            content.scaleEffect(scale, anchor: .bottom)
        } keyframes: { _ in
            KeyframeTrack(\.width) {
                CubicKeyframe(1.1, duration: 0.12)
                CubicKeyframe(0.94, duration: 0.14)
                SpringKeyframe(1, duration: 0.4, spring: .bouncy)
            }
            KeyframeTrack(\.height) {
                CubicKeyframe(0.88, duration: 0.12)
                CubicKeyframe(1.1, duration: 0.14)
                SpringKeyframe(1, duration: 0.4, spring: .bouncy)
            }
        }
        .overlay(alignment: .bottomTrailing) { if showsTick { tick } }
        .saturation(isPaused ? 0.3 : 1)
        .opacity(isPaused ? 0.65 : 1)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.4), value: fraction)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.4), value: isComplete)
        .accessibilityHidden(true)
    }

    @ViewBuilder
    private var swaying: some View {
        if sways && !reduceMotion {
            drawing.phaseAnimator([-5.0, 5.0]) { content, angle in
                content.rotationEffect(.degrees(angle), anchor: UnitPoint(x: 0.5, y: 0.97))
            } animation: { _ in .easeInOut(duration: 1.8) }
        } else {
            drawing
        }
    }

    private var drawing: some View {
        GoalPlantDrawing(variety: variety, fraction: fraction, isComplete: isComplete, size: size)
    }

    private var tick: some View {
        Image(systemName: "checkmark")
            .font(.system(size: size * 0.15, weight: .bold))
            .foregroundStyle(AppTheme.onAccent)
            .frame(width: size * 0.3, height: size * 0.3)
            .background(AppTheme.accent, in: Circle())
            .scaleEffect(isComplete ? 1 : 0.01)
            .opacity(isComplete ? 1 : 0)
    }
}

extension GoalPlantView {
    init(goal: Goal, period: GoalPeriod?, size: CGFloat = 60, showsTick: Bool = true) {
        self.init(variety: goal.variety, fraction: period?.fraction ?? 0, isComplete: period?.isComplete ?? false,
                  isPaused: goal.status == .paused, size: size, showsTick: showsTick)
    }
}

/// Petals that burst from the top of the screen once, when a goal is hit.
struct GoalPetalBurst: View {
    let variety: GoalPlantVariety
    @State private var start = Date()
    @State private var isFinished = false
    private static let duration = 1.6
    private static let count = 30

    var body: some View {
        ZStack {
            if !isFinished {
                TimelineView(.animation) { timeline in
                    let elapsed = timeline.date.timeIntervalSince(start)
                    Canvas { context, size in
                        for index in 0..<Self.count { draw(index, at: elapsed, in: &context, size: size) }
                    }
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .allowsHitTesting(false)
        .accessibilityHidden(true)
        .task {
            do { try await Task.sleep(for: .seconds(Self.duration)) } catch { return }
            isFinished = true
        }
    }

    private func draw(_ index: Int, at elapsed: TimeInterval, in context: inout GraphicsContext, size: CGSize) {
        let time = min(max(elapsed, 0), Self.duration)
        // Two unrelated steps, so petals look scattered without random numbers.
        let spread = (Double(index) * 0.618).truncatingRemainder(dividingBy: 1)
        let lift = (Double(index) * 0.755).truncatingRemainder(dividingBy: 1)
        let width = Double(size.width)
        let travel: Double = (spread - 0.5) * width * 1.1
        let x: Double = width / 2 + travel * (1 - exp(-3 * time))
        let speed: Double = -120 - 160 * lift
        let y: Double = 60 + speed * time + 330 * time * time
        let fade: Double = min(1, (Self.duration - time) / 0.5)
        let turn: Double = spread * 360 + time * 260 * (lift - 0.5)
        let colors = [variety.petal, GoalPalette.petalGold, GoalPalette.leaf]
        var petal = context
        petal.opacity = fade
        petal.translateBy(x: x, y: y)
        petal.rotate(by: .degrees(turn))
        petal.fill(Path(ellipseIn: CGRect(x: -4, y: -7, width: 8, height: 14)), with: .color(colors[index % colors.count]))
    }
}

#Preview {
    ScrollView {
        ForEach(GoalPlantVariety.allCases, id: \.self) { variety in
            HStack {
                ForEach([0, 0.2, 0.4, 0.8, 1], id: \.self) { fraction in
                    GoalPlantView(variety: variety, fraction: fraction, isComplete: fraction == 1, size: 68)
                }
            }
        }
    }
    .groupedBackground()
}
