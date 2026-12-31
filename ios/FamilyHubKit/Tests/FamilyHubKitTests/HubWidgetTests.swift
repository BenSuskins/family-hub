import XCTest
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

final class HubWidgetTests: XCTestCase {
    /// Friday 8 January 2027, 12:00 UTC.
    private static let friday = Date(timeIntervalSince1970: 1_799_409_600)

    private func withDefaults(_ test: @MainActor (UserDefaults) async throws -> Void) async throws {
        let suite = "uk.co.suskins.familyhub.tests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defaults.set("https://hub.example", forKey: SharedContainer.Key.baseURL)
        defaults.set("token", forKey: SharedContainer.Key.apiToken)
        try await test(defaults)
        defaults.removePersistentDomain(forName: suite)
    }

    @MainActor
    private func stats(bins: [BinCollection] = [], next: [BinCollection]? = nil, tomorrow: [CalendarEvent] = []) -> DashboardStats {
        DashboardStats(choresDueToday: 0, choresOverdue: 0, choresDueTodayList: [], choresOverdueList: [], mealsThisWeek: 0, todayMeals: [],
                       binCollectionsTomorrow: bins, nextBinCollections: next, tomorrowEvents: tomorrow, householdDate: "2027-01-08", timezone: "Europe/London")
    }

    @MainActor
    private func departures(_ items: String, status: String = "ok") throws -> HouseholdDepartures {
        try JSONDecoder().decode(HouseholdDepartures.self, from: Data(#"{"status":"\#(status)","items":[\#(items)]}"#.utf8))
    }

    @MainActor
    func testBinsNameTheNextDay() async {
        let food = BinCollection(date: "2027-01-09", type: "food_caddy", name: "Food caddy")
        let garden = BinCollection(date: "2027-01-13", type: "garden", name: "Garden")
        let soon = HubWidgetData.bins(stats(bins: [food]), now: Self.friday)
        XCTAssertEqual(soon.rows.map(\.detail), ["Tomorrow"])
        XCTAssertTrue(soon.rows[0].isUrgent)
        XCTAssertEqual(soon.rows[0].hides, .nothing)
        XCTAssertEqual(soon.rows[0].look, .init(imageName: food.imageName, days: 1))
        XCTAssertEqual(soon.validUntil, Self.friday.addingTimeInterval(12 * 60 * 60))
        let later = HubWidgetData.bins(stats(next: [garden]), now: Self.friday)
        XCTAssertEqual(later.rows.map(\.detail), ["Wednesday"])
        XCTAssertFalse(later.rows[0].isUrgent)
        XCTAssertEqual([food, garden, food].names, "Food caddy, Garden and Food caddy")
    }

    @MainActor
    func testUpkeepShowsThisMonthOnly() async {
        let jobs = ["2027-01-05", "2027-01-20", "2027-06-01"].map { UpkeepJob(id: $0, UpkeepJobRequest(name: "Job", dueDate: $0)) }
        let data = HubWidgetData.upkeep(UpkeepBook(jobs: jobs), now: Self.friday)
        XCTAssertEqual(data.rows.map(\.detail), ["3 days overdue", "Due in 12 days"])
        XCTAssertEqual(data.rows.map(\.isUrgent), [true, false])
    }

    @MainActor
    func testLeaveByHidesNamesAndPastTrips() async throws {
        let trip = #"{"eventID":"dentist","title":"Dentist","destination":"","startTime":"2027-01-08T14:00:00Z","leaveAt":"2027-01-08T13:30:00Z","drivingSeconds":1200,"fetchedAt":""}"#
        let data = HubWidgetData.leaveBy(try departures(trip), now: Self.friday)
        XCTAssertEqual(data.rows.first?.detail, "Dentist")
        XCTAssertEqual(data.rows.first?.hides, .detail)
        let leaveAt = Self.friday.addingTimeInterval(90 * 60), start = Self.friday.addingTimeInterval(120 * 60)
        XCTAssertEqual(data.changes(after: Self.friday), [leaveAt, start])
        XCTAssertFalse(data.rows[0].isUrgent(at: Self.friday))
        XCTAssertTrue(data.rows[0].isUrgent(at: leaveAt))
        XCTAssertTrue(data.rows(at: start).isEmpty)
        XCTAssertEqual(data.hiddenCount(at: start, shown: 0), 0)
        XCTAssertEqual(HubWidgetData.leaveBy(try departures("", status: "setup_required"), now: Self.friday).emptyText, "Set your home address in Settings")
    }

    @MainActor
    func testTrainsLeaveTheListAsTheyDepart() async throws {
        var preferences = CommutePreferences(homeStationCode: "AAA", workStationCode: "BBB")
        XCTAssertEqual(HubWidgetData.trains(nil, preferences: preferences, now: Self.friday).emptyText, "Set up trains in Settings")
        preferences.toHome.enabled = true
        let waiting = HubWidgetData.trains(nil, preferences: preferences, now: Self.friday)
        XCTAssertEqual(waiting.emptyText, "Trains show at commuting times")
        XCTAssertEqual(waiting.validUntil, Self.friday.addingTimeInterval(4 * 60 * 60))

        let trains = [CommuteTrain(serviceID: "gone", status: "on_time", scheduledDeparture: "11:59"),
                      CommuteTrain(serviceID: "late", platform: "2", status: "delayed", scheduledDeparture: "12:05", expectedDeparture: "12:10"),
                      CommuteTrain(serviceID: "off", status: "cancelled", scheduledDeparture: "12:20")]
        let board = CommuteBoard(origin: .init(code: "BBB"), destination: .init(code: "AAA"), generatedAt: "", fetchedAt: "", trains: trains)
        let data = HubWidgetData.trains(board, preferences: preferences, now: Self.friday)
        XCTAssertEqual(data.headline, "BBB to AAA")
        XCTAssertEqual(data.rows.map(\.title), ["12:10", "12:20"])
        XCTAssertEqual(data.rows.map(\.detail), ["Delayed, platform 2", "Cancelled"])
        XCTAssertEqual(data.rows(at: Self.friday.addingTimeInterval(11 * 60)).map(\.id), ["off"])
    }

    @MainActor
    func testTrainsAfterMidnightAreNotInThePast() async {
        var preferences = CommutePreferences(homeStationCode: "AAA", workStationCode: "BBB")
        preferences.toHome = CommuteSchedule(enabled: true, start: "22:00", end: "01:00")
        let late = Self.friday.addingTimeInterval(11.5 * 60 * 60)
        let board = CommuteBoard(origin: .init(code: "BBB"), destination: .init(code: "AAA"), generatedAt: "", fetchedAt: "",
                                 trains: [CommuteTrain(serviceID: "night", status: "on_time", scheduledDeparture: "00:15")])
        XCTAssertEqual(HubWidgetData.trains(board, preferences: preferences, now: late).rows.first?.hideAfter, late.addingTimeInterval(45 * 60))
    }

    @MainActor
    func testTomorrowKeepsDinnerAndBinsInView() async {
        let events = ["a", "b", "c"].enumerated().map { index, id in
            CalendarEvent(id: id, title: id, description: "", location: "", startTime: Self.friday.addingTimeInterval(Double(22 + index) * 3600), endTime: nil, allDay: false, color: "")
        }
        let data = HubWidgetData.tomorrow(stats(bins: [BinCollection(date: "2027-01-09", type: "garden", name: "Garden")], tomorrow: events), dinner: "Curry", now: Self.friday)
        XCTAssertEqual(data.rows.map(\.title), ["a", "Curry", "Garden", "b", "c"])
        XCTAssertEqual(data.rows.map(\.hides), [.title, .nothing, .nothing, .title, .title])
        XCTAssertEqual(data.hiddenCount(at: Self.friday, shown: 3), 2)
    }

    @MainActor
    func testBillsNeverIncludePay() async throws {
        let bills = [Bill(id: "rent", BillRequest(name: "Rent", category: .housing, amountPence: 60_000, period: .monthly, due: 5)),
                     Bill(id: "water", BillRequest(name: "Water", category: .energy, amountPence: 3_000, period: .monthly, due: 20)),
                     Bill(id: "mot", BillRequest(name: "MOT", category: .transport, amountPence: 12_000, period: .yearly, due: 3))]
        let book = BillBook(bills: bills, people: [BillPerson(userID: "me", payPence: 98_765_43, period: .monthly)])
        let data = HubWidgetData.bills(book, now: Self.friday)
        XCTAssertEqual(data.headline, "£640")
        XCTAssertEqual(data.parts, [60_000, 3_000, 1_000])
        XCTAssertEqual(data.rows.map(\.look?.days), [12, 28])
        XCTAssertEqual(data.rows.map(\.detail), ["£30 on 20 Jan", "£600 on 5 Feb"])
        XCTAssertTrue(data.headlineIsPrivate && data.rows.allSatisfy { $0.hides == .everything })
        XCTAssertFalse(String(decoding: try JSONEncoder().encode(data), as: UTF8.self).contains("98"))
    }

    @MainActor
    func testABillOnThe31stGoesOutInAShortMonth() async throws {
        let bill = Bill(id: "b", BillRequest(name: "B", category: .other, amountPence: 1, period: .monthly, due: 31))
        let february = try XCTUnwrap(APIDate.day.date(from: "2027-02-10"))
        XCTAssertEqual(bill.nextMonthlyDate(from: february).map(APIDate.dayString), "2027-02-28")
    }

    @MainActor
    func testStockAndShoppingRows() async {
        let items = [InventoryItem(id: "tea", areaID: "a", name: "Tea", quantity: 1, unit: "box", lowAt: 1),
                     InventoryItem(id: "rice", areaID: "a", name: "Rice", quantity: 9, unit: "", lowAt: 1)]
        XCTAssertEqual(HubWidgetData.lowStock([InventoryArea(id: "a", name: "Pantry", icon: "", tint: "", items: items)]).rows.map(\.detail), ["1 box left"])
        let shopping = HubWidgetData.shopping([ShoppingItem(id: "milk", name: "Milk", version: 4), ShoppingItem(id: "jam", name: "Jam", purchased: true)])
        XCTAssertEqual(shopping.rows.map(\.version), [4])
        XCTAssertEqual(shopping.removing(rowID: "milk").total, 0)
        XCTAssertEqual(shopping.removing(rowID: "gone").total, 1)
    }

    func testCacheGoesStaleAndClears() async throws {
        try await withDefaults { defaults in
            let data = HubWidgetData.shopping([], now: Self.friday)
            HubWidgetCache.save(data, for: .shopping, to: defaults)
            XCTAssertTrue(HubWidgetCache.isFresh(data, for: .shopping, now: Self.friday, in: defaults))
            XCTAssertFalse(HubWidgetCache.isFresh(data, for: .shopping, now: Self.friday.addingTimeInterval(16 * 60), in: defaults))
            HubWidgetCache.invalidate(.shopping, in: defaults)
            XCTAssertFalse(HubWidgetCache.isFresh(data, for: .shopping, now: Self.friday, in: defaults))
            XCTAssertEqual(HubWidgetCache.load(.shopping, from: defaults), data)
            XCTAssertTrue(HubWidgetCache.save(CommutePreferences(), to: defaults))
            XCTAssertFalse(HubWidgetCache.save(CommutePreferences(), to: defaults))
            HubWidgetCache.clear(from: defaults)
            XCTAssertNil(HubWidgetCache.load(.shopping, from: defaults))
            XCTAssertNil(HubWidgetCache.commutePreferences(from: defaults))
        }
    }

    func testSigningOutDuringALoadSavesNothing() async throws {
        try await withDefaults { defaults in
            let data = await HubWidgetSync.refresh(.bills, defaults: defaults) {
                defaults.removeObject(forKey: SharedContainer.Key.apiToken)
                return .bills(BillBook())
            }
            XCTAssertNil(data)
            XCTAssertNil(HubWidgetCache.load(.bills, from: defaults))
        }
    }

    func testBuyingRemovesTheItemOnceSaved() async throws {
        try await withDefaults { defaults in
            HubWidgetCache.save(.shopping([ShoppingItem(id: "milk", name: "Milk", version: 4)]), for: .shopping, to: defaults)
            var sent: [Int] = []
            try await HubWidgetSync.buy(itemID: "milk", version: 4, defaults: defaults, changed: {}, send: { change in
                sent.append(change.version)
                XCTAssertEqual(HubWidgetSync.ticks(from: defaults)["milk"]?.status(at: Date()), .saving)
                // A second tap while saving does nothing.
                try await HubWidgetSync.buy(itemID: "milk", version: 4, defaults: defaults, changed: {}, send: { _ in throw APIError.offline })
                return ShoppingItem(id: "milk", name: "Milk", purchased: true, version: 5)
            })
            XCTAssertEqual(sent, [4])
            XCTAssertEqual(HubWidgetCache.load(.shopping, from: defaults)?.rows, [])
            XCTAssertTrue(HubWidgetSync.ticks(from: defaults).isEmpty)
        }
    }

    func testAFailedTickStaysOnTheListAndAsksAgain() async throws {
        try await withDefaults { defaults in
            let data = HubWidgetData.shopping([ShoppingItem(id: "milk", name: "Milk")])
            HubWidgetCache.save(data, for: .shopping, to: defaults)
            do {
                try await HubWidgetSync.buy(itemID: "milk", version: 0, defaults: defaults, changed: {}, send: { _ in throw APIError.offline })
                XCTFail("Expected the failure to reach the caller")
            } catch {}
            XCTAssertEqual(HubWidgetSync.ticks(from: defaults)["milk"]?.status(at: Date()), .failed)
            XCTAssertEqual(HubWidgetCache.load(.shopping, from: defaults)?.rows.count, 1)
            XCTAssertFalse(HubWidgetCache.isFresh(data, for: .shopping, in: defaults))
        }
    }

    @MainActor
    func testCookLinksOnlyUseWebAddresses() async {
        let link = CookLink(path: "/cook/abc.def", expiresAt: "")
        XCTAssertEqual(link.url(server: "https://hub.example/")?.absoluteString, "https://hub.example/cook/abc.def")
        XCTAssertNil(link.url(server: "demo"))
        XCTAssertNil(link.url(server: nil))
    }
}

/// Answers Siri's requests from a small household.
final class SiriQuestionTests: XCTestCase {
    private final class Household: StubURLProtocol, @unchecked Sendable {
        nonisolated(unsafe) static var routes: [String: String] = [:]
        nonisolated(unsafe) static var sent: [String: Data] = [:]
        nonisolated(unsafe) static var failing: Set<String> = []

        override class func respond(to request: URLRequest) throws -> Response {
            let path = request.url?.path ?? ""
            if request.httpMethod == "POST" { sent[path] = request.sentBody }
            if failing.contains(path) { return (503, Data(), [:]) }
            return routes[path].map { (200, Data($0.utf8), [:]) } ?? (404, Data(), [:])
        }
    }

    private static let friday = Date(timeIntervalSince1970: 1_799_409_600)

    @MainActor
    private func service(_ routes: [String: String], failing: Set<String> = []) -> SiriActionService {
        Household.routes = routes.merging(["/api/home-info": #"{"timezone":"Europe/London","arrivalMarginMinutes":10}"#,
                                           "/api/me": #"{"ID":"me","Name":"Me","Email":"","Role":"member","AvatarURL":""}"#]) { own, _ in own }
        Household.sent = [:]
        Household.failing = failing
        return SiriActionService(client: Household.makeClient(host: "siri.example"), now: { Self.friday })
    }

    private let dashboard = #"""
    {"household_date":"2027-01-08","timezone":"Europe/London","chores_due_today":1,"chores_overdue":1,"chores_due_today_list":[],"chores_overdue_list":[],
     "meals_this_week":1,"today_meals":[{"Date":"2027-01-08","MealType":"dinner","Name":"Curry","Notes":"","RecipeID":null}],"tomorrow_events":[],
     "events":[{"ID":"a","Title":"Secret party","StartTime":"2027-01-08T18:00:00Z","AllDay":false,"Color":"","Location":"","Description":""}],
     "bin_collections_tomorrow":[{"date":"2027-01-09","type":"garden","name":"Garden"}],
     "next_bin_collections":[{"date":"2027-01-09","type":"garden","name":"Garden"}]}
    """#

    @MainActor
    func testTodayDoesNotSayEventNames() async throws {
        let answer = try await service(["/api/dashboard": dashboard]).answer(.today)
        XCTAssertEqual(answer.lines, ["1 event today", "The next one starts at 18:00", "2 chores to do", "Dinner is Curry", "Bins go out tonight: Garden"])
        XCTAssertFalse(answer.spoken.contains("Secret"))
    }

    @MainActor
    func testBinsAndLeaving() async throws {
        let trip = #"{"status":"ok","items":[{"eventID":"d","title":"Dentist","destination":"","startTime":"2027-01-08T14:00:00Z","leaveAt":"2027-01-08T13:30:00Z","drivingSeconds":1,"fetchedAt":""}]}"#
        let siri = service(["/api/dashboard": dashboard, "/api/departures": trip])
        let bins = try await siri.answer(.bins), leave = try await siri.answer(.leave)
        XCTAssertEqual(bins.spoken, "Garden. They are collected tomorrow.")
        XCTAssertEqual(leave.spoken, "Leave at 13:30 for your event at 14:00.")
    }

    @MainActor
    func testUpkeepIsMarkedDoneOnceADay() async throws {
        let job = #"{"id":"boiler","name":"Boiler service","dueDate":"2027-01-10","repeatMonths":12,"costPence":9000,"contact":""}"#
        let reminders = #""reminders":{"enabled":true,"leadDays":14,"pushAvailable":false}"#
        let path = "/api/upkeep/jobs/boiler/complete"
        let siri = service(["/api/upkeep": #"{"jobs":[\#(job)],"history":[],\#(reminders)}"#, path: "{}"])
        _ = try await siri.completeUpkeep(id: "boiler")
        let sent = try JSONSerialization.jsonObject(with: XCTUnwrap(Household.sent[path])) as? [String: Any]
        XCTAssertEqual(sent?["doneOn"] as? String, "2027-01-08")
        XCTAssertEqual(sent?["costPence"] as? Int, 9000)

        let again = service(["/api/upkeep": #"{"jobs":[\#(job)],"history":[{"id":"x","jobID":"boiler","name":"Boiler service","doneOn":"2027-01-08","costPence":0}],\#(reminders)}"#])
        do {
            _ = try await again.completeUpkeep(id: "boiler")
            XCTFail("Expected the second completion to be refused")
        } catch { XCTAssertEqual(error.localizedDescription, "Boiler service is already marked done today.") }
        XCTAssertNil(Household.sent[path])
    }

    @MainActor
    func testCookLinkIsMadeOnTheServer() async throws {
        let siri = service(["/api/recipes/curry/cook-link": #"{"path":"/cook/abc","expiresAt":"2027-01-09T00:00:00Z"}"#])
        let link = try await siri.client.createCookLink(recipeID: "curry")
        XCTAssertEqual(link.path, "/cook/abc")
        XCTAssertNotNil(Household.sent["/api/recipes/curry/cook-link"])
    }

    @MainActor
    func testLoggingAGoal() async throws {
        let period = GoalPeriod(id: "p", start: "2027-01-04", lastDay: "2027-01-10", closesAt: "2027-01-13T00:00:00Z", target: 3, progress: 1)
        let run = Goal(id: "run", title: "Run", period: .weekly, measure: .count, target: 3, unit: "runs", assigneeIDs: ["me"], openPeriods: [period])
        let weight = Goal(id: "weight", title: "Weight", period: .weekly, measure: .value, target: 3, unit: "kg", assigneeIDs: ["me"], openPeriods: [period])
        let goals = String(decoding: try JSONEncoder().encode([run, weight]), as: UTF8.self)
        let path = "/api/goals/run/progress"
        let siri = service(["/api/goals": goals, path: String(decoding: try JSONEncoder().encode(run), as: UTF8.self)])
        let loggable = try await siri.loggableGoals()
        XCTAssertEqual(loggable.map(\.id), ["run"])
        _ = try await siri.logGoal(id: "run")
        let sent = try JSONSerialization.jsonObject(with: XCTUnwrap(Household.sent[path])) as? [String: Any]
        XCTAssertEqual(sent?["amount"] as? Double, 1)
        XCTAssertEqual(sent?["periodID"] as? String, "p")

        let offline = service(["/api/goals": goals], failing: [path])
        do {
            _ = try await offline.logGoal(id: "run")
            XCTFail("Expected an unconfirmed save")
        } catch SiriActionError.uncertain {}
    }
}
