import AppIntents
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
        Task { completion(timeline(await currentEntry())) }
    }

    func timeline(_ entry: HubEntry) -> Timeline<HubEntry> {
        var entries = [entry]
        var refresh = entry.date.addingTimeInterval(refreshInterval(entry))
        if let data = entry.data {
            entries += data.redraws(for: source, after: entry.date).map { entry.at($0) }
            // Covers a late refresh, so yesterday's plan never passes for today's.
            entries.append(entry.at(data.validUntil, expired: true))
            refresh = min(refresh, data.validUntil)
        }
        return Timeline(entries: entries, policy: .after(refresh))
    }

    /// WidgetKit allows a few dozen refreshes a day. Trains need most of them, but only while commuting.
    private func refreshInterval(_ entry: HubEntry) -> TimeInterval {
        switch source {
        case .trains: entry.rows.isEmpty ? 60 * 60 : 10 * 60
        case .leaveBy, .shopping: 30 * 60
        default: 60 * 60
        }
    }

    func currentEntry() async -> HubEntry {
        let now = Date()
        guard SharedContainer.isConfigured else { return HubEntry(date: now, source: source, data: nil, status: .signedOut) }
        let ticks = source == .shopping || source == .lowStock ? HubWidgetSync.ticks() : [:]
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

struct TrainsProvider: AppIntentTimelineProvider {
    private let commute = HubProvider(source: .trains)

    func placeholder(in context: Context) -> HubEntry { .preview(.trains) }

    func snapshot(for settings: TrainsWidgetSettings, in context: Context) async -> HubEntry {
        context.isPreview ? .preview(.trains) : await entry(settings)
    }

    func timeline(for settings: TrainsWidgetSettings, in context: Context) async -> Timeline<HubEntry> {
        let entry = await entry(settings)
        guard settings.direction.chosen != nil else { return commute.timeline(entry) }
        // An all-day board would use up the day's refreshes at the commuting pace.
        let refresh = entry.date.addingTimeInterval(30 * 60)
        guard let data = entry.data else { return Timeline(entries: [entry], policy: .after(refresh)) }
        let entries = [entry] + data.changes(after: entry.date).map { entry.at($0) } + [entry.at(data.validUntil, expired: true)]
        return Timeline(entries: entries, policy: .after(min(refresh, data.validUntil)))
    }

    private func entry(_ settings: TrainsWidgetSettings) async -> HubEntry {
        guard let direction = settings.direction.chosen, SharedContainer.isConfigured else { return await commute.currentEntry() }
        let data = await WidgetEnvironment.trains(direction)
        return HubEntry(date: Date(), source: .trains, data: data, status: data == nil ? .unavailable : .ok)
    }
}
