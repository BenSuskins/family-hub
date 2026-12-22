import XCTest
@testable import FamilyHubKit

@MainActor
final class CalendarScheduleTests: XCTestCase {
    private var calendar: Calendar {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "Europe/London")!
        calendar.firstWeekday = 2
        return calendar
    }

    private func date(_ value: String) -> Date { ISO8601DateFormatter().date(from: value)! }

    func testSubscriptionColorsMapToDisplayableHexValues() {
        let colors: [(CalendarSubscriptionColor, String)] = [
            (.indigo, "#6366F1"), (.violet, "#8B5CF6"), (.rose, "#F43F5E"),
            (.red, "#EF4444"), (.orange, "#F97316"), (.amber, "#F59E0B"),
            (.emerald, "#10B981"), (.teal, "#14B8A6"), (.sky, "#0EA5E9"),
            (.blue, "#3B82F6")
        ]
        for (color, expectedHex) in colors {
            XCTAssertEqual(color.hex, expectedHex)
        }
    }

    func testEventAppearsOnEachDayItOccupiesWithoutIncludingItsExclusiveEnd() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let event = CalendarEvent(id: "trip", title: "Trip", description: "", location: "",
                                  startTime: date("2026-04-01T00:00:00Z"),
                                  endTime: date("2026-04-03T00:00:00Z"), allDay: true, color: "")
        XCTAssertTrue(schedule.contains(event, on: date("2026-04-01T12:00:00Z")))
        XCTAssertTrue(schedule.contains(event, on: date("2026-04-02T12:00:00Z")))
        XCTAssertFalse(schedule.contains(event, on: date("2026-04-03T12:00:00Z")))
    }
    func testMonthGridUsesTheLocalWeekStartAndIncludesLeapDay() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let days = schedule.monthDays(containing: date("2024-02-10T12:00:00Z"))
        XCTAssertEqual(days.count, 35)
        XCTAssertEqual(days.compactMap { $0 }.count, 29)
        XCTAssertNil(days[0])
        XCTAssertEqual(schedule.dayKey(days[3]!), "2024-02-01")
        XCTAssertEqual(schedule.dayKey(days[31]!), "2024-02-29")
        XCTAssertEqual(schedule.dayKey(schedule.weekStart(containing: date("2024-02-10T12:00:00Z"))), "2024-02-05")
    }

    func testTimelinePlacesOverlapsInColumnsAndUsesWallTimeAcrossDaylightSaving() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let first = CalendarEvent(id: "first", title: "First", description: "", location: "",
                                  startTime: date("2026-03-29T08:00:00Z"), endTime: date("2026-03-29T09:00:00Z"),
                                  allDay: false, color: "")
        let second = CalendarEvent(id: "second", title: "Second", description: "", location: "",
                                   startTime: date("2026-03-29T08:30:00Z"), endTime: date("2026-03-29T10:00:00Z"),
                                   allDay: false, color: "")
        let placements = schedule.placements(for: [second, first], on: first.startTime)
        XCTAssertEqual(placements.count, 2)
        XCTAssertEqual(placements[0].startMinute, 540)
        XCTAssertEqual(placements[0].endMinute, 600)
        XCTAssertEqual(placements[0].column, 0)
        XCTAssertEqual(placements[1].column, 1)
        XCTAssertEqual(placements.map(\.columnCount), [2, 2])
    }

    func testAllDayDatesDoNotShiftWhenTheDeviceTimeZoneChanges() async {
        var pacific = calendar
        pacific.timeZone = TimeZone(identifier: "America/Los_Angeles")!
        let schedule = CalendarSchedule(calendar: pacific)
        let event = CalendarEvent(id: "holiday", title: "Holiday", description: "", location: "",
                                  startTime: date("2026-04-01T00:00:00Z"),
                                  endTime: date("2026-04-02T00:00:00Z"), allDay: true, color: "")
        XCTAssertFalse(schedule.contains(event, on: date("2026-03-31T12:00:00Z")))
        XCTAssertTrue(schedule.contains(event, on: date("2026-04-01T12:00:00Z")))
        XCTAssertFalse(schedule.contains(event, on: date("2026-04-02T12:00:00Z")))
    }

    func testShortEventsKeepSeparateTouchTargetsAtSmallTimelineScales() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let first = CalendarEvent(id: "first", title: "First", description: "", location: "",
                                  startTime: date("2026-04-01T08:00:00Z"), endTime: date("2026-04-01T08:10:00Z"),
                                  allDay: false, color: "")
        let second = CalendarEvent(id: "second", title: "Second", description: "", location: "",
                                   startTime: date("2026-04-01T08:40:00Z"), endTime: date("2026-04-01T08:50:00Z"),
                                   allDay: false, color: "")
        let placements = schedule.placements(for: [first, second], on: first.startTime, minimumMinutes: 60)
        XCTAssertEqual(placements.map(\.columnCount), [2, 2])
        XCTAssertEqual(placements.map(\.column), [0, 1])
    }

    private func event(_ id: String, _ start: String, _ end: String?, allDay: Bool = true) -> CalendarEvent {
        CalendarEvent(id: id, title: id, description: "", location: "", startTime: date(start),
                      endTime: end.map { date($0) }, allDay: allDay, color: "")
    }

    private func week(_ schedule: CalendarSchedule) -> [Date?] {
        (0..<7).map { schedule.adding(.day, value: $0, to: schedule.date(forDayKey: "2026-12-14")!) }
    }

    func testDayKeysRoundTripAndIgnoreTheTime() async {
        let schedule = CalendarSchedule(calendar: calendar)
        XCTAssertEqual(schedule.dayKey(schedule.date(forDayKey: "2026-07-05T00:00:00Z")!), "2026-07-05")
        XCTAssertNil(schedule.date(forDayKey: "tomorrow"))
    }

    func testOccupiedDaysMatchContainsAcrossDaylightSavingAndTheInterval() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let interval = calendar.dateInterval(of: .month, for: date("2026-03-10T12:00:00Z"))!
        let days = schedule.monthDays(containing: interval.start).compactMap { $0 }
        for event in [
            event("clocks", "2026-03-28T00:00:00Z", "2026-03-31T00:00:00Z"),
            event("from-february", "2026-02-27T00:00:00Z", "2026-03-03T00:00:00Z"),
            event("into-april", "2026-03-30T00:00:00Z", "2026-04-09T00:00:00Z"),
            event("late", "2026-03-05T22:00:00Z", "2026-03-06T01:00:00Z", allDay: false),
            event("no-end", "2026-03-05T22:00:00Z", nil, allDay: false),
            event("ends-first", "2026-03-05T22:00:00Z", "2026-03-04T22:00:00Z", allDay: false),
            event("outside", "2026-05-05T00:00:00Z", "2026-05-06T00:00:00Z"),
        ] {
            XCTAssertEqual(schedule.days(occupiedBy: event, in: interval),
                           days.filter { schedule.contains(event, on: $0) }, event.id)
        }
    }

    func testOnlyLongEventsBecomeBars() async {
        let schedule = CalendarSchedule(calendar: calendar)
        XCTAssertTrue(schedule.isMultiDay(event("trip", "2026-12-14T00:00:00Z", "2026-12-16T00:00:00Z")))
        XCTAssertFalse(schedule.isMultiDay(event("day", "2026-12-14T00:00:00Z", "2026-12-15T00:00:00Z")))
        XCTAssertFalse(schedule.isMultiDay(event("party", "2026-12-14T21:00:00Z", "2026-12-15T01:00:00Z", allDay: false)))
        XCTAssertTrue(schedule.isMultiDay(event("shift", "2026-12-14T09:00:00Z", "2026-12-15T17:00:00Z", allDay: false)))
    }

    func testWeekLayoutStacksBarsAndFillsTheGapsWithItems() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let layout = schedule.weekLayout(
            days: week(schedule),
            multiDayEvents: [
                event("b", "2026-12-15T00:00:00Z", "2026-12-18T00:00:00Z"),
                event("a", "2026-12-12T00:00:00Z", "2026-12-16T00:00:00Z"),
                event("c", "2026-12-20T00:00:00Z", "2026-12-23T00:00:00Z"),
            ],
            itemCounts: [1, 1, 1, 0, 0, 0, 1], capacity: 4)
        XCTAssertEqual(layout.bars.map(\.id), ["a", "b", "c"])
        XCTAssertEqual(layout.bars.map(\.line), [0, 1, 0])
        XCTAssertEqual(layout.bars.map(\.firstColumn), [0, 1, 6])
        XCTAssertEqual(layout.bars.map(\.lastColumn), [1, 3, 6])
        XCTAssertEqual(layout.bars.map(\.continuesBefore), [true, false, false])
        XCTAssertEqual(layout.bars.map(\.continuesAfter), [false, false, true])
        XCTAssertEqual(layout.itemLines, [[1], [2], [0], [], [], [], [1]])
        XCTAssertEqual(layout.hiddenCounts, Array(repeating: 0, count: 7))
    }

    func testWeekLayoutCountsEveryHiddenItem() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let events = [
            event("a", "2026-12-14T00:00:00Z", "2026-12-17T00:00:00Z"),
            event("b", "2026-12-14T00:00:00Z", "2026-12-16T00:00:00Z"),
        ]
        let counts = [2, 0, 3, 2, 0, 0, 0]
        for capacity in 1...5 {
            let layout = schedule.weekLayout(days: week(schedule), multiDayEvents: events, itemCounts: counts, capacity: capacity)
            for column in 0..<7 {
                let bars = layout.bars.filter { $0.firstColumn <= column && column <= $0.lastColumn }
                let all = counts[column] + [2, 2, 1, 0, 0, 0, 0][column]
                XCTAssertEqual(bars.count + layout.itemLines[column].count + layout.hiddenCounts[column], all)
                let lines = bars.map(\.line) + layout.itemLines[column]
                XCTAssertEqual(Set(lines).count, lines.count)
                let limit = layout.hiddenCounts[column] > 0 ? capacity - 1 : capacity
                XCTAssertTrue(lines.allSatisfy { $0 < limit })
            }
        }
    }

    func testWeekLayoutKeepsBarsInsideTheMonth() async {
        let schedule = CalendarSchedule(calendar: calendar)
        var days = week(schedule)
        days[0] = nil
        days[1] = nil
        let layout = schedule.weekLayout(days: days, multiDayEvents: [event("a", "2026-12-14T00:00:00Z", "2026-12-18T00:00:00Z")],
                                         itemCounts: Array(repeating: 0, count: 7), capacity: 3)
        XCTAssertEqual(layout.bars.map(\.firstColumn), [2])
        XCTAssertEqual(layout.bars.map(\.continuesBefore), [true])
    }

    func testAllDayLayoutDrawsEachAllDayEventOnceAndSkipsTimedEvents() async {
        let schedule = CalendarSchedule(calendar: calendar)
        let trip = event("trip", "2026-12-14T00:00:00Z", "2026-12-17T00:00:00Z")
        let events = [trip, trip, event("day", "2026-12-15T00:00:00Z", "2026-12-16T00:00:00Z"),
                      event("timed", "2026-12-15T09:00:00Z", "2026-12-15T10:00:00Z", allDay: false)]
        let layout = schedule.allDayLayout(days: week(schedule).compactMap { $0 }, events: events, capacity: 3)
        XCTAssertEqual(layout.bars.map(\.id), ["trip", "day"])
        XCTAssertEqual(layout.bars.map(\.line), [0, 1])
        XCTAssertEqual(layout.bars.map(\.lastColumn), [2, 1])
        XCTAssertEqual(layout.hiddenCounts, Array(repeating: 0, count: 7))

        let day = schedule.allDayLayout(days: [schedule.date(forDayKey: "2026-12-15")!], events: events, capacity: 1)
        XCTAssertTrue(day.bars.isEmpty)
        XCTAssertEqual(day.hiddenCounts, [2])
    }
}
