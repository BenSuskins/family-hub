import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

/// One widget that changes through the day. ``RightNow`` decides what matters most.
struct RightNowWidget: Widget {
    var body: some WidgetConfiguration {
        StaticConfiguration(kind: WidgetKind.rightNow, provider: RightNowProvider()) { entry in
            WidgetSurfaceReader {
                RightNowFace(entry: entry)
                    .widgetURL(entry.link)
                    .containerBackground(for: .widget) { RightNowBackground(entry: entry) }
            }
        }
        .familyHubWidget("Right now", "Shows what matters most, and changes through the day.", [.systemSmall, .systemMedium])
    }
}

struct RightNowEntry: TimelineEntry {
    let date: Date
    let now: RightNow
    let day: TodayEntry

    var moments: [RightNow.Moment] { now.moments(at: date) }
    var first: RightNow.Moment { moments.first ?? .clear }

    var relevance: TimelineEntryRelevance? {
        TimelineEntryRelevance(score: Float(now.importance(at: date)?.rawValue ?? 0))
    }

    func at(_ date: Date) -> RightNowEntry { RightNowEntry(date: date, now: now, day: day.at(date, kind: WidgetKind.rightNow)) }

    func expired(at date: Date) -> RightNowEntry { RightNowEntry(date: date, now: RightNow(), day: day.expired(at: date)) }

    func hub(_ source: HubWidgetSource, _ data: HubWidgetData?) -> HubEntry { HubEntry(date: date, source: source, data: data, status: day.status) }

    var trip: HubEntry { hub(.leaveBy, now.leaveBy) }

    /// Nothing at all is known, which must not look like a clear day.
    var problem: String? { first == .clear ? day.problem : nil }

    var link: URL {
        switch first {
        case .event: WidgetLink.calendar
        case .dinner: WidgetLink.dinner(now.day?.dinner)
        case .tomorrow: WidgetLink.hub(.tomorrow)
        case .leave, .trains, .bins, .chore, .clear: WidgetLink.today
        }
    }
}

struct RightNowProvider: TimelineProvider {
    func placeholder(in context: Context) -> RightNowEntry { .preview }

    func getSnapshot(in context: Context, completion: @escaping (RightNowEntry) -> Void) {
        if context.isPreview {
            completion(.preview)
            return
        }
        Task { completion(await currentEntry()) }
    }

    func getTimeline(in context: Context, completion: @escaping (Timeline<RightNowEntry>) -> Void) {
        Task {
            let entry = await currentEntry()
            var entries = [entry]
            var refresh = entry.day.nextRefresh
            // Train times change often, but only show while commuting.
            if entry.now.trains?.rows(at: entry.date).isEmpty == false { refresh = min(refresh, entry.date.addingTimeInterval(10 * 60)) }
            if entry.day.hasData, let midnight = entry.now.day?.validUntil {
                entries += entry.now.redraws(after: entry.date, before: midnight).map { entry.at($0) }
                entries.append(entry.expired(at: midnight))
                refresh = min(refresh, midnight)
            }
            completion(Timeline(entries: entries, policy: .after(refresh)))
        }
    }

    private func currentEntry() async -> RightNowEntry {
        let provider = TodayProvider(kind: WidgetKind.rightNow)
        let day = await provider.currentEntry(.systemMedium)
        guard SharedContainer.isConfigured else { return RightNowEntry(date: day.date, now: RightNow(), day: day) }
        async let leaveBy = HubProvider(source: .leaveBy).currentEntry().data
        async let trains = HubProvider(source: .trains).currentEntry().data
        async let bins = HubProvider(source: .bins).currentEntry().data
        // Tomorrow shows from 21:00, so do not ask for it all day.
        let isEvening = Calendar.current.component(.hour, from: day.date) >= 20
        let tomorrow = isEvening ? await HubProvider(source: .tomorrow).currentEntry().data : nil
        let now = await RightNow(day: day.hasData ? day.data : nil, leaveBy: leaveBy, trains: trains, bins: bins, tomorrow: tomorrow)
        return RightNowEntry(date: day.date, now: now, day: day)
    }
}

// MARK: - Drawing

struct RightNowFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: RightNowEntry

    private var smallSurface: WidgetSurface {
        WidgetSurface(family: .systemSmall, isFullColor: surface.isFullColor, hasBackground: surface.hasBackground)
    }

    /// The background is dark while it is time to leave.
    private var isFilled: Bool { entry.first == .leave && entry.trip.isTimeToLeave && surface.isFullColor && surface.hasBackground }

    private var after: [RightNow.Moment] { Array(entry.moments.dropFirst()) }

    var body: some View {
        if let problem = entry.problem {
            ProblemFace(label: WidgetLabel(text: "Right now", symbol: "sparkles"), text: problem)
        } else if surface.family != .systemMedium || after.isEmpty {
            RightNowMoment(entry: entry).environment(\.widgetSurface, smallSurface)
        } else if entry.first == .dinner, DinnerPicture.isShown(entry.day.photo, on: surface) {
            VStack(alignment: .leading, spacing: 8) {
                VStack(alignment: .leading, spacing: 0) {
                    WidgetLabel(text: "Tonight", symbol: "fork.knife", tint: AppTheme.clay)
                    Text(entry.now.day?.dinner?.name ?? "").font(WidgetText.headline).lineLimit(2).minimumScaleFactor(0.8)
                }
                list(limit: 2)
            }
            .padding(.leading, MealPlanFace.photoWidth)
        } else {
            HStack(spacing: 16) {
                RightNowMoment(entry: entry).environment(\.widgetSurface, smallSurface).frame(maxWidth: 128)
                VStack(alignment: .leading, spacing: 8) {
                    Text(entry.first == .clear ? "Later" : "After that").font(WidgetText.label).foregroundStyle(isFilled ? AppTheme.onAccent : AppTheme.secondary)
                    list(limit: 3)
                }
            }
        }
    }

    private func list(limit: Int) -> some View {
        let rows = after.enumerated().map { RightNowRow(id: $0.offset, moment: $0.element, entry: entry, isFilled: isFilled) }
        return ViewThatFits(in: .vertical) {
            ForEach(Array((1...min(limit, max(1, rows.count))).reversed()), id: \.self) { count in
                VStack(alignment: .leading, spacing: 8) { ForEach(rows.prefix(count)) { $0 } }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

/// The most pressing thing, drawn like the widget that only shows that.
private struct RightNowMoment: View {
    let entry: RightNowEntry

    var body: some View {
        switch entry.first {
        case .leave: HubFace(entry: entry.trip)
        case .trains: HubFace(entry: entry.hub(.trains, entry.now.trains))
        case .bins: HubFace(entry: entry.hub(.bins, entry.now.bins))
        case .tomorrow: HubFace(entry: entry.hub(.tomorrow, entry.now.tomorrow))
        case .event: UpNextFace(entry: entry.day)
        case .dinner: TonightFace(entry: entry.day)
        case .chore(let item): OverdueChoreFace(item: item, entry: entry.day)
        case .clear: ClearFace()
        }
    }
}

struct RightNowBackground: View {
    @Environment(\.widgetSurface) private var surface
    let entry: RightNowEntry

    var body: some View {
        switch entry.first {
        case .leave: HubBackground(entry: entry.trip)
        case .bins: AppTheme.sage
        case .event: UpNextBackground(entry: entry.day)
        case .dinner where surface.family == .systemMedium: MealPlanBackground(photo: entry.day.photo)
        case .dinner: TonightBackground(entry: entry.day)
        case .clear where entry.problem == nil: AppTheme.sage
        case .trains, .tomorrow, .chore, .clear: AppTheme.surface
        }
    }
}

private struct RightNowRow: View, Identifiable {
    let id: Int
    let moment: RightNow.Moment
    let entry: RightNowEntry
    let isFilled: Bool

    var body: some View {
        Link(destination: content.link) {
            HStack(spacing: 8) {
                Image(systemName: content.symbol)
                    .font(.footnote.weight(.semibold))
                    .foregroundStyle(isFilled ? AppTheme.onAccent : content.tint)
                    .widgetAccentable()
                    .frame(width: 20)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 0) {
                    Text(content.title).font(WidgetText.row.weight(.semibold)).privacySensitive(content.isPrivate)
                    Text(content.detail).font(WidgetText.rowDetail).foregroundStyle(isFilled ? AppTheme.onAccent : AppTheme.secondary)
                }
                .lineLimit(1)
            }
            .foregroundStyle(isFilled ? AppTheme.onAccent : AppTheme.ink)
        }
        .accessibilityElement(children: .combine)
    }

    private struct Content {
        let symbol: String
        let title: String
        let detail: String
        var tint = AppTheme.accent
        var isPrivate = false
        var link = WidgetLink.today
    }

    private var content: Content {
        switch moment {
        case .leave:
            let trip = entry.trip.rows.first
            return Content(symbol: "car", title: trip?.detail ?? "", detail: "Leave at \(trip?.leaveTime ?? "")", tint: AppTheme.clay, isPrivate: true)
        case .trains:
            let train = now.trains?.rows(at: entry.date).first
            return Content(symbol: "tram", title: now.trains?.headline ?? "Trains", detail: train?.title ?? "")
        case .dinner:
            return Content(symbol: "fork.knife", title: now.day?.dinner?.name ?? "", detail: "Tonight", tint: AppTheme.clay, link: WidgetLink.dinner(now.day?.dinner))
        case .bins:
            let bins = now.bins?.nextBins
            return Content(symbol: "trash", title: bins?.isTonight == true ? "Bins out tonight" : "Bins out today", detail: bins?.names ?? "")
        case .tomorrow:
            return Content(symbol: "calendar", title: "Tomorrow", detail: "\(now.tomorrow?.total ?? 0) planned", link: WidgetLink.calendar)
        case .event(let item):
            return Content(symbol: "calendar", title: item.title, detail: item.whenAndWhere, isPrivate: true, link: WidgetLink.calendar)
        case .chore(let item):
            return Content(symbol: "checklist", title: item.title, detail: item.assignee.map { "\($0), overdue" } ?? "Overdue", tint: AppTheme.clay)
        case .clear:
            return Content(symbol: "leaf", title: "All clear", detail: "")
        }
    }

    private var now: RightNow { entry.now }
}

private struct OverdueChoreFace: View {
    @Environment(\.widgetSurface) private var surface
    let item: TodayWidgetData.Item
    let entry: TodayEntry

    private var isSaving: Bool { item.choreID != nil && item.choreID == entry.pendingChoreID }
    private var hasFailed: Bool { item.choreID != nil && item.choreID == entry.failedChoreID }

    var body: some View {
        ViewThatFits(in: .vertical) {
            face(lines: 2, showsDetail: true)
            face(lines: 1, showsDetail: true)
            face(lines: 1, showsDetail: false)
        }
    }

    private func face(lines: Int, showsDetail: Bool) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 4) {
                WidgetBadge(symbol: "checklist", tint: AppTheme.clay)
                Spacer(minLength: 0)
                Text(hasFailed ? "Not saved" : "Overdue").font(WidgetText.label).foregroundStyle(AppTheme.clay)
            }
            Spacer(minLength: 4)
            Text(item.title).font(WidgetText.headline).lineLimit(lines)
            if showsDetail, let detail { Text(detail).font(WidgetText.detail).foregroundStyle(AppTheme.secondary).lineLimit(1) }
            if let choreID = item.choreID { done(choreID).padding(.top, 8) }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    private var detail: String? {
        guard let since = item.overdueSince else { return item.assignee }
        return item.assignee.map { "\($0), since \(since)" } ?? "Since \(since)"
    }

    private func done(_ choreID: String) -> some View {
        Button(intent: CompleteChoreIntent(choreID: choreID)) {
            Text(isSaving ? "Saving…" : "Done")
                .font(WidgetText.row.weight(.semibold))
                .foregroundStyle(surface.isFullColor ? AppTheme.onAccent : AppTheme.accent)
                .frame(maxWidth: .infinity, minHeight: 32)
                .background(AppTheme.accent.opacity(surface.isFullColor ? 1 : 0.2), in: Capsule())
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(isSaving)
        .accessibilityLabel("Complete \(item.title)")
    }
}

private struct ClearFace: View {
    var body: some View {
        ViewThatFits(in: .vertical) {
            face(flower: 72)
            face(flower: 56)
            face(flower: 36)
        }
    }

    private func face(flower: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            WidgetLabel(text: "All clear", symbol: "leaf")
            Text("Nothing right now").font(WidgetText.headline).lineLimit(2)
            GoalPlantDrawing(variety: .daisy, fraction: 1, isComplete: true, size: flower)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}
