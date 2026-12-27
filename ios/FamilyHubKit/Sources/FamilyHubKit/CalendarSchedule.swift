import Foundation

public struct CalendarSchedule {
    public let calendar: Calendar

    public init(calendar: Calendar = .current) {
        self.calendar = calendar
    }

    public func monthStart(containing date: Date) -> Date {
        calendar.interval(of: .month, containing: date).start
    }

    public func weekStart(containing date: Date) -> Date {
        calendar.interval(of: .weekOfYear, containing: date).start
    }

    public func adding(_ component: Calendar.Component, value: Int, to date: Date) -> Date {
        calendar.adding(component, value: value, to: date)
    }

    public func monthDays(containing date: Date) -> [Date?] {
        let start = monthStart(containing: date)
        let offset = (calendar.component(.weekday, from: start) - calendar.firstWeekday + 7) % 7
        let count = calendar.numberOfDaysInMonth(containing: start)
        let trailing = (7 - (offset + count) % 7) % 7
        return Array(repeating: nil, count: offset)
            + (0..<count).map { adding(.day, value: $0, to: start) }
            + Array(repeating: nil, count: trailing)
    }

    /// How many rows the month needs, without building its days.
    public func weekCount(inMonthContaining date: Date) -> Int {
        let start = monthStart(containing: date)
        let offset = (calendar.component(.weekday, from: start) - calendar.firstWeekday + 7) % 7
        return (offset + calendar.numberOfDaysInMonth(containing: start) + 6) / 7
    }

    public func dayKey(_ date: Date) -> String {
        var wireCalendar = Calendar(identifier: .gregorian)
        wireCalendar.timeZone = calendar.timeZone
        let year = wireCalendar.component(.year, from: date)
        let month = wireCalendar.component(.month, from: date)
        let day = wireCalendar.component(.day, from: date)
        return String(format: "%04d-%02d-%02d", year, month, day)
    }

    public func monthKey(_ date: Date) -> String {
        String(dayKey(date).prefix(7))
    }

    /// The local start of the day named by a `yyyy-MM-dd` key. Anything after the date is ignored.
    public func date(forDayKey key: String) -> Date? {
        let parts = key.prefix(10).split(separator: "-").compactMap { Int($0) }
        guard parts.count == 3 else { return nil }
        var wireCalendar = Calendar(identifier: .gregorian)
        wireCalendar.timeZone = calendar.timeZone
        return wireCalendar.date(from: DateComponents(year: parts[0], month: parts[1], day: parts[2]))
            .map { calendar.startOfDay(for: $0) }
    }

    public func contains(_ event: CalendarEvent, on date: Date) -> Bool {
        let day = calendar.interval(of: .day, containing: date)
        let (startTime, endTime) = localTimes(event)
        if let end = endTime {
            return startTime < day.end && end > day.start
        }
        return startTime >= day.start && startTime < day.end
    }

    /// The start of every day an event occupies, limited to `interval`.
    public func days(occupiedBy event: CalendarEvent, in interval: DateInterval) -> [Date] {
        let (startTime, endTime) = localTimes(event)
        var day = calendar.startOfDay(for: max(startTime, interval.start))
        guard let end = endTime else {
            return startTime >= interval.start && startTime < interval.end ? [day] : []
        }
        var result: [Date] = []
        while day < min(end, interval.end) {
            result.append(day)
            let nextDay = calendar.startOfDay(for: adding(.day, value: 1, to: day))
            guard nextDay > day else { break }
            day = nextDay
        }
        return result
    }

    /// Whether the month grid draws an event as one bar across its days. An evening
    /// event that ends after midnight stays a normal item.
    public func isMultiDay(_ event: CalendarEvent) -> Bool {
        let (startTime, endTime) = localTimes(event)
        guard let end = endTime, event.allDay || end.timeIntervalSince(startTime) >= 86_400 else { return false }
        return end > calendar.interval(of: .day, containing: startTime).end
    }

    /// Start and end on the device's calendar. The end is nil unless it is after the start.
    private func localTimes(_ event: CalendarEvent) -> (start: Date, end: Date?) {
        let start = event.allDay ? localAllDayDate(event.startTime) : event.startTime
        let end = event.endTime.map { event.allDay ? localAllDayDate($0) : $0 }
        return (start, end.flatMap { $0 > start ? $0 : nil })
    }

    /// Arranges one week of the month grid. Multi-day events take the highest free
    /// line across all their days, then single-day items fill the gaps in order.
    /// A day with more items than `capacity` gives its last line to a hidden count.
    public func weekLayout(days: [Date?], multiDayEvents: [CalendarEvent], itemCounts: [Int], capacity: Int) -> CalendarWeekLayout {
        var occupied = Array(repeating: Set<Int>(), count: days.count)
        var bars: [CalendarWeekBar] = []
        let spans = multiDayEvents.compactMap { event -> (event: CalendarEvent, first: Int, last: Int, firstDay: Date, lastDay: Date)? in
            let columns = days.enumerated().compactMap { index, day -> (index: Int, day: Date)? in
                guard let day, contains(event, on: day) else { return nil }
                return (index, day)
            }
            guard let first = columns.first, let last = columns.last else { return nil }
            return (event, first.index, last.index, first.day, last.day)
        }.sorted {
            if $0.first != $1.first { return $0.first < $1.first }
            if $0.last != $1.last { return $0.last > $1.last }
            return $0.event.id < $1.event.id
        }
        for span in spans {
            var line = 0
            while (span.first...span.last).contains(where: { occupied[$0].contains(line) }) { line += 1 }
            for column in span.first...span.last { occupied[column].insert(line) }
            bars.append(CalendarWeekBar(
                event: span.event, firstColumn: span.first, lastColumn: span.last, line: line,
                continuesBefore: contains(span.event, on: adding(.day, value: -1, to: span.firstDay)),
                continuesAfter: contains(span.event, on: adding(.day, value: 1, to: span.lastDay))
            ))
        }

        var itemLines: [[Int]] = []
        for column in days.indices {
            var lines: [Int] = []
            var line = 0
            while lines.count < itemCounts[column] {
                if !occupied[column].contains(line) { lines.append(line) }
                line += 1
            }
            itemLines.append(lines)
        }

        let overflows = days.indices.map { column in
            max(occupied[column].max() ?? -1, itemLines[column].last ?? -1) >= capacity
        }
        let visibleBars = bars.filter { bar in
            bar.line < capacity - 1
                || bar.line == capacity - 1 && !(bar.firstColumn...bar.lastColumn).contains { overflows[$0] }
        }
        let hiddenCounts = days.indices.map { column in
            let limit = overflows[column] ? capacity - 1 : capacity
            let hiddenItems = itemLines[column].filter { $0 >= limit }.count
            let covers = { (bar: CalendarWeekBar) in bar.firstColumn <= column && column <= bar.lastColumn }
            itemLines[column].removeAll { $0 >= limit }
            return hiddenItems + bars.filter(covers).count - visibleBars.filter(covers).count
        }
        return CalendarWeekLayout(bars: visibleBars, itemLines: itemLines, hiddenCounts: hiddenCounts)
    }

    /// Arranges the all-day events of a day or week as bars. Timed events are left out.
    public func allDayLayout(days: [Date], events: [CalendarEvent], capacity: Int) -> CalendarWeekLayout {
        var seen: Set<String> = []
        let allDayEvents = events.filter { $0.allDay && seen.insert($0.id).inserted }
        return weekLayout(days: days, multiDayEvents: allDayEvents,
                          itemCounts: Array(repeating: 0, count: days.count), capacity: capacity)
    }

    private func localAllDayDate(_ date: Date) -> Date {
        var source = Calendar(identifier: .gregorian)
        source.timeZone = .gmt
        var destination = source
        destination.timeZone = calendar.timeZone
        return destination.date(from: source.dateComponents([.year, .month, .day], from: date)) ?? date
    }

    public func minuteOfDay(_ date: Date) -> Double {
        let minutes = calendar.component(.hour, from: date) * 60 + calendar.component(.minute, from: date)
        return Double(minutes) + Double(calendar.component(.second, from: date)) / 60
    }

    public func placements(for events: [CalendarEvent], on date: Date, minimumMinutes: Double = 30) -> [CalendarPlacement] {
        let day = calendar.interval(of: .day, containing: date)
        let entries = events.filter { !$0.allDay && contains($0, on: date) }
            .sorted { $0.startTime == $1.startTime ? $0.id < $1.id : $0.startTime < $1.startTime }
        var result: [CalendarPlacement] = []
        var group: [CalendarPlacement] = []
        var columnEnds: [Double] = []
        var groupEnd = 0.0

        func appendGroup() {
            result += group.map {
                CalendarPlacement(event: $0.event, startMinute: $0.startMinute, endMinute: $0.endMinute,
                                  column: $0.column, columnCount: columnEnds.count)
            }
        }

        for event in entries {
            let start = event.startTime <= day.start ? 0 : minuteOfDay(event.startTime)
            let eventEnd = event.endTime.flatMap { $0 > event.startTime ? $0 : nil }
            let end = eventEnd.map { $0 >= day.end ? 1440 : minuteOfDay($0) } ?? min(1440, start + 30)
            let visibleEnd = min(1440, max(start + max(1, minimumMinutes), end))
            if !group.isEmpty && start >= groupEnd {
                appendGroup()
                group = []
                columnEnds = []
                groupEnd = 0
            }
            let column = columnEnds.firstIndex(where: { $0 <= start }) ?? columnEnds.count
            if column == columnEnds.count { columnEnds.append(visibleEnd) }
            else { columnEnds[column] = visibleEnd }
            groupEnd = max(groupEnd, visibleEnd)
            group.append(CalendarPlacement(event: event, startMinute: start, endMinute: max(start + 1, end),
                                           column: column, columnCount: 1))
        }
        appendGroup()
        return result
    }
}

public struct CalendarPlacement: Identifiable {
    public var id: String { event.id }
    public let event: CalendarEvent
    public let startMinute: Double
    public let endMinute: Double
    public let column: Int
    public let columnCount: Int
}

/// One week's segment of a multi-day event in the month grid.
public struct CalendarWeekBar: Identifiable {
    public var id: String { event.id }
    public let event: CalendarEvent
    public let firstColumn: Int
    public let lastColumn: Int
    public let line: Int
    public let continuesBefore: Bool
    public let continuesAfter: Bool
}

public struct CalendarWeekLayout {
    public let bars: [CalendarWeekBar]
    /// The line for each visible single-day item, by column. Later items are hidden.
    public let itemLines: [[Int]]
    public let hiddenCounts: [Int]
}
