import XCTest
@testable import FamilyHubKit

final class RightNowTests: XCTestCase {
    /// Friday 8 January 2027, 12:00 UTC.
    private static let noon = Date(timeIntervalSince1970: 1_799_409_600)
    private static let calendar: Calendar = {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .gmt
        return calendar
    }()

    private func at(_ hour: Int, _ minute: Int = 0) -> Date { Self.noon.addingTimeInterval(Double((hour - 12) * 60 + minute) * 60) }

    private func hub(_ rows: [HubWidgetData.Row]) -> HubWidgetData {
        HubWidgetData(rows: rows, emptyText: "", capturedAt: Self.noon, validUntil: at(24))
    }

    private func event(_ title: String, _ start: Date) -> TodayWidgetData.Item {
        .init(id: title, kind: .event, title: title, eventStart: start, eventEnd: start.addingTimeInterval(3600), isAllDay: false)
    }

    private let late = TodayWidgetData.Item(id: "late", kind: .chore, title: "Hoover", isOverdue: true, choreID: "late", assigneeID: "sam")
    private var bins: HubWidgetData { hub([.init(id: "b", title: "Garden", look: .init(days: 1))]) }
    private var tomorrow: HubWidgetData { hub([.init(id: "t", title: "Dentist")]) }

    private func day(_ events: [TodayWidgetData.Item] = [], chores: [TodayWidgetData.Item] = [], dinner: Bool = true) -> TodayWidgetData {
        TodayWidgetData(items: events + chores, choreItems: chores, eventItems: events, totalItemCount: 0, overdueCount: chores.count, dueTodayCount: 0, eventCount: events.count,
                        meals: dinner ? [.init(slot: .dinner, name: "Curry")] : [], capturedAt: Self.noon, validUntil: at(24))
    }

    private func first(_ now: RightNow, _ date: Date) -> RightNow.Moment? { now.moments(at: date, calendar: Self.calendar).first }

    func testAnOrdinaryBinDay() {
        let swim = event("Swimming", at(15))
        let now = RightNow(day: day([swim]), bins: bins, tomorrow: tomorrow)
        XCTAssertEqual(first(now, at(10)), .event(swim))
        XCTAssertEqual(first(now, at(16)), .dinner)
        XCTAssertEqual(first(now, at(19)), .bins)
        XCTAssertEqual(first(now, at(21)), .tomorrow)
        XCTAssertEqual(now.moments(at: at(14, 30), calendar: Self.calendar), [.event(swim), .dinner, .bins])
    }

    func testBinsStayAwayOnOtherDays() {
        let later = RightNow(day: day(), bins: hub([.init(id: "b", title: "Garden", look: .init(days: 3))]))
        for hour in 0..<24 { XCTAssertFalse(later.moments(at: at(hour), calendar: Self.calendar).contains(.bins)) }
        let today = RightNow(bins: hub([.init(id: "b", title: "Garden", look: .init(days: 0))]))
        XCTAssertEqual(first(today, at(7)), .bins)
        XCTAssertEqual(first(today, at(9)), .clear)
    }

    func testATripReplacesItsEvent() {
        let trip = hub([.init(id: "trip", title: "Leave", detail: "Swimming", urgentAfter: at(14), hideAfter: at(14, 30))])
        let now = RightNow(day: day([event("Swimming", at(14, 30))]), leaveBy: trip)
        XCTAssertEqual(now.moments(at: at(13, 30), calendar: Self.calendar), [.leave, .dinner])
        XCTAssertEqual(now.importance(at: at(13, 30), calendar: Self.calendar), .soon)
        XCTAssertEqual(now.importance(at: at(14, 5), calendar: Self.calendar), .leaveNow)
    }

    func testAnOverdueChoreWaitsForDaytime() {
        let now = RightNow(day: day(chores: [late], dinner: false))
        XCTAssertEqual(first(now, at(10)), .chore(late))
        XCTAssertEqual(first(now, at(6)), .clear)
        XCTAssertEqual(first(now, at(22)), .clear)
    }

    func testAQuietMorningIsClearAndOldPlansAreIgnored() {
        XCTAssertEqual(RightNow(day: day()).moments(at: at(10), calendar: Self.calendar), [.clear, .dinner])
        XCTAssertNil(RightNow(day: day()).importance(at: at(10), calendar: Self.calendar))
        XCTAssertEqual(RightNow(day: day(chores: [late]), bins: bins).moments(at: at(34), calendar: Self.calendar), [.clear])
        XCTAssertEqual(RightNow().moments(at: at(10), calendar: Self.calendar), [.clear])
    }

    func testItRedrawsWhenTheAnswerChanges() {
        let now = RightNow(day: day([event("Swimming", at(15))]), bins: bins, tomorrow: tomorrow)
        let redraws = now.redraws(after: Self.noon, before: at(24), calendar: Self.calendar)
        var shown = first(now, Self.noon)
        for minute in 1..<(12 * 60) {
            let date = at(12, minute), moment = first(now, date)
            if moment != shown { XCTAssertTrue(redraws.contains(date), "Nothing redraws at \(date)") }
            shown = moment
        }
    }

    // MARK: - Settings and taps

    func testOnePersonsChores() {
        let other = TodayWidgetData.Item(id: "o", kind: .chore, title: "Dishes", choreID: "o", assigneeID: "alex")
        let mine = day([event("Swimming", at(15))], chores: [late, other]).chores(of: "alex")
        XCTAssertEqual(mine.chores.map(\.id), ["o"])
        XCTAssertEqual([mine.choreCount, mine.overdueCount, mine.eventCount], [1, 0, 1])
        XCTAssertNotNil(mine.dinner)
    }

    @MainActor
    func testDinnersCoverSixDaysFromToday() async {
        let plan = MealPlan(date: APIDate.dayString(Self.noon.addingTimeInterval(86_400)), mealType: "dinner", name: "Soup", notes: "", recipeID: nil)
        let lunch = MealPlan(date: APIDate.dayString(Self.noon), mealType: "lunch", name: "Salad", notes: "", recipeID: nil)
        XCTAssertEqual(HubWidgetData.dinners([plan, lunch], now: Self.noon).rows.map(\.title), ["", "Soup", "", "", "", ""])
    }

    @MainActor
    func testAddingLowStockToTheListRemembersIt() async throws {
        let suite = "uk.co.suskins.familyhub.tests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        defaults.set("https://hub.example", forKey: SharedContainer.Key.baseURL)
        defaults.set("token", forKey: SharedContainer.Key.apiToken)
        HubWidgetCache.save(hub([.init(id: "oil", title: "Oil"), .init(id: "tea", title: "Tea")]), for: .lowStock, to: defaults)
        try await HubWidgetSync.addToList(itemID: "oil", defaults: defaults, changed: {}, send: { ShoppingItem(id: "s", name: "Oil") })
        XCTAssertEqual(HubWidgetCache.load(.lowStock, from: defaults)?.listedIDs, ["oil"])
        XCTAssertTrue(HubWidgetSync.ticks(from: defaults).isEmpty)
        try? await HubWidgetSync.addToList(itemID: "tea", defaults: defaults, changed: {}, send: { throw APIError.offline })
        XCTAssertEqual(HubWidgetSync.ticks(from: defaults)["tea"]?.status(at: Date()), .failed)
    }
}
