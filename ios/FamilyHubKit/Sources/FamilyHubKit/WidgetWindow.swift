import Foundation

/// A time when a widget matters more than usual. iOS can then bring it to the front of a Smart Stack.
public nonisolated struct WidgetWindow: Equatable, Sendable {
    /// Compared across widgets, so every score comes from this list.
    public enum Importance: Double, Sendable {
        case worthALook = 30
        case partOfTheDay = 60
        case soon = 90
        case leaveNow = 100
    }

    public let start: Date
    public let end: Date
    public let importance: Importance

    public init?(from start: Date, to end: Date, _ importance: Importance) {
        guard start < end else { return nil }
        self.start = start
        self.end = end
        self.importance = importance
    }

    public func contains(_ date: Date) -> Bool { start <= date && date < end }
}

extension [WidgetWindow] {
    public nonisolated func active(at date: Date) -> WidgetWindow? {
        filter { $0.contains(date) }.max { $0.importance.rawValue < $1.importance.rawValue }
    }
}

/// "In 45 min" and "Leave in 32 min", drawn again each minute.
public nonisolated enum WidgetCountdown {
    /// Longer waits show the time alone.
    public static let limit = 60

    public static func minutes(to target: Date, at now: Date) -> Int? {
        let minutes = Int((target.timeIntervalSince(now) / 60).rounded(.up))
        return (1...limit).contains(minutes) ? minutes : nil
    }

    /// Each minute of the last hour before `target`.
    public static func ticks(to target: Date, after now: Date) -> [Date] {
        (0...limit).map { target.addingTimeInterval(Double(-$0 * 60)) }.filter { $0 > now }.reversed()
    }
}

extension HubWidgetData {
    /// When this widget should come forward. Nothing for lists that rarely change by the hour.
    public nonisolated func windows(for source: HubWidgetSource, calendar: Calendar = .current) -> [WidgetWindow] {
        /// A snapshot is dropped at the household's midnight, so it only ever describes one day.
        func today(at hour: Int) -> Date { calendar.date(bySettingHour: hour, minute: 0, second: 0, of: capturedAt) ?? capturedAt }
        func dueWithin(_ days: Int) -> Bool { rows.contains { $0.look?.days.map { $0 <= days } ?? false } }
        switch source {
        case .bins:
            guard let days = rows.first?.look?.days else { return [] }
            return [days == 0 ? WidgetWindow(from: today(at: 5), to: today(at: 9), .partOfTheDay)
                    : days == 1 ? WidgetWindow(from: today(at: 16), to: validUntil, .partOfTheDay) : nil].compactMap { $0 }
        case .leaveBy:
            return rows.flatMap { row -> [WidgetWindow?] in
                guard let leaveAt = row.urgentAfter, let start = row.hideAfter else { return [] }
                return [WidgetWindow(from: leaveAt.addingTimeInterval(-60 * 60), to: leaveAt, .soon), WidgetWindow(from: leaveAt, to: start, .leaveNow)]
            }.compactMap { $0 }
        case .trains:
            return rows.isEmpty ? [] : [WidgetWindow(from: capturedAt, to: validUntil, .soon)].compactMap { $0 }
        case .tomorrow:
            return rows.isEmpty ? [] : [WidgetWindow(from: today(at: 20), to: validUntil, .partOfTheDay)].compactMap { $0 }
        case .upkeep:
            return dueWithin(7) ? [WidgetWindow(from: today(at: 9), to: today(at: 21), .worthALook)].compactMap { $0 } : []
        case .bills:
            return dueWithin(1) ? [WidgetWindow(from: today(at: 9), to: today(at: 21), .worthALook)].compactMap { $0 } : []
        case .shopping, .lowStock, .dinners:
            return []
        }
    }

    /// Every time the widget must be drawn again without new data.
    public nonisolated func redraws(for source: HubWidgetSource, after date: Date, calendar: Calendar = .current) -> [Date] {
        let edges = windows(for: source, calendar: calendar).flatMap { [$0.start, $0.end] }
        // Only the next trip counts down, which keeps the timeline short.
        let ticks = source == .leaveBy ? rows(at: date).compactMap(\.urgentAfter).first { $0 > date }.map { WidgetCountdown.ticks(to: $0, after: date) } ?? [] : []
        return Set(changes(after: date) + edges + ticks).filter { $0 > date && $0 < validUntil }.sorted()
    }
}

extension TodayWidgetData {
    /// When a widget of this kind should come forward.
    public nonisolated func windows(for kind: String, on day: Date, calendar: Calendar = .current) -> [WidgetWindow] {
        func at(_ hour: Int) -> Date { calendar.date(bySettingHour: hour, minute: 0, second: 0, of: day) ?? day }
        switch kind {
        case WidgetKind.today:
            return isClear ? [] : [WidgetWindow(from: at(5), to: at(10), .partOfTheDay)].compactMap { $0 }
        case WidgetKind.tonight, WidgetKind.mealPlan:
            return dinner == nil ? [] : [WidgetWindow(from: at(16), to: at(20), .partOfTheDay)].compactMap { $0 }
        case WidgetKind.upNext:
            return events.filter { $0.isAllDay != true }.compactMap(\.eventStart).compactMap { start in
                WidgetWindow(from: start.addingTimeInterval(-60 * 60), to: start.addingTimeInterval(10 * 60), .soon)
            }
        case WidgetKind.chores:
            return overdueCount > 0 ? [WidgetWindow(from: at(9), to: at(21), .worthALook)].compactMap { $0 } : []
        default:
            return []
        }
    }

    /// Every time the widget must be drawn again without new data, before `limit`.
    public nonisolated func redraws(for kind: String, after date: Date, before limit: Date, calendar: Calendar = .current) -> [Date] {
        let edges = windows(for: kind, on: date, calendar: calendar).flatMap { [$0.start, $0.end] }
        let next = events.filter { $0.isAllDay != true }.compactMap(\.eventStart).filter { $0 > date }.min()
        let ticks = kind == WidgetKind.upNext ? next.map { WidgetCountdown.ticks(to: $0, after: date) } ?? [] : []
        return Set(eventBoundaries(after: date, before: limit) + edges + ticks).filter { $0 > date && $0 < limit }.sorted()
    }
}

extension GoalsWidgetData {
    /// A goal matters most in the last two days it can still be reached.
    public nonisolated var windows: [WidgetWindow] {
        items.compactMap { WidgetWindow(from: $0.periodEnd.addingTimeInterval(-2 * 24 * 60 * 60), to: $0.periodEnd, .worthALook) }
    }
}
