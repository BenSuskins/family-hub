@testable import FamilyHubKit
import XCTest

final class CalendarMonthsLayoutTests: XCTestCase {
    private func layout(rowHeight: Double) -> CalendarMonthsLayout {
        CalendarMonthsLayout(weekCounts: [6, 5, 4], titleHeight: 44, rowHeight: rowHeight, spacing: 12)
    }

    func testMonthsNeverOverlapAtAnyRowHeight() async {
        for rowHeight in stride(from: 44.0, through: 196.0, by: 7.5) {
            let layout = layout(rowHeight: rowHeight)
            for index in 0..<2 {
                XCTAssertEqual(layout.top(of: index) + layout.height(of: index) + 12, layout.top(of: index + 1), accuracy: 0.001)
            }
            XCTAssertEqual(layout.totalHeight, layout.top(of: 2) + layout.height(of: 2) + 12, accuracy: 0.001)
        }
    }

    func testFindsTheMonthAtAnOffset() async {
        let layout = layout(rowHeight: 100)
        XCTAssertEqual(layout.index(at: -50), 0)
        XCTAssertEqual(layout.index(at: 655), 0)
        XCTAssertEqual(layout.index(at: 656), 1)
        XCTAssertEqual(layout.index(at: 1_212), 2)
        XCTAssertEqual(layout.index(at: 99_999), 2)
    }

    func testResizingKeepsTheSameWeekUnderTheFingers() async {
        let layout = layout(rowHeight: 100)
        // Halfway down the second month's third week.
        XCTAssertEqual(layout.offset(656 + 44 + 250, withRowHeight: 50), 356 + 44 + 125, accuracy: 0.001)
        // The heading and the space below a month do not resize.
        XCTAssertEqual(layout.offset(656 + 20, withRowHeight: 50), 356 + 20, accuracy: 0.001)
        XCTAssertEqual(layout.offset(656 - 5, withRowHeight: 50), 356 - 5, accuracy: 0.001)
    }

    func testWeekCountMatchesTheDrawnDays() async {
        for firstWeekday in [1, 2, 7] {
            var calendar = Calendar(identifier: .gregorian)
            calendar.timeZone = TimeZone(secondsFromGMT: 0)!
            calendar.firstWeekday = firstWeekday
            let schedule = CalendarSchedule(calendar: calendar)
            for month in 1...24 {
                let date = calendar.date(from: DateComponents(year: 2026, month: month, day: 1))!
                XCTAssertEqual(schedule.weekCount(inMonthContaining: date) * 7, schedule.monthDays(containing: date).count)
            }
        }
    }
}
