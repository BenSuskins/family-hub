import SwiftUI
import FamilyHubKit

/// A goal's flower at one stage of growth, from seed to bloom. It does not move, so widgets can draw it.
/// Shapes are placed on a 100 by 100 grid and scaled to `size`.
struct GoalPlantDrawing: View {
    let variety: GoalPlantVariety
    let fraction: Double
    let isComplete: Bool
    let size: CGFloat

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
    private static let soil: CGFloat = 97
    private static let tallest: CGFloat = 70
    private var top: CGFloat { Self.soil - Self.tallest * growth }

    var body: some View {
        ZStack {
            stem
            bud
            flower
            seed
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }

    // MARK: - Parts

    private var stem: some View {
        ZStack {
            Capsule()
                .fill(GoalPalette.leaf)
                .frame(width: 5 * unit, height: (Self.tallest * growth) * unit)
                .position(x: 50 * unit, y: (top + Self.tallest * growth / 2) * unit)
            leaves(width: 17, height: 9)
                .part(isShown: stage == .sprout || stage == .leafy, anchor: UnitPoint(x: 0.5, y: 0.5))
                .position(x: 50 * unit, y: (top + 1) * unit)
            leaves(width: 24, height: 12)
                .part(isShown: stage >= .leafy, anchor: UnitPoint(x: 0.5, y: 0.5))
                .position(x: 50 * unit, y: 80 * unit)
        }
    }

    private func leaves(width: CGFloat, height: CGFloat) -> some View {
        HStack(spacing: 0) {
            LeafShape().fill(GoalPalette.leaf).scaleEffect(x: -1).rotationEffect(.degrees(22), anchor: .trailing)
            LeafShape().fill(GoalPalette.leaf).rotationEffect(.degrees(-22), anchor: .leading)
        }
        .frame(width: 2 * width * unit, height: height * unit)
    }

    private var bud: some View {
        Ellipse()
            .fill(variety.petal)
            .frame(width: 13 * unit, height: 18 * unit)
            .part(isShown: stage == .bud, anchor: .bottom)
            .position(x: 50 * unit, y: (top - 3) * unit)
    }

    private var flower: some View {
        GoalFlower(variety: variety, size: 46 * unit)
            .part(isShown: stage == .bloom, anchor: UnitPoint(x: 0.5, y: 0.6))
            .position(x: 50 * unit, y: (top - 3) * unit)
    }

    private var seed: some View {
        Ellipse()
            .fill(variety.petal)
            .overlay { Ellipse().stroke(GoalPalette.petalEdge, lineWidth: unit) }
            .frame(width: 16 * unit, height: 12 * unit)
            .rotationEffect(.degrees(-20))
            .part(isShown: stage == .seed, anchor: .center)
            .position(x: 50 * unit, y: 90 * unit)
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
                centre(GoalPalette.petalGold, width: 0.3)
            case .sunflower:
                petals(count: 13, width: 0.19)
                centre(GoalPalette.flowerCentre, width: 0.42)
            case .lupin:
                ForEach(0..<7, id: \.self) { index in
                    let width = size * (0.2 + 0.07 * CGFloat(index))
                    HStack(spacing: 0) {
                        lupinPetal(width: width / 2)
                        lupinPetal(width: width / 2).offset(y: size * 0.03)
                    }
                    .offset(y: size * (0.12 * CGFloat(index) - 0.42))
                }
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
                .overlay { Ellipse().stroke(GoalPalette.petalEdge, lineWidth: size * 0.015) }
                .frame(width: size * width, height: size * 0.46)
                .offset(y: -size * 0.27)
                .rotationEffect(.degrees(Double(index) / Double(count) * 360))
        }
    }

    private func centre(_ color: Color, width: CGFloat) -> some View {
        Circle().fill(color).frame(width: size * width, height: size * width)
    }

    private func lupinPetal(width: CGFloat) -> some View {
        Ellipse()
            .fill(variety.petal)
            .overlay { Ellipse().stroke(GoalPalette.petalEdge, lineWidth: size * 0.015) }
            .frame(width: width, height: size * 0.15)
    }

    private var bell: some View {
        BellShape()
            .fill(variety.petal)
            .overlay { BellShape().stroke(GoalPalette.petalEdge, lineWidth: size * 0.015) }
            .frame(width: size * 0.42, height: size * 0.5)
    }
}

/// Two leaves for a goal that is still growing, drawn on its own.
struct GoalSprout: View {
    let size: CGFloat

    var body: some View {
        ZStack {
            Capsule().fill(GoalPalette.leaf).frame(width: size * 0.09, height: size * 0.5).offset(y: size * 0.2)
            HStack(spacing: 0) {
                LeafShape().fill(GoalPalette.leaf).scaleEffect(x: -1).rotationEffect(.degrees(22), anchor: .trailing)
                LeafShape().fill(GoalPalette.leaf).rotationEffect(.degrees(-22), anchor: .leading)
            }
            .frame(width: size * 0.9, height: size * 0.38)
            .offset(y: -size * 0.02)
        }
        .frame(width: size, height: size)
    }
}

/// A plant on a rounded tile, the size of the app's row icons.
struct GoalPlantTile: View {
    let variety: GoalPlantVariety
    let fraction: Double
    let isComplete: Bool
    let background: Color
    var size: CGFloat = AppMetrics.iconTile

    var body: some View {
        GoalPlantDrawing(variety: variety, fraction: fraction, isComplete: isComplete, size: size * 0.86)
            .frame(width: size, height: size)
            .background(background, in: RoundedRectangle(cornerRadius: AppRadius.control))
    }
}

/// Progress as a thin bar. The track is see-through, so it still reads when a widget is tinted.
struct GoalProgressBar: View {
    let fraction: Double
    let tint: Color
    var height: CGFloat = 5

    var body: some View {
        Capsule()
            .fill(tint.opacity(0.18))
            .overlay {
                GeometryReader { proxy in
                    Capsule().fill(tint).frame(width: proxy.size.width * min(max(fraction, 0), 1))
                }
            }
            .frame(height: height)
            .accessibilityHidden(true)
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

/// Fills from the bottom up to `level`, where 1 is the top edge.
struct GoalWave: Shape {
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
