import XCTest
@testable import FamilyHubKit

@MainActor
final class DashboardBinCollectionTests: XCTestCase {
    func testPartialSnapshotUsesHomeMidnightAndSurvivesRoundTrip() async throws {
        let data = Data(#"{"household_date":"2024-04-01","timezone":"Europe/London","unavailable":["bins"],"chores_due_today":0,"chores_overdue":0,"chores_due_today_list":[],"chores_overdue_list":[],"meals_this_week":0,"today_meals":[]}"#.utf8)
        let stats = try JSONDecoder().decode(DashboardStats.self, from: data)
        let copy = try JSONDecoder().decode(DashboardStats.self, from: JSONEncoder().encode(stats))
        XCTAssertEqual(copy.unavailable, ["bins"])
        XCTAssertEqual(CalendarSchedule().dayKey(copy.calendarDay), "2024-04-01")
        let midnight = try XCTUnwrap(APIDate.iso.date(from: "2024-03-31T23:00:00Z"))
        XCTAssertTrue(copy.isCurrentDay(at: midnight))
        XCTAssertEqual(copy.householdHour(at: midnight), 0)
        XCTAssertFalse(copy.isCurrentDay(at: midnight.addingTimeInterval(-1)))
    }

    func testSharedSnapshotRoundTripsTheAgendaAndTravel() async throws {
        let data = Data(#"""
        {
          "chores_due_today":0,"chores_overdue":0,"chores_due_today_list":[],"chores_overdue_list":[],
          "meals_this_week":0,"today_meals":[],"household_date":"2026-10-27","timezone":"Europe/London",
          "events":[{"ID":"e","Title":"Swimming","Description":"","Location":"Pool","StartTime":"2026-10-27T16:00:00Z","AllDay":false,"Color":"blue"}],
          "tomorrow_events":[{"ID":"t","Title":"School","Description":"","Location":"","StartTime":"2026-10-28T09:00:00Z","AllDay":false,"Color":"green"}],
          "departures":{"status":"ok","items":[{"eventID":"e","title":"Swimming","destination":"Pool","startTime":"2026-10-27T16:00:00Z","leaveAt":"2026-10-27T15:30:00Z","drivingSeconds":1200,"fetchedAt":"2026-10-27T15:00:00Z"}]},
          "weather":{"status":"ok","fetchedAt":"2026-10-27T15:00:00Z","current":{"time":"2026-10-27T15:00:00Z","temperature":12,"code":3,"rainProbability":20,"windSpeed":5},"high":14,"low":10,"hours":[],"advice":[]}
        }
        """#.utf8)
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        let stats = try decoder.decode(DashboardStats.self, from: data)
        let cached = try JSONDecoder().decode(DashboardStats.self, from: JSONEncoder().encode(stats))
        XCTAssertEqual(cached.events.first?.title, "Swimming")
        XCTAssertEqual(cached.tomorrowEvents.first?.title, "School")
        XCTAssertEqual(cached.weather?.current.temperature, 12)
        XCTAssertEqual(cached.departures?.items.first?.eventID, cached.events.first?.id)
        XCTAssertTrue(cached.canPublishWidget)
    }

    func testDashboardDecodesTomorrowCollections() async throws {
        let data = Data(#"{"chores_due_today":0,"chores_overdue":0,"chores_due_today_list":[],"chores_overdue_list":[],"meals_this_week":0,"today_meals":[],"bin_collections_tomorrow":[{"date":"2026-10-28","type":"food_caddy","name":"Food caddy"}]}"#.utf8)

        let stats = try JSONDecoder().decode(DashboardStats.self, from: data)

        XCTAssertEqual(stats.binCollectionsTomorrow, [BinCollection(date: "2026-10-28", type: "food_caddy", name: "Food caddy")])
        XCTAssertEqual(stats.binCollectionsTomorrow.first?.imageName, "BinFoodCaddy")
    }

    func testDashboardDefaultsMissingCollectionsToEmpty() async throws {
        let data = Data(#"{"chores_due_today":0,"chores_overdue":0,"chores_due_today_list":[],"chores_overdue_list":[],"meals_this_week":0,"today_meals":[]}"#.utf8)

        let stats = try JSONDecoder().decode(DashboardStats.self, from: data)

        XCTAssertTrue(stats.binCollectionsTomorrow.isEmpty)
    }
}
