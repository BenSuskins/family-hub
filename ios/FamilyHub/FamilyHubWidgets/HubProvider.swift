import Foundation
import WidgetKit
import FamilyHubKit

struct HubEntry: TimelineEntry {
    let date: Date
    let source: HubWidgetSource
    /// Nil once a snapshot is too old to be true.
    let data: HubWidgetData?
    let status: TodayEntry.Status
    var ticks: [String: ShoppingWidgetTick] = [:]

    var rows: [HubWidgetData.Row] { data?.rows(at: date) ?? [] }

    /// Shown in place of the rows.
    var message: String? {
        switch status {
        case .signedOut: "Open Family Hub to sign in"
        case .unavailable: "Can't reach the hub"
        case .ok, .cached: rows.isEmpty ? data?.emptyText ?? "Waiting for an update" : nil
        }
    }

    func at(_ date: Date, expired: Bool = false) -> HubEntry {
        HubEntry(date: date, source: source, data: expired ? nil : data, status: status, ticks: ticks)
    }

    static func preview(_ source: HubWidgetSource) -> HubEntry {
        let now = Date()
        let samples: [(String, String?)] = switch source {
        case .bins: [("Food caddy", "Tomorrow"), ("Garden", "Tomorrow")]
        case .upkeep: [("Boiler service", "Due in 5 days"), ("Car MOT", "Due in 12 days")]
        case .leaveBy: [("Leave 17:25", "Swimming")]
        case .trains: [("17:42", "On time · Platform 2"), ("17:58", "On time")]
        case .tomorrow: [("Swimming", "10:00"), ("Butter chicken", "Dinner")]
        case .lowStock: [("Dishwasher tablets", "3 left"), ("Olive oil", "10% left")]
        case .shopping: [("Milk", nil), ("Bananas", nil), ("Coffee", nil)]
        case .bills: [("Council tax", "£180 · 1 Feb"), ("Broadband", "£32 · 4 Feb")]
        }
        let rows = samples.map { HubWidgetData.Row(id: $0.0, title: $0.0, detail: $0.1, version: source == .shopping ? 0 : nil) }
        let headline: String? = source == .bills ? "£640 a month" : nil
        return HubEntry(date: now, source: source, data: HubWidgetData(headline: headline, rows: rows, emptyText: "", capturedAt: now, validUntil: .distantFuture), status: .ok)
    }
}

/// Reads the app's snapshot first, then the server, then an older snapshot that is still true.
struct HubProvider: TimelineProvider {
    let source: HubWidgetSource

    func placeholder(in context: Context) -> HubEntry { .preview(source) }

    func getSnapshot(in context: Context, completion: @escaping (HubEntry) -> Void) {
        if context.isPreview {
            completion(.preview(source))
            return
        }
        Task { completion(await currentEntry()) }
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<HubEntry>) -> Void) {
        Task {
            let entry = await currentEntry()
            var entries = [entry]
            var refresh = entry.date.addingTimeInterval(refreshInterval(entry))
            if let data = entry.data {
                entries += data.changes(after: entry.date).map { entry.at($0) }
                // Covers a late refresh, so yesterday's plan never passes for today's.
                entries.append(entry.at(data.validUntil, expired: true))
                refresh = min(refresh, data.validUntil)
            }
            completion(Timeline(entries: entries, policy: .after(refresh)))
        }
    }

    /// WidgetKit allows a few dozen refreshes a day. Trains need most of them, but only while commuting.
    private func refreshInterval(_ entry: HubEntry) -> TimeInterval {
        switch source {
        case .trains: entry.rows.isEmpty ? 60 * 60 : 10 * 60
        case .leaveBy, .shopping: 30 * 60
        default: 60 * 60
        }
    }

    private func currentEntry() async -> HubEntry {
        let now = Date()
        guard SharedContainer.isConfigured else { return HubEntry(date: now, source: source, data: nil, status: .signedOut) }
        let ticks = source == .shopping ? HubWidgetSync.ticks() : [:]
        if let cached = HubWidgetCache.load(source), HubWidgetCache.isFresh(cached, for: source, now: now) {
            return HubEntry(date: now, source: source, data: cached, status: .ok, ticks: ticks)
        }
        if let fetched = await WidgetEnvironment.refresh(source) {
            return HubEntry(date: now, source: source, data: fetched, status: .ok, ticks: ticks)
        }
        // Read again, because signing out during the request clears the cache.
        guard SharedContainer.isConfigured else { return HubEntry(date: now, source: source, data: nil, status: .signedOut) }
        if let cached = HubWidgetCache.load(source), cached.validUntil > now {
            return HubEntry(date: now, source: source, data: cached, status: .cached, ticks: ticks)
        }
        return HubEntry(date: now, source: source, data: nil, status: .unavailable)
    }
}
