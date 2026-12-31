import AppIntents
import Foundation
import WidgetKit
import FamilyHubKit

struct GoalsEntry: TimelineEntry {
    let date: Date
    let data: GoalsWidgetData
    let status: TodayEntry.Status
    var logs: [String: GoalsWidgetLog] = [:]
    /// The goal chosen in the widget's settings.
    var chosenID: String?

    /// The chosen goal leads until it is hit, and then the next one takes its place.
    var items: [GoalsWidgetData.Item] {
        let items = data.items(at: date)
        return items.filter { $0.id == chosenID } + items.filter { $0.id != chosenID }
    }

    func leading(with goalID: String?) -> GoalsEntry { GoalsEntry(date: date, data: data, status: status, logs: logs, chosenID: goalID) }

    func at(_ date: Date) -> GoalsEntry { GoalsEntry(date: date, data: data, status: status, logs: logs, chosenID: chosenID) }

    func logStatus(_ item: GoalsWidgetData.Item) -> GoalsWidgetLog.Status? {
        guard let log = logs[item.id], log.periodID == item.periodID else { return nil }
        return log.status(at: date)
    }

    var relevance: TimelineEntryRelevance? { TimelineEntryRelevance(data.windows, at: date) }
}

/// Reads the app's snapshot first, then the server, then an old snapshot.
struct GoalsProvider: AppIntentTimelineProvider {
    func placeholder(in context: Context) -> GoalsEntry { .preview }

    func snapshot(for settings: GoalsWidgetSettings, in context: Context) async -> GoalsEntry {
        context.isPreview ? .preview : await currentEntry().leading(with: settings.goal?.id)
    }

    func timeline(for settings: GoalsWidgetSettings, in context: Context) async -> Timeline<GoalsEntry> {
        let entry = await currentEntry().leading(with: settings.goal?.id)
        var refresh = entry.date.addingTimeInterval(60 * 60)
        var entries = [entry]
        entries += entry.data.windows.map(\.start).filter { $0 > entry.date && $0 < refresh }.sorted().prefix(1).map { entry.at($0) }
        // Take the buttons away when the period ends, even if the refresh is late.
        if let end = entry.data.nextPeriodEnd, end > entry.date {
            entries.append(entry.at(end))
            refresh = min(refresh, end)
        }
        return Timeline(entries: entries.sorted { $0.date < $1.date }, policy: .after(refresh))
    }

    private func currentEntry() async -> GoalsEntry {
        let now = Date()
        guard SharedContainer.isConfigured else {
            return GoalsEntry(date: now, data: GoalsWidgetData(capturedAt: now), status: .signedOut)
        }
        if let cached = GoalsWidgetCache.load(), GoalsWidgetCache.isFresh(cached, now: now) {
            return GoalsEntry(date: now, data: cached, status: .ok, logs: GoalsWidgetCache.logs())
        }
        if let fetched = await WidgetEnvironment.refreshGoals() {
            return GoalsEntry(date: now, data: fetched, status: .ok, logs: GoalsWidgetCache.logs())
        }
        // Read again, because signing out during the request clears the cache.
        guard SharedContainer.isConfigured else {
            return GoalsEntry(date: now, data: GoalsWidgetData(capturedAt: now), status: .signedOut)
        }
        if let cached = GoalsWidgetCache.load(), !cached.isOutOfDate(at: now) || !cached.items(at: now).isEmpty {
            return GoalsEntry(date: now, data: cached, status: .cached, logs: GoalsWidgetCache.logs())
        }
        return GoalsEntry(date: now, data: GoalsWidgetData(capturedAt: now), status: .unavailable)
    }
}
