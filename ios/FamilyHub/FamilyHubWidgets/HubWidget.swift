import SwiftUI
import WidgetKit
import FamilyHubKit

/// Small, because that is the size that Apple HomeView shows. When to leave also comes to the Lock Screen.
private func hubConfiguration(_ source: HubWidgetSource) -> some WidgetConfiguration {
    StaticConfiguration(kind: source.kind, provider: HubProvider(source: source)) { entry in
        WidgetSurfaceReader {
            HubFace(entry: entry)
                .widgetURL(WidgetLink.hub(source))
                .containerBackground(for: .widget) { HubBackground(entry: entry) }
        }
    }
    .familyHubWidget(source.title, source.summary, source == .leaveBy ? [.systemSmall, .accessoryRectangular] : [.systemSmall])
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
