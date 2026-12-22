import XCTest
import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

private final class GoalURLProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var requests: [String] = []
    static let goal = #"{"id":"goal","title":"Run","notes":"","period":"weekly","measure":"count","repeating":true,"target":3,"startValue":0,"unit":"runs","flower":"tulip","status":"active","archived":false,"createdByUserID":"ben","assigneeIDs":["ben"],"milestones":[],"streak":1,"bestStreak":4,"wins":5,"lastCompletedAt":null,"recent":[{"start":"2026-12-14","state":"completed"},{"start":"2026-12-21","state":"active"}],"openPeriods":[{"id":"period","start":"2026-12-21","lastDay":"2026-12-27","closesAt":"2026-12-30T00:00:00Z","current":true,"target":3,"startValue":0,"progress":1,"fraction":0.333,"state":"active","completedAt":null,"pace":{"status":"on_track","delta":0.1,"remaining":2,"daysLeft":5},"entries":[{"id":"entry","userID":"ben","amount":1,"milestoneID":"","createdAt":"2026-12-21T09:00:00Z"}]}]}"#
    static let preferences = #"{"checkInEnabled":true,"checkInWeekday":1,"checkInTime":"18:00","pushAvailable":true}"#

    override class func canInit(with request: URLRequest) -> Bool { request.url?.host == "goals.example" }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        let path = request.url!.path
        let method = request.httpMethod ?? "GET"
        Self.requests.append("\(method) \(path)")
        let body: String
        switch (method, path) {
        case (_, "/api/goals"): body = "[\(Self.goal)]"
        case (_, "/api/goal-preferences"): body = Self.preferences
        case ("DELETE", "/api/goals/goal"): body = ""
        case (_, "/api/goals/goal/history"): body = "[]"
        default: body = Self.goal
        }
        let response = HTTPURLResponse(url: request.url!, statusCode: body.isEmpty ? 204 : 200, httpVersion: "HTTP/1.1", headerFields: ["Content-Type": "application/json"])!
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
    override func stopLoading() {}
}

final class GoalTests: XCTestCase {
    func testClientUsesTheGoalRoutes() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [GoalURLProtocol.self]
        let session = URLSession(configuration: configuration)
        defer { session.invalidateAndCancel() }
        let provider = StaticTokenProvider(token: "fixture-token")
        let client = APIClient(baseURL: URL(string: "https://goals.example")!, session: session, tokenProvider: provider, retryPolicy: .none)

        let goals = try await client.fetchGoals()
        XCTAssertEqual(goals.first?.openPeriods.first?.pace.status, .onTrack)
        XCTAssertEqual(goals.first?.openPeriods.first?.entries.first?.id, "entry")
        XCTAssertEqual(goals.first?.flower, "tulip")
        let request = await GoalRequest(title: "Run", assigneeIDs: ["ben"], period: .weekly)
        _ = try await client.createGoals(request)
        _ = try await client.updateGoal(id: "goal", request)
        _ = try await client.setGoalPaused(id: "goal", paused: true)
        _ = try await client.setGoalPaused(id: "goal", paused: false)
        _ = try await client.fetchGoalHistory(id: "goal")
        let progress = await GoalProgressRequest(id: "entry", periodID: "period", amount: 1)
        _ = try await client.logGoalProgress(goalID: "goal", progress)
        _ = try await client.undoGoalProgress(goalID: "goal", entryID: "entry")
        try await client.deleteGoal(id: "goal")
        let preferences = try await client.fetchGoalPreferences()
        let saved = try await client.updateGoalPreferences(preferences)
        XCTAssertEqual(saved.checkInTime, "18:00")
        XCTAssertTrue(saved.notifyWhenAssigned)
        XCTAssertEqual(GoalURLProtocol.requests, [
            "GET /api/goals", "POST /api/goals", "PUT /api/goals/goal", "POST /api/goals/goal/pause", "POST /api/goals/goal/resume",
            "GET /api/goals/goal/history", "POST /api/goals/goal/progress", "DELETE /api/goals/goal/progress/entry", "DELETE /api/goals/goal",
            "GET /api/goal-preferences", "PUT /api/goal-preferences",
        ])
    }

    func testLoggedEntriesReadNaturally() async {
        await MainActor.run {
            let tests: [(measure: GoalMeasure, unit: String, amount: Double, text: String)] = [
                (.count, "runs", 1, "+1"), (.count, "", 2, "+2"), (.count, "£", 20, "+£20"), (.value, "kg", 71.5, "71.5 kg"), (.value, "£", 780, "£780"),
            ]
            for test in tests {
                XCTAssertEqual(Goal(id: "goal", title: "Goal", measure: test.measure, unit: test.unit).entryText(test.amount), test.text)
            }
        }
    }

    func testWordingSaysWhatIsNext() async {
        await MainActor.run {
            func period(_ progress: Double, of target: Double, _ status: GoalPaceStatus = .onTrack, delta: Double = 0, days: Int = 3) -> GoalPeriod {
                GoalPeriod(id: "p", start: "2026-12-21", lastDay: "2026-12-27", target: target, progress: progress,
                           pace: GoalPace(status: status, delta: delta, remaining: abs(target - progress), daysLeft: days))
            }
            let run = Goal(id: "run", title: "Run", target: 3, unit: "runs")
            XCTAssertEqual(run.progressText(period(2, of: 3)), "2 of 3 runs")
            XCTAssertEqual(run.paceText(period(2, of: 3)), "1 to go · 3 days left")
            XCTAssertEqual(run.paceText(period(2, of: 3, days: 1)), "1 to go · last day")

            let read = Goal(id: "read", title: "Read", period: .annual, target: 12, unit: "books")
            XCTAssertEqual(read.paceText(period(8, of: 12, .ahead, delta: 2.4, days: 183)), "2 ahead of pace · 183 days left")
            XCTAssertEqual(read.paceText(period(4, of: 12, .behind, delta: -1.6, days: 183)), "2 to catch up · 183 days left")

            let save = Goal(id: "save", title: "Save", measure: .value, target: 5000, startValue: 2000, unit: "£")
            XCTAssertEqual(save.progressText(period(2500, of: 5000)).replacingOccurrences(of: ",", with: ""), "£2500 aiming for £5000")

            let book = Goal(id: "mot", title: "Book the MOT", measure: .done)
            XCTAssertEqual(book.paceText(period(0, of: 1)), "3 days left")
            XCTAssertEqual(book.paceText(period(0, of: 1, days: 1)), "Last day")

            var finished = period(3, of: 3, .complete)
            finished.state = .completed
            XCTAssertEqual(run.paceText(finished), "Goal hit")
            let next = Goal(id: "next", title: "Next", period: .annual, status: .upcoming)
            XCTAssertEqual(next.paceText(GoalPeriod(id: "n", start: "2027-01-01", lastDay: "2027-12-31", current: false, target: 1)), "Starts 1 January")
        }
    }

    func testCheckInStartsWithAnUnfinishedPeriodThatIsClosing() async {
        await MainActor.run {
            var last = GoalPeriod(id: "last", start: "2026-12-21", lastDay: "2026-12-27", current: false, target: 3)
            let current = GoalPeriod(id: "current", start: "2026-12-28", lastDay: "2027-01-03", target: 3)
            var goal = Goal(id: "run", title: "Run", openPeriods: [last, current])
            XCTAssertEqual(goal.checkInPeriod?.id, "last")
            XCTAssertEqual(goal.focusPeriod?.id, "current")
            XCTAssertEqual(goal.periodLabel(last), "Last week")
            last.state = .completed
            goal.openPeriods = [last, current]
            XCTAssertEqual(goal.checkInPeriod?.id, "current")
            goal.status = .upcoming
            XCTAssertNil(goal.checkInPeriod)
        }
    }

    func testRecentResultsIgnoreOpenAndPausedPeriods() async {
        await MainActor.run {
            let states: [GoalPeriodState] = [.completed, .missed, .paused, .completed, .active]
            let goal = Goal(id: "run", title: "Run", repeating: true, streak: 1, recent: states.map { GoalResult(start: "", state: $0) })
            XCTAssertEqual(goal.recentText, "2 of the last 3 weeks")
            XCTAssertNil(goal.streakText)
        }
    }

    func testEditingTextKeepsEveryDecimalPlace() async {
        await MainActor.run {
            for value in [0.125, 0.1, 5000, -72.3456, 1_234_567.891] {
                XCTAssertEqual(GoalNumber.parse(GoalNumber.editingText(value)), value)
            }
        }
    }

    func testPeriodRanges() async {
        await MainActor.run {
            XCTAssertEqual(GoalDates.range(.weekly, start: "2026-12-28", lastDay: "2027-01-03"), "28 Dec – 3 Jan")
            XCTAssertEqual(GoalDates.range(.monthly, start: "2026-12-01", lastDay: "2026-12-31"), "December 2026")
            XCTAssertEqual(GoalDates.range(.annual, start: "2027-01-01", lastDay: "2027-12-31"), "2027")
        }
    }
}
