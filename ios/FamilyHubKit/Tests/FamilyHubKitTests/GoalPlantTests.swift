import XCTest
import FamilyHubKit

final class GoalPlantTests: XCTestCase {
    /// Changing these would give people's existing goals a different plant.
    func testVarietyIsStableForAGoal() {
        XCTAssertEqual(GoalPlantVariety(goalID: "run"), .daisy)
        XCTAssertEqual(GoalPlantVariety(goalID: "demo-goal-run"), .sunflower)
        XCTAssertEqual(GoalPlantVariety(goalID: "demo-goal-room"), .tulip)
    }

    func testEveryVarietyIsUsed() {
        let used = Set((0..<200).map { GoalPlantVariety(goalID: "goal-\($0)") })
        XCTAssertEqual(used.count, GoalPlantVariety.allCases.count)
    }

    func testChosenFlowerReplacesTheAutomaticOne() async {
        await MainActor.run {
            XCTAssertEqual(Goal(id: "run", title: "Run", flower: "lupin").variety, .lupin)
            for flower in [nil, "", "rose"] {
                XCTAssertEqual(Goal(id: "run", title: "Run", flower: flower).variety, .daisy, "\(flower ?? "nil")")
            }
        }
    }

    func testBunchTakesFromEachGoalInTurn() async {
        await MainActor.run {
            let wins: [(variety: GoalPlantVariety, count: Int)] = [(.daisy, 3), (.tulip, 1), (.lupin, 2)]
            XCTAssertEqual(GoalPlantVariety.bunch(wins, limit: 10), [.daisy, .tulip, .lupin, .daisy, .lupin, .daisy])
            XCTAssertEqual(GoalPlantVariety.bunch(wins, limit: 4), [.daisy, .tulip, .lupin, .daisy])
            XCTAssertEqual(GoalPlantVariety.bunch([], limit: 4), [])
        }
    }

    func testStageFollowsProgress() {
        let tests: [(fraction: Double, isComplete: Bool, stage: GoalPlantStage)] = [
            (0, false, .seed),
            (0.01, false, .sprout),
            (0.33, false, .sprout),
            (1.0 / 3, false, .leafy),
            (0.66, false, .leafy),
            (2.0 / 3, false, .bud),
            (0.999, false, .bud),
            (1, false, .bud),
            (1, true, .bloom),
            (0, true, .bloom)
        ]
        for test in tests {
            XCTAssertEqual(GoalPlantStage(fraction: test.fraction, isComplete: test.isComplete), test.stage, "\(test.fraction), complete: \(test.isComplete)")
        }
    }

    func testStagesAreOrdered() {
        XCTAssertEqual(GoalPlantStage.allCases.sorted(), [.seed, .sprout, .leafy, .bud, .bloom])
    }
}
