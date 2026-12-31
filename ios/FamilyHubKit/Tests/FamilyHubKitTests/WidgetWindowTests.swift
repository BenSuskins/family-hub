import XCTest
@testable import FamilyHubKit

final class WidgetWindowTests: XCTestCase {
    /// Friday 8 January 2027, 12:00 UTC.
    private static let noon = Date(timeIntervalSince1970: 1_799_409_600)
    private static let calendar: Calendar = {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = .gmt
        return calendar
    }()

    private func at(_ hour: Int, _ minute: Int = 0) -> Date {
        Self.noon.addingTimeInterval(Double((hour - 12) * 60 + minute) * 60)
    }

    private func hub(_ rows: [HubWidgetData.Row]) -> HubWidgetData {
        HubWidgetData(rows: rows, emptyText: "", capturedAt: Self.noon, validUntil: at(24))
    }

    private func due(in days: Int) -> HubWidgetData { hub([.init(id: "a", title: "A", look: .init(days: days))]) }

    private func importance(_ data: HubWidgetData, _ source: HubWidgetSource, at date: Date) -> WidgetWindow.Importance? {
        data.windows(for: source, calendar: Self.calendar).active(at: date)?.importance
    }

    func testBinsMatterTheEveningBeforeAndThatMorning() {
        XCTAssertNil(importance(due(in: 1), .bins, at: at(15, 59)))
        XCTAssertEqual(importance(due(in: 1), .bins, at: at(16)), .partOfTheDay)
        XCTAssertEqual(importance(due(in: 1), .bins, at: at(23, 59)), .partOfTheDay)
        XCTAssertEqual(importance(due(in: 0), .bins, at: at(8)), .partOfTheDay)
        XCTAssertNil(importance(due(in: 0), .bins, at: at(9)))
        XCTAssertNil(importance(due(in: 2), .bins, at: at(20)))
    }

    func testLeavingOutranksEverything() {
        let data = hub([.init(id: "trip", title: "Leave 14:00", urgentAfter: at(14), hideAfter: at(14, 30))])
        XCTAssertNil(importance(data, .leaveBy, at: at(12, 59)))
        XCTAssertEqual(importance(data, .leaveBy, at: at(13)), .soon)
        XCTAssertEqual(importance(data, .leaveBy, at: at(14)), .leaveNow)
        XCTAssertNil(importance(data, .leaveBy, at: at(14, 30)))
    }

    func testListsAndDistantJobsNeverComeForward() {
        for source in [HubWidgetSource.shopping, .lowStock] { XCTAssertTrue(due(in: 0).windows(for: source).isEmpty) }
        XCTAssertNil(importance(due(in: 8), .upkeep, at: at(12)))
        XCTAssertEqual(importance(due(in: -3), .upkeep, at: at(12)), .worthALook)
        XCTAssertNil(importance(due(in: 2), .bills, at: at(12)))
        XCTAssertEqual(importance(due(in: 1), .bills, at: at(12)), .worthALook)
        XCTAssertNil(importance(hub([]), .tomorrow, at: at(21)))
        XCTAssertEqual(importance(due(in: 1), .tomorrow, at: at(21)), .partOfTheDay)
    }

    func testTheCountdownRedrawsEachMinuteOfTheLastHour() {
        let data = hub([.init(id: "trip", title: "Leave 14:00", urgentAfter: at(14), hideAfter: at(14, 30))])
        let redraws = data.redraws(for: .leaveBy, after: at(12), calendar: Self.calendar)
        XCTAssertEqual(redraws.first, at(13))
        XCTAssertEqual(redraws.last, at(14, 30))
        XCTAssertEqual(redraws.count, 62)
        XCTAssertEqual(WidgetCountdown.minutes(to: at(14), at: at(13)), 60)
        XCTAssertEqual(WidgetCountdown.minutes(to: at(14), at: at(13, 59)), 1)
        XCTAssertNil(WidgetCountdown.minutes(to: at(14), at: at(14)))
        XCTAssertNil(WidgetCountdown.minutes(to: at(14), at: at(12, 59)))
    }

    private func today(overdue: Int = 0, dinner: Bool = true, eventAt start: Date? = nil) -> TodayWidgetData {
        let events = start.map { [TodayWidgetData.Item(id: "e", kind: .event, title: "Swim", eventStart: $0, eventEnd: $0.addingTimeInterval(3600), isAllDay: false)] } ?? []
        return TodayWidgetData(items: events, eventItems: events, totalItemCount: events.count + overdue, overdueCount: overdue, dueTodayCount: 0, eventCount: events.count,
                               meals: dinner ? [.init(slot: .dinner, name: "Curry", recipeID: "r")] : [], capturedAt: Self.noon, validUntil: at(24))
    }

    private func importance(_ data: TodayWidgetData, _ kind: String, at date: Date) -> WidgetWindow.Importance? {
        data.windows(for: kind, on: date, calendar: Self.calendar).active(at: date)?.importance
    }

    func testTheDayBringsItsWidgetsForward() {
        XCTAssertEqual(importance(today(), WidgetKind.today, at: at(7)), .partOfTheDay)
        XCTAssertNil(importance(today(), WidgetKind.today, at: at(12)))
        XCTAssertEqual(importance(today(), WidgetKind.tonight, at: at(17)), .partOfTheDay)
        XCTAssertNil(importance(today(dinner: false), WidgetKind.tonight, at: at(17)))
        XCTAssertEqual(importance(today(eventAt: at(15)), WidgetKind.upNext, at: at(14, 30)), .soon)
        XCTAssertNil(importance(today(eventAt: at(15)), WidgetKind.upNext, at: at(13)))
        XCTAssertNil(importance(today(), WidgetKind.chores, at: at(12)))
        XCTAssertEqual(importance(today(overdue: 1), WidgetKind.chores, at: at(12)), .worthALook)
    }

    func testGoalsMatterInTheirLastTwoDays() {
        let goal = GoalsWidgetData.Item(id: "g", periodID: "p", title: "Run", progress: "", fraction: 0, action: .open, periodEnd: at(12 + 72))
        let windows = GoalsWidgetData(items: [goal], capturedAt: Self.noon).windows
        XCTAssertNil(windows.active(at: Self.noon))
        XCTAssertEqual(windows.active(at: at(12 + 24))?.importance, .worthALook)
    }

    // MARK: - Yesterday's plan

    func testThePlanEndsAtMidnight() {
        XCTAssertTrue(today().isCurrent(at: at(23, 59)))
        XCTAssertFalse(today().isCurrent(at: at(24)))
        XCTAssertFalse(today().markedStale().isCurrent(at: at(24)))
        let late = TodayWidgetData(items: [], totalItemCount: 0, overdueCount: 0, dueTodayCount: 0, eventCount: 0, meals: [], capturedAt: at(24).addingTimeInterval(-30), validUntil: at(24))
        XCTAssertTrue(TodayWidgetCache.isFresh(late, now: at(24).addingTimeInterval(-1)))
        XCTAssertFalse(TodayWidgetCache.isFresh(late, now: at(24).addingTimeInterval(1)))
        XCTAssertTrue(today().redraws(for: WidgetKind.today, after: Self.noon, before: at(24), calendar: Self.calendar).allSatisfy { $0 < at(24) })
    }

    // MARK: - Photos

    @MainActor
    func testADinnerPhotoOutlivesTheServer() async throws {
        let suite = "uk.co.suskins.familyhub.tests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defaults.set("https://hub.example", forKey: SharedContainer.Key.baseURL)
        defaults.set("token", forKey: SharedContainer.Key.apiToken)
        let folder = FileManager.default.temporaryDirectory.appending(path: suite)
        defer { RecipePhotoCache.clear(in: folder); defaults.removePersistentDomain(forName: suite) }
        func load(_ id: String = "a/b", now: Date = Date(), _ fetch: @escaping @MainActor () async throws -> Data) async -> Data? {
            await RecipePhotoCache.load(recipeID: id, in: folder, defaults: defaults, now: now, fetch: fetch, prepare: { $0 })
        }
        let photo = Data("photo".utf8)
        let first = await load { photo }
        XCTAssertEqual(first, photo)
        let again = await load { XCTFail("A new photo needs no request"); return Data() }
        XCTAssertEqual(again, photo)
        let tomorrow = Date().addingTimeInterval(25 * 60 * 60)
        let offline = await load(now: tomorrow) { throw APIError.offline }
        XCTAssertEqual(offline, photo)
        let removed = await load(now: tomorrow) { throw APIError.notFound }
        XCTAssertNil(removed)
        let signedOut = await load("other") { defaults.removeObject(forKey: SharedContainer.Key.apiToken); return photo }
        XCTAssertNil(signedOut)
        XCTAssertFalse(FileManager.default.fileExists(atPath: folder.appending(path: "b3RoZXI=.jpg").path))
    }
}
