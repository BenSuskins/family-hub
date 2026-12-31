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

    var relevance: TimelineEntryRelevance? { TimelineEntryRelevance(data?.windows(for: source) ?? [], at: date) }

    /// Bills still have a total when none of them has a date.
    private var isEmpty: Bool { rows.isEmpty && (source != .bills || data?.headline == nil) }

    /// Shown in place of the rows.
    var message: String? {
        switch status {
        case .signedOut: "Open Family Hub to sign in"
        case .unavailable: "Can't reach the hub"
        case .ok, .cached: isEmpty ? data?.emptyText ?? "Waiting for an update" : nil
        }
    }

    func at(_ date: Date, expired: Bool = false) -> HubEntry {
        HubEntry(date: date, source: source, data: expired ? nil : data, status: status, ticks: ticks)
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
                entries += data.redraws(for: source, after: entry.date).map { entry.at($0) }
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
