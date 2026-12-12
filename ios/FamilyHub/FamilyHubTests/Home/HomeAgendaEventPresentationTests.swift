import XCTest
import FamilyHubKit
@testable import FamilyHub

final class HomeAgendaEventPresentationTests: XCTestCase {
    func testAgendaKeepsCurrentAndUpcomingAheadOfFinishedEvents() {
        let events = [8, 9, 10, 11, 12].map { hour in
            CalendarEvent(id: String(hour), title: "Event", description: "", location: "",
                          startTime: date(hour: hour), endTime: date(hour: hour + 1), allDay: false, color: "")
        }
        let preview = HomeAgendaEventPresentation.preview(events.reversed(), at: date(hour: 11, minute: 30))
        XCTAssertEqual(preview.map(\.id), ["11", "12", "10"])
    }

    func testDayOrderAndNextAction() async throws {
        XCTAssertEqual(TodaySection.order(hour: 8).first, .commute)
        XCTAssertEqual(TodaySection.order(hour: 14).first, .agenda)
        XCTAssertEqual(TodaySection.order(hour: 18).first, .meals)
        let event = makeEvent(endTime: date(hour: 11))
        let stats = DashboardStats(choresDueToday: 0, choresOverdue: 0, choresDueTodayList: [],
            choresOverdueList: [], mealsThisWeek: 1,
            todayMeals: [MealPlan(date: "2026-10-22", mealType: "dinner", name: "Soup", notes: "", recipeID: nil)],
            events: [event], tomorrowEvents: [event])
        guard case .event = TodayFocus.next(in: stats, overdue: [], at: date(hour: 9, minute: 30)) else {
            return XCTFail("Upcoming event should lead")
        }
        guard case .dinner = TodayFocus.next(in: stats, overdue: [], at: date(hour: 18)) else {
            return XCTFail("Dinner should lead")
        }
        guard case .tomorrow = TodayFocus.next(in: stats, overdue: [], at: date(hour: 21)) else {
            return XCTFail("Tomorrow should lead")
        }
    }

    func testEventIsNotPastBeforeItsEnd() {
        let event = makeEvent(endTime: date(hour: 11))

        XCTAssertFalse(HomeAgendaEventPresentation.isPast(event: event, at: date(hour: 10, minute: 59)))
    }

    func testEventIsPastAtItsEnd() {
        let event = makeEvent(endTime: date(hour: 11))

        XCTAssertTrue(HomeAgendaEventPresentation.isPast(event: event, at: date(hour: 11)))
    }

    func testEventIsPastAfterItsEnd() {
        let event = makeEvent(endTime: date(hour: 11))

        XCTAssertTrue(HomeAgendaEventPresentation.isPast(event: event, at: date(hour: 11, minute: 1)))
    }

    func testEventWithoutEndTimeIsNotPast() {
        let event = makeEvent(endTime: nil)

        XCTAssertFalse(HomeAgendaEventPresentation.isPast(event: event, at: date(hour: 23, minute: 59)))
    }

    private func makeEvent(endTime: Date?) -> CalendarEvent {
        CalendarEvent(
            id: "event",
            title: "Family dinner",
            description: "",
            location: "Home",
            startTime: date(hour: 10),
            endTime: endTime,
            allDay: false,
            color: "#007AFF"
        )
    }

    private func date(hour: Int, minute: Int = 0) -> Date {
        Calendar(identifier: .gregorian).date(
            from: DateComponents(year: 2026, month: 10, day: 22, hour: hour, minute: minute)
        )!
    }
}
