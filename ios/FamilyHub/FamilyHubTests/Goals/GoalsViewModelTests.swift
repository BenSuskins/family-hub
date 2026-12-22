import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class GoalsViewModelTests: XCTestCase {
    private func goal(_ id: String = "run", progress: Double = 0, state: GoalPeriodState = .active, streak: Int = 0, owner: String = "me", entries: [GoalEntry] = []) -> Goal {
        let period = GoalPeriod(id: "\(id)-period", start: "2026-12-21", lastDay: "2026-12-27", target: 3, progress: progress, state: state, entries: entries)
        return Goal(id: id, title: id, repeating: true, target: 3, assigneeIDs: [owner], streak: streak, wins: state == .completed ? 1 : 0, openPeriods: [period])
    }

    private func loaded(_ goals: [Goal]) async throws -> (GoalsViewModel, FakeAPIClient) {
        let client = FakeAPIClient()
        client.goalsResult = .success(goals)
        let model = GoalsViewModel(apiClient: client)
        await model.load()
        guard case .loaded = model.state else { throw APIError.notFound }
        return (model, client)
    }

    func testFailedProgressKeepsItsIdentifierForTheRetry() async throws {
        let (model, client) = try await loaded([goal()])
        client.goalChangeResult = .failure(APIError.timedOut)
        let failed = await model.log(goal(), period: goal().openPeriods[0], amount: 1)
        XCTAssertFalse(failed)
        XCTAssertNotNil(model.actionError)
        client.goalChangeResult = .success(goal(progress: 1))
        let saved = await model.log(goal(), period: goal().openPeriods[0], amount: 1)
        XCTAssertTrue(saved)
        XCTAssertEqual(client.goalProgressRequests[0].id, client.goalProgressRequests[1].id)
        XCTAssertEqual(model.goal(id: "run")?.openPeriods[0].progress, 1)

        await model.log(goal(), period: goal().openPeriods[0], amount: 1)
        XCTAssertNotEqual(client.goalProgressRequests[1].id, client.goalProgressRequests[2].id)
    }

    func testOnlyCompletingAPeriodCelebrates() async throws {
        let (model, client) = try await loaded([goal()])
        client.goalChangeResult = .success(goal(progress: 1))
        await model.log(goal(), period: goal().openPeriods[0], amount: 1)
        XCTAssertNil(model.celebration)

        client.goalChangeResult = .success(goal(progress: 3, state: .completed, streak: 10))
        await model.log(goal(progress: 1), period: goal(progress: 1).openPeriods[0], amount: 2)
        XCTAssertEqual(model.celebration?.detail, "10 weeks in a row. That’s a habit.")

        model.celebration = nil
        let complete = goal(progress: 3, state: .completed, streak: 10)
        await model.log(complete, period: complete.openPeriods[0], amount: 1)
        XCTAssertNil(model.celebration)
    }

    func testCelebrationShowsTheChosenFlower() async throws {
        let (model, client) = try await loaded([goal()])
        for flower in ["tulip", "lupin"] {
            var won = goal(progress: 3, state: .completed)
            won.flower = flower
            client.goalChangeResult = .success(won)
            await model.log(goal(), period: goal().openPeriods[0], amount: 3)
            XCTAssertEqual(model.celebration?.variety.rawValue, flower)
        }
    }

    func testDeletedGoalsKeepTheirWins() async throws {
        let won = goal(progress: 3, state: .completed)
        let (model, client) = try await loaded([won])
        client.goalChangeResult = .success(won)
        let deleted = await model.delete(won)
        XCTAssertTrue(deleted)
        XCTAssertTrue(model.openGoals(.everyone).isEmpty)
        XCTAssertEqual(model.wins(.everyone).map(\.id), ["run"])
    }

    func testRefreshFailureKeepsLoadedGoals() async throws {
        let (model, client) = try await loaded([goal()])
        client.goalsResult = .failure(APIError.offline)
        await model.load()
        XCTAssertEqual(model.goals.count, 1)
        XCTAssertEqual(model.refreshError, .offline)
    }

    func testCheckInRecapSeparatesHitMovedAndNext() throws {
        let start = try XCTUnwrap(GoalCheckInStep(goal()))
        XCTAssertTrue(start.needsUpdate)
        XCTAssertEqual(start.outcome(goal()), .next)
        XCTAssertEqual(start.outcome(goal(progress: 1, entries: [GoalEntry(id: "new", userID: "me", amount: 1)])), .moved)
        XCTAssertEqual(start.outcome(goal(progress: 3, state: .completed)), .hit)
    }
}
