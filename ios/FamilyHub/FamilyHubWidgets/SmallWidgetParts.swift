import AppIntents
import SwiftUI
import WidgetKit

/// Says what a small widget shows. Someone reading a shared screen may not know the app's icons.
struct SmallWidgetHeader: View {
    let title: String
    let symbol: String
    /// Set when the server was out of reach, so older facts carry their time.
    var savedAt: Date?

    var body: some View {
        HStack(spacing: 4) {
            Image(systemName: symbol)
                .foregroundStyle(AppTheme.accent)
                .accessibilityHidden(true)
            Text(title)
            Spacer(minLength: 0)
            if let savedAt {
                HStack(spacing: 2) {
                    Image(systemName: "clock")
                    Text(savedAt, style: .time)
                }
                .font(.caption2)
                .foregroundStyle(AppTheme.secondary)
                .accessibilityLabel("Saved at \(savedAt.formatted(date: .omitted, time: .shortened))")
            }
        }
        .font(.footnote.weight(.semibold))
        .lineLimit(1)
    }
}

/// Shows up to three rows, or fewer when text is large, and counts the rest.
struct FittedRows<Row: Identifiable, Content: View>: View {
    let rows: [Row]
    let hiddenCount: (Int) -> Int
    @ViewBuilder let row: (Row) -> Content

    var body: some View {
        ViewThatFits(in: .vertical) {
            list(3)
            list(2)
            list(1)
        }
    }

    private func list(_ limit: Int) -> some View {
        let shown = Array(rows.prefix(limit))
        let hidden = hiddenCount(shown.count)
        return VStack(alignment: .leading, spacing: 4) {
            ForEach(shown) { row($0) }
            if hidden > 0 {
                Text("+\(hidden) more")
                    .font(.caption2)
                    .foregroundStyle(AppTheme.secondary)
            }
        }
    }
}

struct SmallSaveStatus: View {
    let isSaving: Bool

    var body: some View {
        Text(isSaving ? "Saving…" : "Not saved")
            .font(.caption)
            .foregroundStyle(isSaving ? AppTheme.secondary : AppTheme.clay)
            .lineLimit(1)
    }
}

struct SmallTickButton<Intent: AppIntent>: View {
    let intent: Intent
    let label: String
    let isSaving: Bool

    var body: some View {
        Button(intent: intent) {
            Image(systemName: isSaving ? "circle.dotted" : "checkmark.circle")
                .font(.title2)
                .foregroundStyle(AppTheme.accent)
                .frame(width: 36, height: 36)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(isSaving)
        .accessibilityLabel(label)
    }
}

/// A coloured panel. Night mode and tinted Home Screens draw every colour as one
/// shade, which would hide the text on a solid panel.
private struct WidgetPanel: ViewModifier {
    @Environment(\.widgetRenderingMode) private var renderingMode
    let color: Color

    func body(content: Content) -> some View {
        content.background(color.opacity(renderingMode == .fullColor ? 1 : 0.15), in: RoundedRectangle(cornerRadius: AppRadius.control))
    }
}

extension View {
    func widgetPanel(_ color: Color) -> some View { modifier(WidgetPanel(color: color)) }
}
