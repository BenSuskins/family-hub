import AppIntents
import Foundation
import WidgetKit
import FamilyHubKit

/// Supplies entries for the Today widget.
///
/// Reads the app's published snapshot first and only goes to the network when
/// that is stale. WidgetKit allows a widget a few dozen refreshes a day, while
/// the app loads the dashboard and today's calendar every time someone opens
/// Home — so the cheapest and freshest source is usually the app's own last
/// load, not three requests from here.
struct TodayProvider: TimelineProvider {
    /// Each widget comes forward in a Smart Stack at its own times.
    let kind: String

    func placeholder(in context: Context) -> TodayEntry { .preview }

    func getSnapshot(in context: Context, completion: @escaping (TodayEntry) -> Void) {
        if context.isPreview {
            completion(.preview)
            return
        }
        let family = context.family
        Task { completion(await currentEntry(family)) }
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<TodayEntry>) -> Void) {
        let family = context.family
        Task { completion(await timeline(family)) }
    }

    /// `person` keeps only that person's chores.
    func timeline(_ family: WidgetFamily, person: String? = nil) async -> Timeline<TodayEntry> {
        let entry = await currentEntry(family, person: person)
        var entries = [entry]
        var refresh = entry.nextRefresh
        if entry.hasData, let midnight = entry.data.validUntil {
            entries += entry.data.redraws(for: kind, after: entry.date, before: midnight).map { entry.at($0, kind: kind) }
            entries.append(entry.expired(at: midnight))
            refresh = min(refresh, midnight)
        }
        return Timeline(entries: entries, policy: .after(refresh))
    }

    func currentEntry(_ family: WidgetFamily, person: String? = nil) async -> TodayEntry {
        let now = Date()
        let (data, status) = await currentDay(now)
        var photo: Data?
        if showsPhoto(family), let recipeID = data.dinner?.recipeID { photo = await WidgetEnvironment.recipePhoto(recipeID) }
        let week = kind == WidgetKind.mealPlan && family == .systemLarge ? await HubProvider(source: .dinners).currentEntry().data : nil
        return TodayEntry(date: now, data: person.map(data.chores(of:)) ?? data, status: status, failedChoreID: TodayWidgetCache.failedChoreID(),
                          pendingChoreID: TodayWidgetCache.pendingChoreID(now: now), photo: photo, week: week).at(now, kind: kind)
    }

    private func showsPhoto(_ family: WidgetFamily) -> Bool {
        switch kind {
        case WidgetKind.mealPlan: family != .accessoryInline
        case WidgetKind.rightNow: true
        case WidgetKind.today: family == .systemLarge
        default: false
        }
    }

    private func currentDay(_ now: Date) async -> (TodayWidgetData, TodayEntry.Status) {
        guard SharedContainer.isConfigured else { return (.blank(at: now), .signedOut) }
        // A snapshot from another version of the app may not decode, which is the same as having none.
        let cached = TodayWidgetCache.load()
        if let cached, TodayWidgetCache.isFresh(cached, now: now) { return (cached, .ok) }
        if let fetched = await WidgetEnvironment.fetchSnapshot() {
            TodayWidgetCache.save(fetched)
            return (fetched, .ok)
        }
        // The hub is often out of reach away from home, so show what was last known, with its time.
        if let cached, cached.isCurrent(at: now) { return (cached, .cached) }
        return (.blank(at: now), .unavailable)
    }
}

/// Today's chores, for everyone or one person.
struct ChoresProvider: AppIntentTimelineProvider {
    private let day = TodayProvider(kind: WidgetKind.chores)

    func placeholder(in context: Context) -> TodayEntry { .preview }

    func snapshot(for settings: ChoresWidgetSettings, in context: Context) async -> TodayEntry {
        context.isPreview ? .preview : await day.currentEntry(context.family, person: settings.person?.id)
    }

    func timeline(for settings: ChoresWidgetSettings, in context: Context) async -> Timeline<TodayEntry> {
        await day.timeline(context.family, person: settings.person?.id)
    }
}
