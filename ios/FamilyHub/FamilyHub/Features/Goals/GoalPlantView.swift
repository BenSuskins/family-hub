import SwiftUI
import FamilyHubKit

extension GoalPlantVariety {
    var petal: Color {
        switch self {
        case .daisy: return AppTheme.petalCream
        case .tulip: return AppTheme.petalRose
        case .sunflower: return AppTheme.petalGold
        case .bluebell: return AppTheme.petalBlue
        case .cactus: return AppTheme.petalPink
        }
    }
}

/// A potted plant that grows with a goal and blooms when it is hit.
/// Shapes are placed on a 100 by 100 grid and scaled to `size`.
struct GoalPlantView: View {
    let variety: GoalPlantVariety
    let fraction: Double
    let isComplete: Bool
    var isPaused = false
    var size: CGFloat = 60
    /// Moves without stopping, so only use it where a single plant is on screen.
    var sways = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var unit: CGFloat { size / 100 }
    private var stage: GoalPlantStage { GoalPlantStage(fraction: fraction, isComplete: isComplete) }
    /// A sprout is always tall enough to see.
    private var growth: CGFloat {
        switch stage {
        case .seed: return 0
        case .bloom: return 1
        default: return 0.25 + 0.75 * CGFloat(min(max(fraction, 0), 1))
        }
    }
    private static let soil: CGFloat = 70
    private static let tallest: CGFloat = 46
    private var top: CGFloat { Self.soil - Self.tallest * growth }

    var body: some View {
        ZStack {
            swaying
            pot
        }
        .frame(width: size, height: size)
        .keyframeAnimator(initialValue: CGSize(width: 1, height: 1), trigger: reduceMotion ? 0 : fraction) { content, scale in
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
        .overlay(alignment: .bottomTrailing) { tick }
        .saturation(isPaused ? 0.3 : 1)
        .opacity(isPaused ? 0.65 : 1)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.4), value: fraction)
        .animation(reduceMotion ? nil : .spring(duration: 0.6, bounce: 0.4), value: isComplete)
        .accessibilityHidden(true)
    }

    @ViewBuilder
    private var swaying: some View {
        if sways && !reduceMotion {
            plant.phaseAnimator([-5.0, 5.0]) { content, angle in
                content.rotationEffect(.degrees(angle), anchor: UnitPoint(x: 0.5, y: Self.soil / 100))
            } animation: { _ in .easeInOut(duration: 1.8) }
        } else {
            plant
        }
    }

    private var plant: some View {
        ZStack {
            if variety == .cactus { cactus } else { stem }
            bud
            flower
        }
        .frame(width: size, height: size)
    }

    // MARK: - Parts

    private var stem: some View {
        ZStack {
            Capsule()
                .fill(AppTheme.leaf)
                .frame(width: 5 * unit, height: (Self.tallest * growth + 4) * unit)
                .position(x: 50 * unit, y: (top + (Self.tallest * growth + 4) / 2) * unit)
            leaves(width: 15, height: 8)
                .part(isShown: stage == .sprout || stage == .leafy, anchor: UnitPoint(x: 0.5, y: 0.5))
                .position(x: 50 * unit, y: (top + 1) * unit)
            leaves(width: 21, height: 10)
                .part(isShown: stage >= .leafy, anchor: UnitPoint(x: 0.5, y: 0.5))
                .position(x: 50 * unit, y: 60 * unit)
        }
    }

    private func leaves(width: CGFloat, height: CGFloat) -> some View {
        HStack(spacing: 0) {
            LeafShape().fill(AppTheme.leaf).scaleEffect(x: -1).rotationEffect(.degrees(22), anchor: .trailing)
            LeafShape().fill(AppTheme.leaf).rotationEffect(.degrees(-22), anchor: .leading)
        }
        .frame(width: 2 * width * unit, height: height * unit)
    }

    private var cactus: some View {
        let height = stage == .seed ? 0 : Self.tallest * growth + 6
        return ZStack {
            CactusArm()
                .stroke(AppTheme.leaf, style: StrokeStyle(lineWidth: 8 * unit, lineCap: .round, lineJoin: .round))
                .frame(width: 14 * unit, height: 14 * unit)
                .part(isShown: stage >= .leafy, anchor: .bottomLeading)
                .position(x: 64 * unit, y: 48 * unit)
            CactusArm()
                .stroke(AppTheme.leaf, style: StrokeStyle(lineWidth: 8 * unit, lineCap: .round, lineJoin: .round))
                .frame(width: 12 * unit, height: 11 * unit)
                .scaleEffect(x: -1)
                .part(isShown: stage >= .bud, anchor: .bottomTrailing)
                .position(x: 37 * unit, y: 53 * unit)
            Capsule()
                .fill(AppTheme.leaf)
                .overlay {
                    HStack(spacing: 5 * unit) {
                        ForEach(0..<2, id: \.self) { _ in Capsule().fill(AppTheme.surface.opacity(0.35)).frame(width: 1.5 * unit) }
                    }
                    .padding(.vertical, 8 * unit)
                }
                .clipShape(Capsule())
                .frame(width: 20 * unit, height: height * unit)
                .position(x: 50 * unit, y: (Self.soil + 4 - height / 2) * unit)
        }
    }

    private var bud: some View {
        Ellipse()
            .fill(variety.petal)
            .frame(width: 11 * unit, height: 15 * unit)
            .part(isShown: stage == .bud, anchor: .bottom)
            .position(x: 50 * unit, y: (top - 3) * unit)
    }

    private var flower: some View {
        GoalFlower(variety: variety, size: 38 * unit)
            .part(isShown: stage == .bloom, anchor: UnitPoint(x: 0.5, y: 0.6))
            .position(x: 50 * unit, y: (top - 3) * unit)
    }

    private var pot: some View {
        ZStack {
            Ellipse()
                .fill(AppTheme.soil)
                .frame(width: 32 * unit, height: 9 * unit)
                .position(x: 50 * unit, y: 72 * unit)
            Ellipse()
                .fill(AppTheme.petalGold)
                .overlay { Ellipse().stroke(AppTheme.petalEdge, lineWidth: unit) }
                .frame(width: 12 * unit, height: 9 * unit)
                .rotationEffect(.degrees(-20))
                .part(isShown: stage == .seed, anchor: .center)
                .position(x: 50 * unit, y: 66 * unit)
            PotShape()
                .fill(AppTheme.pot)
                .frame(width: 34 * unit, height: 23 * unit)
                .position(x: 50 * unit, y: 86.5 * unit)
            RoundedRectangle(cornerRadius: 3 * unit)
                .fill(AppTheme.potRim)
                .frame(width: 42 * unit, height: 8 * unit)
                .position(x: 50 * unit, y: 76 * unit)
        }
        .frame(width: size, height: size)
    }

    private var tick: some View {
        Image(systemName: "checkmark")
            .font(.system(size: size * 0.15, weight: .bold))
            .foregroundStyle(AppTheme.onAccent)
            .frame(width: size * 0.3, height: size * 0.3)
            .background(AppTheme.accent, in: Circle())
            .part(isShown: isComplete, anchor: .center)
    }
}

extension GoalPlantView {
    init(goal: Goal, period: GoalPeriod?, size: CGFloat = 60) {
        self.init(variety: GoalPlantVariety(goalID: goal.id), fraction: period?.fraction ?? 0, isComplete: period?.isComplete ?? false,
                  isPaused: goal.status == .paused, size: size)
    }
}

private extension View {
    /// Keeps every part in place at all times, so parts can spring in and out as the plant grows.
    func part(isShown: Bool, anchor: UnitPoint) -> some View {
        scaleEffect(isShown ? 1 : 0.01, anchor: anchor).opacity(isShown ? 1 : 0)
    }
}

/// The open flower on its own.
struct GoalFlower: View {
    let variety: GoalPlantVariety
    let size: CGFloat

    var body: some View {
        ZStack {
            switch variety {
            case .daisy:
                petals(count: 9, width: 0.2)
                centre(AppTheme.petalGold, width: 0.3)
            case .sunflower:
                petals(count: 13, width: 0.19)
                centre(AppTheme.soil, width: 0.42)
            case .cactus:
                petals(count: 6, width: 0.32)
                centre(AppTheme.petalGold, width: 0.22)
            case .tulip:
                TulipShape().fill(variety.petal).frame(width: size * 0.72, height: size * 0.8)
            case .bluebell:
                bell.rotationEffect(.degrees(24)).offset(x: -size * 0.3, y: size * 0.1)
                bell.rotationEffect(.degrees(-24)).offset(x: size * 0.3, y: size * 0.1)
                bell.offset(y: -size * 0.12)
            }
        }
        .frame(width: size, height: size)
    }

    private func petals(count: Int, width: CGFloat) -> some View {
        ForEach(0..<count, id: \.self) { index in
            Ellipse()
                .fill(variety.petal)
                .overlay { Ellipse().stroke(AppTheme.petalEdge, lineWidth: size * 0.015) }
                .frame(width: size * width, height: size * 0.46)
                .offset(y: -size * 0.27)
                .rotationEffect(.degrees(Double(index) / Double(count) * 360))
        }
    }

    private func centre(_ color: Color, width: CGFloat) -> some View {
        Circle().fill(color).frame(width: size * width, height: size * width)
    }

    private var bell: some View {
        BellShape()
            .fill(variety.petal)
            .overlay { BellShape().stroke(AppTheme.petalEdge, lineWidth: size * 0.015) }
            .frame(width: size * 0.42, height: size * 0.5)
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
        // Spread by the golden ratio, so petals look scattered without random numbers.
        let spread = (Double(index) * 0.618).truncatingRemainder(dividingBy: 1)
        let lift = (Double(index) * 0.382).truncatingRemainder(dividingBy: 1)
        let width = Double(size.width)
        let travel: Double = (spread - 0.5) * width * 1.1
        let x: Double = width / 2 + travel * (1 - exp(-3 * time))
        let speed: Double = -120 - 160 * lift
        let y: Double = 60 + speed * time + 330 * time * time
        let fade: Double = min(1, (Self.duration - time) / 0.5)
        let turn: Double = spread * 360 + time * 260 * (lift - 0.5)
        let colors = [variety.petal, AppTheme.petalGold, AppTheme.leaf]
        var petal = context
        petal.opacity = fade
        petal.translateBy(x: x, y: y)
        petal.rotate(by: .degrees(turn))
        petal.fill(Path(ellipseIn: CGRect(x: -4, y: -7, width: 8, height: 14)), with: .color(colors[index % colors.count]))
    }
}

// MARK: - Shapes

/// Points to the right from its leading edge.
private struct LeafShape: Shape {
    func path(in rect: CGRect) -> Path {
        Path { path in
            path.move(to: CGPoint(x: rect.minX, y: rect.midY))
            path.addQuadCurve(to: CGPoint(x: rect.maxX, y: rect.midY), control: CGPoint(x: rect.midX, y: rect.minY - rect.height * 0.5))
            path.addQuadCurve(to: CGPoint(x: rect.minX, y: rect.midY), control: CGPoint(x: rect.midX, y: rect.maxY + rect.height * 0.5))
        }
    }
}

private struct PotShape: Shape {
    func path(in rect: CGRect) -> Path {
        Path { path in
            path.move(to: CGPoint(x: rect.minX, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.maxX, y: rect.minY))
            path.addLine(to: CGPoint(x: rect.maxX - rect.width * 0.14, y: rect.maxY))
            path.addLine(to: CGPoint(x: rect.minX + rect.width * 0.14, y: rect.maxY))
            path.closeSubpath()
        }
    }
}

/// Goes out from the bottom left, then up.
private struct CactusArm: Shape {
    func path(in rect: CGRect) -> Path {
        Path { path in
            path.move(to: CGPoint(x: rect.minX, y: rect.maxY))
            path.addQuadCurve(to: CGPoint(x: rect.maxX, y: rect.minY), control: CGPoint(x: rect.maxX, y: rect.maxY))
        }
    }
}

private struct TulipShape: Shape {
    func path(in rect: CGRect) -> Path {
        func point(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: rect.minX + rect.width * x, y: rect.minY + rect.height * y) }
        return Path { path in
            path.move(to: point(0, 0.08))
            path.addLine(to: point(0.27, 0.34))
            path.addLine(to: point(0.5, 0))
            path.addLine(to: point(0.73, 0.34))
            path.addLine(to: point(1, 0.08))
            path.addCurve(to: point(0.5, 1), control1: point(1.05, 0.65), control2: point(0.85, 1))
            path.addCurve(to: point(0, 0.08), control1: point(0.15, 1), control2: point(-0.05, 0.65))
        }
    }
}

private struct BellShape: Shape {
    func path(in rect: CGRect) -> Path {
        func point(_ x: CGFloat, _ y: CGFloat) -> CGPoint { CGPoint(x: rect.minX + rect.width * x, y: rect.minY + rect.height * y) }
        return Path { path in
            path.move(to: point(0.5, 0))
            path.addCurve(to: point(1, 1), control1: point(0.95, 0), control2: point(0.75, 0.7))
            path.addLine(to: point(0.75, 0.84))
            path.addLine(to: point(0.5, 1))
            path.addLine(to: point(0.25, 0.84))
            path.addLine(to: point(0, 1))
            path.addCurve(to: point(0.5, 0), control1: point(0.25, 0.7), control2: point(0.05, 0))
        }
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
