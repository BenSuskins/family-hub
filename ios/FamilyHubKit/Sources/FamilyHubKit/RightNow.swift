import Foundation

/// Picks what the Right now widget shows, from the snapshots that the other widgets use.
/// A snapshot that could not be loaded is nil.
public nonisolated struct RightNow: Equatable, Sendable {
    public enum Moment: Equatable, Sendable {
        case leave, trains, dinner, bins, tomorrow
        case event(TodayWidgetData.Item)
        case chore(TodayWidgetData.Item)
        /// Nothing needs anyone.
        case clear
    }

    public var day: TodayWidgetData?
    public var leaveBy: HubWidgetData?
    public var trains: HubWidgetData?
    public var bins: HubWidgetData?
    public var tomorrow: HubWidgetData?

    public init(day: TodayWidgetData? = nil, leaveBy: HubWidgetData? = nil, trains: HubWidgetData? = nil, bins: HubWidgetData? = nil, tomorrow: HubWidgetData? = nil) {
        self.day = day
        self.leaveBy = leaveBy
        self.trains = trains
        self.bins = bins
        self.tomorrow = tomorrow
    }

    /// The most pressing thing first, then what comes after it. Never empty.
    public func moments(at date: Date, calendar: Calendar = .current) -> [Moment] {
        let hour = calendar.component(.hour, from: date)
        let day = day.flatMap { $0.isCurrent(at: date) ? $0 : nil }
        let trip = live(leaveBy, at: date)?.rows(at: date).first
        // The trip already names its event, so do not show it twice.
        let events = (day?.events ?? []).filter { $0.isAllDay != true && $0.title != trip?.detail && ($0.eventEnd ?? $0.eventStart ?? .distantPast) > date }
            .sorted { ($0.eventStart ?? .distantFuture) < ($1.eventStart ?? .distantFuture) }
        let next = events.first { ($0.eventStart ?? .distantPast) > date.addingTimeInterval(-10 * 60) }
        let isSoon = next?.eventStart.map { $0 < date.addingTimeInterval(60 * 60) } ?? false
        let isLeavingSoon = trip?.urgentAfter.map { $0 <= date.addingTimeInterval(60 * 60) } ?? false
        let binsDue = live(bins, at: date)?.rows.first?.look?.days
        let late = day?.chores.first(where: \.isOverdue)
        let event = next.map(Moment.event), hasDinner = day?.dinner != nil
        func showing(_ data: HubWidgetData?) -> Bool { live(data, at: date)?.rows(at: date).isEmpty == false }

        let pressing = pick([
            (isLeavingSoon, .leave),
            (isSoon, event),
            (showing(trains), .trains),
            (binsDue == 0 && (5..<9).contains(hour), .bins),
            (hasDinner && (16..<19).contains(hour), .dinner),
            (binsDue == 1 && (19..<21).contains(hour), .bins),
            (hour >= 21 && showing(tomorrow), .tomorrow),
            ((8..<21).contains(hour), late.map(Moment.chore)),
            (trip != nil && !isLeavingSoon, .leave),
            (!isSoon, event),
        ])
        let later = pick([
            (hasDinner && hour < 16, .dinner),
            (binsDue == 1 && (12..<19).contains(hour), .bins),
        ])
        // Dinner and bins later on are nothing to act on yet.
        return (pressing.isEmpty ? [.clear] : pressing) + later
    }

    private func pick(_ moments: [(applies: Bool, moment: Moment?)]) -> [Moment] {
        moments.compactMap { $0.applies ? $0.moment : nil }
    }

    private func live(_ data: HubWidgetData?, at date: Date) -> HubWidgetData? {
        data.flatMap { date < $0.validUntil ? $0 : nil }
    }

    /// Every time the widget must be drawn again without new data.
    public func redraws(after date: Date, before limit: Date, calendar: Calendar = .current) -> [Date] {
        let hours = [5, 8, 9, 12, 16, 19, 21].compactMap { calendar.date(bySettingHour: $0, minute: 0, second: 0, of: date) }
        let events = (day?.events ?? []).filter { $0.isAllDay != true }.compactMap(\.eventStart)
        let starts = events.flatMap { [$0.addingTimeInterval(-60 * 60), $0.addingTimeInterval(10 * 60)] } + (day?.eventBoundaries(after: date, before: limit) ?? [])
        let pieces: [(HubWidgetSource, HubWidgetData?)] = [(.leaveBy, leaveBy), (.trains, trains)]
        let changes = pieces.flatMap { source, data in (data?.redraws(for: source, after: date, calendar: calendar) ?? []) + [data?.validUntil].compactMap { $0 } }
        let ticks = events.filter { $0 > date }.min().map { WidgetCountdown.ticks(to: $0, after: date) } ?? []
        return Set(hours + starts + changes + ticks).filter { $0 > date && $0 < limit }.sorted()
    }

    public func importance(at date: Date, calendar: Calendar = .current) -> WidgetWindow.Importance? {
        switch moments(at: date, calendar: calendar).first {
        case .leave: leaveBy?.rows(at: date).first?.isUrgent(at: date) == true ? .leaveNow : .soon
        case .event(let item): item.eventStart.map { $0 < date.addingTimeInterval(60 * 60) } == true ? .soon : nil
        case .trains: .soon
        case .dinner, .bins, .tomorrow: .partOfTheDay
        case .chore: .worthALook
        case .clear, nil: nil
        }
    }
}
