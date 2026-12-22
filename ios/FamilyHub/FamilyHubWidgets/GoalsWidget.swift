import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

struct GoalsWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: WidgetKind.goals, provider: GoalsProvider()) { entry in
            GoalsWidgetView(entry: entry)
                .containerBackground(for: .widget) { GoalsWidgetBackground(entry: entry) }
        }
        .configurationDisplayName("Goals")
        .description("See your goals and log progress.")
        .supportedFamilies([.systemSmall, .systemMedium, .accessoryCircular])
    }
}

struct GoalsWidgetView: View {
    @Environment(\.widgetFamily) private var family
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.widgetRenderingMode) private var renderingMode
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

    var body: some View {
        Group {
            switch family {
            case .accessoryCircular: circular
            case .systemSmall: small
            default: medium
            }
        }
        .foregroundStyle(WidgetPalette.ink)
        .widgetURL(family == .systemMedium ? WidgetLink.goals : entry.items.first.map { WidgetLink.goal($0.id) } ?? WidgetLink.goals)
    }

    private var circular: some View {
        Group {
            if let item = entry.items.first {
                Gauge(value: min(max(item.fraction, 0), 1)) { Image(systemName: "leaf.fill") }
                    .gaugeStyle(.accessoryCircularCapacity)
                    .accessibilityLabel(item.title)
                    .accessibilityValue(item.progress)
            } else {
                Image(systemName: entry.status == .ok && entry.data.hasGoals ? "checkmark" : "leaf")
                    .font(.title2)
                    .accessibilityLabel(message ?? "Goals")
            }
        }
        .privacySensitive()
    }

    private var small: some View {
        VStack(alignment: .leading, spacing: 6) {
            // Two-line titles need the room, and the flower already says what this is.
            if entry.items.isEmpty || entry.status == .cached { header }
            if let item = entry.items.first {
                Text(item.title).font(.subheadline.weight(.semibold)).lineLimit(2).privacySensitive()
                GoalSubtitle(item: item, status: entry.logStatus(item))
                Spacer(minLength: 0)
                HStack(alignment: .bottom) {
                    GoalPlantDrawing(variety: item.variety, fraction: item.fraction, isComplete: false, size: 44)
                    Spacer(minLength: 0)
                    GoalWidgetButton(item: item, isSaving: entry.logStatus(item) == .saving)
                }
            } else {
                messageView
            }
        }
    }

    private var medium: some View {
        VStack(alignment: .leading, spacing: 4) {
            header
            if entry.items.isEmpty {
                messageView
            } else {
                ForEach(entry.items.prefix(dynamicTypeSize >= .xxLarge ? 2 : 3)) { item in
                    HStack(spacing: 10) {
                        Link(destination: WidgetLink.goal(item.id)) {
                            HStack(spacing: 10) {
                                GoalPlantTile(variety: item.variety, fraction: item.fraction, isComplete: false,
                                              background: WidgetPalette.iconBackground.opacity(renderingMode == .fullColor ? 1 : 0.15), size: 32)
                                VStack(alignment: .leading, spacing: 1) {
                                    Text(item.title).font(.caption.weight(.semibold)).lineLimit(1).privacySensitive()
                                    GoalSubtitle(item: item, status: entry.logStatus(item))
                                    GoalProgressBar(fraction: item.fraction, tint: WidgetPalette.accent, height: 3).padding(.top, 1)
                                }
                                Spacer(minLength: 0)
                            }
                            .contentShape(Rectangle())
                        }
                        GoalWidgetButton(item: item, isSaving: entry.logStatus(item) == .saving)
                    }
                }
                Spacer(minLength: 0)
            }
        }
    }

    private var header: some View {
        HStack(spacing: 5) {
            Text("Goals").font(.footnote.weight(.semibold))
            Spacer(minLength: 0)
            if entry.status == .cached {
                Label { Text(entry.data.capturedAt, style: .time) } icon: { Image(systemName: "clock") }
                    .font(.caption2)
                    .foregroundStyle(WidgetPalette.secondary)
                    .accessibilityLabel("Saved at \(entry.data.capturedAt.formatted(date: .omitted, time: .shortened))")
            }
        }
    }

    private var messageView: some View {
        Text(message ?? "")
            .font(.subheadline.weight(.medium))
            .foregroundStyle(WidgetPalette.secondary)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
    }
}

private struct GoalSubtitle: View {
    let item: GoalsWidgetData.Item
    let status: GoalsWidgetLog.Status?

    var body: some View {
        switch status {
        case .saving: Text("Saving…").font(.caption2).foregroundStyle(WidgetPalette.secondary)
        case .failed: Text("Not saved. Tap to retry").font(.caption2).foregroundStyle(WidgetPalette.clay)
        case nil: Text(item.progress).font(.caption2).foregroundStyle(WidgetPalette.secondary).lineLimit(1).privacySensitive()
        }
    }
}

/// The small widget fills with sage as its goal grows, like a card in the Goals tab.
private struct GoalsWidgetBackground: View {
    @Environment(\.widgetFamily) private var family
    let entry: GoalsEntry

    var body: some View {
        ZStack {
            WidgetPalette.background
            if family == .systemSmall, let item = entry.items.first {
                GoalWave(level: 0.72 * min(max(item.fraction, 0), 1)).fill(WidgetPalette.sage)
            }
        }
    }
}

private struct GoalWidgetButton: View {
    let item: GoalsWidgetData.Item
    let isSaving: Bool
    @Environment(\.widgetRenderingMode) private var renderingMode
    /// Tinting makes every solid colour the same, which would hide the label.
    private var isFullColor: Bool { renderingMode == .fullColor }

    var body: some View {
        if item.action != .open {
            Button(intent: LogGoalProgressIntent(item: item)) {
                Group {
                    if item.action == .addOne { Text("+1") } else { Image(systemName: "checkmark") }
                }
                .font(.subheadline.weight(.bold))
                .foregroundStyle(WidgetPalette.accent)
                .frame(width: 48, height: 36)
                .background(WidgetPalette.sage.opacity(isFullColor ? 1 : 0.2), in: Capsule())
                // Keeps the button visible when the small widget has filled with sage.
                .overlay { if isFullColor { Capsule().stroke(WidgetPalette.background, lineWidth: 2) } }
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .disabled(isSaving)
            .accessibilityLabel(item.action == .addOne ? "Add 1 to \(item.title)" : "Mark \(item.title) done")
        }
    }
}
