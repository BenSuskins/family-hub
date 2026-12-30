import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

/// Small widgets only, because they are the size that Apple HomeView shows.
private func hubConfiguration(_ source: HubWidgetSource) -> some WidgetConfiguration {
    StaticConfiguration(kind: source.kind, provider: HubProvider(source: source)) { entry in
        HubWidgetView(entry: entry)
            .widgetURL(WidgetLink.hub(source))
            .containerBackground(for: .widget) { AppTheme.background }
    }
    .configurationDisplayName(source.title)
    .description(source.summary)
    .supportedFamilies([.systemSmall])
}

struct BinsWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.bins) }
}

struct UpkeepWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.upkeep) }
}

struct LeaveByWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.leaveBy) }
}

struct TrainsWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.trains) }
}

struct TomorrowWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.tomorrow) }
}

struct LowStockWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.lowStock) }
}

struct ShoppingWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.shopping) }
}

struct BillsWidget: Widget {
    var body: some WidgetConfiguration { hubConfiguration(.bills) }
}

struct HubWidgetView: View {
    let entry: HubEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            SmallWidgetHeader(title: entry.source.title, symbol: entry.source.symbol, savedAt: entry.status == .cached ? entry.data?.capturedAt : nil)
            if let headline = entry.data?.headline {
                Text(headline)
                    .font(.headline)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                    .privacySensitive(entry.data?.headlineIsPrivate == true)
            }
            if let message = entry.message {
                Text(message)
                    .font(.subheadline.weight(.medium))
                    .foregroundStyle(AppTheme.secondary)
            } else {
                FittedRows(rows: entry.rows, hiddenCount: { entry.data?.hiddenCount(at: entry.date, shown: $0) ?? 0 }, row: row)
            }
            Spacer(minLength: 0)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .foregroundStyle(AppTheme.ink)
    }

    private func row(_ row: HubWidgetData.Row) -> some View {
        let isUrgent = row.isUrgent(at: entry.date)
        let tick = entry.ticks[row.id]?.status(at: entry.date)
        return HStack(spacing: 8) {
            VStack(alignment: .leading, spacing: 0) {
                Text(entry.source == .leaveBy && isUrgent ? "Leave now" : row.title)
                    .font(.subheadline.weight(.semibold))
                    .lineLimit(1)
                    .privacySensitive(row.isTitlePrivate)
                if let status = tick {
                    SmallSaveStatus(isSaving: status == .saving)
                } else if let detail = row.detail {
                    Text(detail)
                        .font(.caption)
                        .foregroundStyle(isUrgent ? AppTheme.clay : AppTheme.secondary)
                        .lineLimit(1)
                        .privacySensitive(row.isDetailPrivate)
                }
            }
            if let version = row.version {
                Spacer(minLength: 0)
                SmallTickButton(intent: BuyShoppingItemIntent(itemID: row.id, version: version), label: "Tick off \(row.title)", isSaving: tick == .saving)
            }
        }
    }
}
