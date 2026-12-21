import XCTest
@testable import FamilyHubKit

final class GoalsWidgetTests: XCTestCase {
    private static let sunday = Date(timeIntervalSince1970: 1_798_372_800) // 27 December 2026, 12:00 UTC

    @MainActor
    private func goal(_ id: String, _ cadence: GoalCadence = .weekly, measure: GoalMeasure = .count, owner: String = "me",
                      progress: Double = 1, state: GoalPeriodState = .active, entries: [GoalEntry] = []) -> Goal {
        let closesAt = cadence == .weekly ? "2026-12-30T00:00:00Z" : "2027-01-03T00:00:00Z"
        let period = GoalPeriod(id: "\(id)-period", start: "2026-12-21", lastDay: "2026-12-27", closesAt: closesAt, target: 3, progress: progress,
                                fraction: progress / 3, state: state, entries: entries)
        return Goal(id: id, title: id, period: cadence, measure: measure, target: 3, unit: "runs", assigneeIDs: [owner], openPeriods: [period])
    }

    private func withDefaults(_ test: (UserDefaults) throws -> Void) throws {
        let suite = "uk.co.suskins.familyhub.tests.\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        try test(defaults)
    }

    func testSnapshotHoldsMyUnfinishedGoalsShortestPeriodFirst() async {
        await MainActor.run {
            let data = GoalsWidgetData.from(goals: [goal("read", .annual), goal("steps", .monthly, measure: .milestones), goal("other", owner: "sam"),
                                                    goal("won", state: .completed), goal("mot", measure: .done), goal("run")], userID: "me", capturedAt: Self.sunday)
            XCTAssertEqual(data.items.map(\.id), ["mot", "run", "steps", "read"])
            XCTAssertEqual(data.items.map(\.action), [.markDone, .addOne, .open, .addOne])
            XCTAssertEqual(data.items[1].progress, "1 of 3 runs")
            XCTAssertTrue(data.hasGoals)
            XCTAssertFalse(GoalsWidgetData.from(goals: [goal("other", owner: "sam")], userID: "me").hasGoals)
        }
    }

    func testGoalsDisappearWhenTheirPeriodEnds() async {
        await MainActor.run {
            let data = GoalsWidgetData.from(goals: [goal("run"), goal("read", .annual)], userID: "me", capturedAt: Self.sunday)
            let midnight = Self.sunday.addingTimeInterval(12 * 60 * 60)
            XCTAssertEqual(data.nextPeriodEnd, midnight)
            XCTAssertEqual(data.items(at: midnight.addingTimeInterval(-1)).map(\.id), ["run", "read"])
            XCTAssertEqual(data.items(at: midnight).map(\.id), ["read"])
            XCTAssertTrue(GoalsWidgetCache.isFresh(data, now: Self.sunday))

            let late = GoalsWidgetData.from(goals: [goal("run")], userID: "me", capturedAt: midnight.addingTimeInterval(-60))
            XCTAssertFalse(GoalsWidgetCache.isFresh(late, now: midnight))
        }
    }

    func testLoggingUpdatesOrRemovesTheGoal() async {
        await MainActor.run {
            let data = GoalsWidgetData.from(goals: [goal("run"), goal("read", .annual)], userID: "me")
            XCTAssertEqual(data.updating(with: goal("run", progress: 2)).items.first?.progress, "2 of 3 runs")
            XCTAssertEqual(data.updating(with: goal("run", progress: 3, state: .completed)).items.map(\.id), ["read"])
        }
    }

    func testARetryReusesTheEntryIdentifier() throws {
        try withDefaults { defaults in
            let first = try XCTUnwrap(GoalsWidgetCache.begin(goalID: "run", periodID: "one", now: Self.sunday, in: defaults))
            XCTAssertNil(GoalsWidgetCache.begin(goalID: "run", periodID: "one", now: Self.sunday.addingTimeInterval(5), in: defaults))
            GoalsWidgetCache.fail(goalID: "run", in: defaults)
            XCTAssertEqual(GoalsWidgetCache.logs(from: defaults)["run"]?.status(at: Self.sunday), .failed)
            XCTAssertEqual(GoalsWidgetCache.begin(goalID: "run", periodID: "one", now: Self.sunday, in: defaults), first)

            // An attempt that never reported back can also be retried.
            XCTAssertEqual(GoalsWidgetCache.begin(goalID: "run", periodID: "one", now: Self.sunday.addingTimeInterval(180), in: defaults), first)
            GoalsWidgetCache.fail(goalID: "run", in: defaults)
            XCTAssertNotEqual(GoalsWidgetCache.begin(goalID: "run", periodID: "two", now: Self.sunday, in: defaults), first)

            GoalsWidgetCache.finish(goalID: "run", in: defaults)
            XCTAssertTrue(GoalsWidgetCache.logs(from: defaults).isEmpty)
        }
    }

    @MainActor
    func testAnAttemptTheServerRecordedIsForgotten() throws {
        try withDefaults { defaults in
            let entryID = try XCTUnwrap(GoalsWidgetCache.begin(goalID: "run", periodID: "run-period", in: defaults))
            GoalsWidgetCache.fail(goalID: "run", in: defaults)
            GoalsWidgetCache.forgetRecorded(in: [goal("run")], defaults: defaults)
            XCTAssertNotNil(GoalsWidgetCache.logs(from: defaults)["run"])
            GoalsWidgetCache.forgetRecorded(in: [goal("run", entries: [GoalEntry(id: entryID, userID: "me", amount: 1)])], defaults: defaults)
            XCTAssertNil(GoalsWidgetCache.logs(from: defaults)["run"])
        }
    }

    func testClearRemovesGoalsAndAttempts() throws {
        try withDefaults { defaults in
            let data = GoalsWidgetData(hasGoals: true, capturedAt: Self.sunday)
            GoalsWidgetCache.save(data, to: defaults)
            _ = GoalsWidgetCache.begin(goalID: "run", periodID: "one", in: defaults)
            XCTAssertEqual(GoalsWidgetCache.load(from: defaults), data)
            GoalsWidgetCache.clear(from: defaults)
            XCTAssertNil(GoalsWidgetCache.load(from: defaults))
            XCTAssertTrue(GoalsWidgetCache.logs(from: defaults).isEmpty)
        }
    }
}
