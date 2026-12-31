import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

struct GoalsWidget: Widget {
    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: WidgetKind.goals, intent: GoalsWidgetSettings.self, provider: GoalsProvider()) { entry in
            WidgetSurfaceReader {
                GoalsWidgetView(entry: entry)
                    .containerBackground(for: .widget) { GoalsBackground(entry: entry) }
            }
        }
        .familyHubWidget("Goals", "See your goals and log progress.", [.systemSmall, .systemMedium, .accessoryCircular])
    }
}

/// Opens the goal it shows, or the list when it shows several.
struct GoalsWidgetView: View {
    @Environment(\.widgetSurface) private var surface
    let entry: GoalsEntry

    var body: some View {
        GoalsFace(entry: entry)
            .widgetURL(surface.family == .systemMedium ? WidgetLink.goals : entry.items.first.map { WidgetLink.goal($0.id) } ?? WidgetLink.goals)
    }
}

struct GoalsFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: GoalsEntry

    /// Shown in place of the goals.
    private var message: String? {
        switch entry.status {
        case .signedOut: return "Open Family Hub to sign in"
        case .unavailable: return "Can't reach the hub"
        case .ok, .cached:
            if !entry.items.isEmpty { return nil }
            if entry.data.isOutOfDate(at: entry.date) { return "Open Family Hub to refresh" }
            return entry.data.hasGoals ? "Every goal hit. Enjoy it." : "Add a goal in the app"
        }
    }

    /// In flower once every goal is hit, and a sprout before the first one.
    private var art: WidgetArt {
        if entry.isEveryGoalHit { return .plant(.daisy, 1) }
        return entry.hasProblem ? .symbol("exclamationmark.circle.fill", AppTheme.secondary) : .plant(.daisy, 0.2)
    }

    var body: some View {
        if surface.family == .accessoryCircular {
            circular
        } else if let message {
            WidgetMessage(label: WidgetLabel(text: "Goals", symbol: "leaf", savedAt: entry.savedAt), art: art, text: message)
        } else if surface.family == .systemMedium {
            HStack(alignment: .top, spacing: 12) {
                ForEach(entry.items.prefix(3)) { GoalColumn(item: $0, status: entry.logStatus($0)) }
            }
            .overlay(alignment: .topTrailing) { if let savedAt = entry.savedAt { SavedAt(date: savedAt) } }
        } else if let item = entry.items.first {
            small(item)
        }
    }

    private var circular: some View {
        Gauge(value: min(max(entry.items.first?.fraction ?? 0, 0), 1)) {
            Text("Goals")
        } currentValueLabel: {
            Image(systemName: entry.items.isEmpty && entry.status == .ok && entry.data.hasGoals ? "checkmark" : "leaf.fill")
        }
        .gaugeStyle(.accessoryCircularCapacity)
        .widgetAccentable()
        .accessibilityLabel(entry.items.first?.title ?? message ?? "Goals")
        .accessibilityValue(entry.items.first?.progress ?? "")
        .privacySensitive()
    }

    private func small(_ item: GoalsWidgetData.Item) -> some View {
        ViewThatFits(in: .vertical) {
            small(item, plant: 72, lines: 2)
            small(item, plant: 56, lines: 2)
            small(item, plant: 56, lines: 1)
            small(item, plant: 40, lines: 1)
        }
    }

    private func small(_ item: GoalsWidgetData.Item, plant: CGFloat, lines: Int) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text(item.title).font(WidgetText.title).lineLimit(lines).privacySensitive()
            GoalProgressLine(item: item, status: entry.logStatus(item), font: WidgetText.detail)
            if let savedAt = entry.savedAt { SavedAt(date: savedAt) }
            GoalPlantRow(item: item, plant: plant, isSaving: entry.logStatus(item) == .saving)
            // The plant grows out of the bottom edge.
            .frame(maxHeight: .infinity, alignment: .bottom)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

private extension GoalsEntry {
    var hasProblem: Bool { status == .signedOut || status == .unavailable || data.isOutOfDate(at: date) }
    var isEveryGoalHit: Bool { !hasProblem && data.hasGoals && items.isEmpty }
    var savedAt: Date? { status == .cached ? data.capturedAt : nil }
}

/// The plant and its button. They share the empty edge of the drawing, so both fit on a small phone.
private struct GoalPlantRow: View {
    let item: GoalsWidgetData.Item
    let plant: CGFloat
    let isSaving: Bool
    var isCompact = false

    var body: some View {
        GoalPlantDrawing(variety: item.variety, fraction: item.fraction, isComplete: false, size: plant)
            .frame(maxWidth: .infinity, alignment: .leading)
            .overlay(alignment: .bottomTrailing) { GoalButton(item: item, isSaving: isSaving, isCompact: isCompact) }
    }
}

private struct GoalColumn: View {
    let item: GoalsWidgetData.Item
    let status: GoalsWidgetLog.Status?

    var body: some View {
        ViewThatFits(in: .vertical) {
            column(plant: 64, lines: 2)
            column(plant: 48, lines: 2)
            column(plant: 48, lines: 1)
        }
        .frame(maxWidth: .infinity)
    }

    private func column(plant: CGFloat, lines: Int) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Spacer(minLength: 0)
            GoalPlantRow(item: item, plant: plant, isSaving: status == .saving, isCompact: true)
            Link(destination: WidgetLink.goal(item.id)) {
                VStack(alignment: .leading, spacing: 0) {
                    // Every title keeps its two lines, so the plants stand level.
                    Text(item.title).font(WidgetText.row.weight(.semibold)).lineLimit(lines, reservesSpace: true).multilineTextAlignment(.leading).privacySensitive()
                    GoalProgressLine(item: item, status: status, font: WidgetText.rowDetail)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading)
    }
}

private struct GoalProgressLine: View {
    let item: GoalsWidgetData.Item
    let status: GoalsWidgetLog.Status?
    let font: Font

    var body: some View {
        Group {
            switch status {
            case .saving: Text("Saving…").foregroundStyle(AppTheme.secondary)
            case .failed: Text("Not saved, tap to retry").foregroundStyle(AppTheme.clay)
            case nil: Text(item.progress).foregroundStyle(AppTheme.secondary).privacySensitive()
            }
        }
        .font(font)
        .lineLimit(1)
        .minimumScaleFactor(0.8)
    }
}

/// The small widget fills with sage as its goal grows, like a card in the Goals tab.
struct GoalsBackground: View {
    @Environment(\.widgetSurface) private var surface
    let entry: GoalsEntry

    var body: some View {
        if entry.isEveryGoalHit || surface.family == .systemMedium && !entry.items.isEmpty {
            AppTheme.sage
        } else {
            AppTheme.surface.overlay {
                if let item = entry.items.first { GoalWave(level: 0.72 * min(max(item.fraction, 0), 1)).fill(AppTheme.sage) }
            }
        }
    }
}

private struct GoalButton: View {
    @Environment(\.widgetSurface) private var surface
    let item: GoalsWidgetData.Item
    let isSaving: Bool
    var isCompact = false

    var body: some View {
        if item.action != .open {
            Button(intent: LogGoalProgressIntent(item: item)) {
                Group {
                    if item.action == .addOne { Text("+1") } else { Image(systemName: "checkmark") }
                }
                .font(.system(.subheadline, design: .rounded, weight: .bold))
                // Tinting makes solid colours the same, which would hide the label.
                .foregroundStyle(surface.isFullColor ? AppTheme.onAccent : AppTheme.accent)
                .frame(width: isCompact ? 36 : 48, height: isCompact ? 32 : 36)
                .background(AppTheme.accent.opacity(surface.isFullColor ? isSaving ? 0.5 : 1 : 0.2), in: Capsule())
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(isSaving)
            .accessibilityLabel(item.action == .addOne ? "Add 1 to \(item.title)" : "Mark \(item.title) done")
        }
    }
}
