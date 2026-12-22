import Foundation
import WidgetKit
import FamilyHubKit

struct GoalsEntry: TimelineEntry {
    let date: Date
    let data: GoalsWidgetData
    let status: TodayEntry.Status
    var logs: [String: GoalsWidgetLog] = [:]

    var items: [GoalsWidgetData.Item] { data.items(at: date) }

    func logStatus(_ item: GoalsWidgetData.Item) -> GoalsWidgetLog.Status? {
        guard let log = logs[item.id], log.periodID == item.periodID else { return nil }
        return log.status(at: date)
    }

    static var preview: GoalsEntry {
        let now = Date()
        let end = now.addingTimeInterval(3 * 86_400)
        return GoalsEntry(date: now, data: GoalsWidgetData(items: [
            .init(id: "run", periodID: "run", title: "Go for a run", progress: "2 of 3 runs", fraction: 0.67, action: .addOne, periodEnd: end, flower: "daisy"),
            .init(id: "room", periodID: "room", title: "Redecorate the spare room", progress: "1 of 3 steps", fraction: 0.33, action: .open, periodEnd: end, flower: "lupin"),
            .init(id: "read", periodID: "read", title: "Read more books", progress: "8 of 12 books", fraction: 0.67, action: .addOne, periodEnd: end, flower: "sunflower"),
        ], hasGoals: true, capturedAt: now), status: .ok)
    }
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
            // Take the buttons away when the period ends, even if the refresh is late.
            if let end = entry.data.nextPeriodEnd, end > entry.date {
                entries.append(GoalsEntry(date: end, data: entry.data, status: entry.status, logs: entry.logs))
            }
            let next = entries.count > 1 ? min(refresh, entries[1].date) : refresh
            completion(Timeline(entries: entries, policy: .after(next)))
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
