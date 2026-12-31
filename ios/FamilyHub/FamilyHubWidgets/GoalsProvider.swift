import Foundation
import WidgetKit
import FamilyHubKit

struct GoalsEntry: TimelineEntry {
    let date: Date
    let data: GoalsWidgetData
    let status: TodayEntry.Status
    var logs: [String: GoalsWidgetLog] = [:]

    var items: [GoalsWidgetData.Item] { data.items(at: date) }

    func at(_ date: Date) -> GoalsEntry { GoalsEntry(date: date, data: data, status: status, logs: logs) }

    func logStatus(_ item: GoalsWidgetData.Item) -> GoalsWidgetLog.Status? {
        guard let log = logs[item.id], log.periodID == item.periodID else { return nil }
        return log.status(at: date)
    }

    var relevance: TimelineEntryRelevance? { TimelineEntryRelevance(data.windows, at: date) }
}

/// Reads the app's snapshot first, then the server, then an old snapshot.
struct GoalsProvider: TimelineProvider {
    func placeholder(in context: Context) -> GoalsEntry { .preview }

    func getSnapshot(in context: Context, completion: @escaping (GoalsEntry) -> Void) {
        if context.isPreview {
            completion(.preview)
            return
        }
        Task { completion(await currentEntry()) }
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<GoalsEntry>) -> Void) {
        Task {
            let entry = await currentEntry()
            let refresh = entry.date.addingTimeInterval(60 * 60)
            var entries = [entry]
            entries += entry.data.windows.map(\.start).filter { $0 > entry.date && $0 < refresh }.sorted().prefix(1).map { entry.at($0) }
            // Take the buttons away when the period ends, even if the refresh is late.
            if let end = entry.data.nextPeriodEnd, end > entry.date {
                entries.append(entry.at(end))
            }
            completion(Timeline(entries: entries.sorted { $0.date < $1.date }, policy: .after(min(refresh, entry.data.nextPeriodEnd.flatMap { $0 > entry.date ? $0 : nil } ?? refresh))))
        }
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
