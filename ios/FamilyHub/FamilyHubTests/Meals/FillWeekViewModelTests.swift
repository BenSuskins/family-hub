import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class FillWeekViewModelTests: XCTestCase {
    private var client = FakeAPIClient()
    private var defaults = UserDefaults.standard
    private let suite = "FillWeekViewModelTests"

    override func setUp() async throws {
        client = FakeAPIClient()
        defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defaults.removePersistentDomain(forName: suite)
        client.recipesResult = .success([
            recipe("curry", planned: 9), recipe("noodles", planned: 5), recipe("soup", planned: 3), recipe("wraps", planned: 1),
            recipe("porridge", type: "breakfast"),
        ])
        client.mealsByWeek = ["2027-01-01": [meal("2027-01-05", "tacos")]]
    }

    private func recipe(_ id: String, type: String = "dinner", planned: Int = 0) -> Recipe {
        Recipe(id: id, title: id.capitalized, mealType: type, cookTime: "20 min", timesPlanned: planned)
    }

    private func meal(_ date: String, _ recipeID: String) -> MealPlan {
        MealPlan(date: date, mealType: "dinner", name: recipeID.capitalized, notes: "", recipeID: recipeID)
    }

    /// The week of Friday 1 January 2027, opened on Monday 4 January.
    private func makeModel() async throws -> FillWeekViewModel {
        let week = try XCTUnwrap(APIDate.parse("2027-01-01"))
        let today = try XCTUnwrap(APIDate.parse("2027-01-04"))
        let model = FillWeekViewModel(week: week, apiClient: client, defaults: defaults, today: today)
        await model.load()
        return model
    }

    private func dinner(_ day: Int) -> MealSlot { MealSlot(date: "2027-01-0\(day)", mealType: "dinner") }

    func testSuggestsOnlyForEmptyDinnersFromTodayAndSavesNothing() async throws {
        let model = try await makeModel()
        XCTAssertEqual(model.slots, [dinner(4), dinner(6), dinner(7)])
        XCTAssertEqual(model.slots.compactMap { model.picks[$0]?.id }, ["curry", "noodles", "soup"])
        XCTAssertTrue(client.savedMeals.isEmpty)
    }

    func testMealsFromOtherWeeksAreNotRepeated() async throws {
        client.mealsByWeek["2026-12-25"] = [meal("2026-12-28", "curry")]
        client.mealsByWeek["2027-01-08"] = [meal("2027-01-09", "noodles")]
        let model = try await makeModel()
        XCTAssertEqual(Set(model.picks.values.map(\.id)), ["soup", "wraps"])
    }

    func testSwapAndSkipChangeOnlyTheirOwnMeal() async throws {
        let model = try await makeModel()
        model.swap(dinner(4))
        XCTAssertEqual(model.picks[dinner(4)]?.id, "wraps")
        XCTAssertEqual(model.picks[dinner(6)]?.id, "noodles")
        model.toggleSkip(dinner(6))
        XCTAssertNil(model.picks[dinner(6)])
        XCTAssertEqual(model.picks[dinner(4)]?.id, "wraps")
        model.toggleSkip(dinner(6))
        XCTAssertNotNil(model.picks[dinner(6)])
    }

    func testChoicesAreRemembered() async throws {
        let model = try await makeModel()
        model.toggle(mealType: "breakfast")
        model.setQuickOnWeeknights(false)
        model.setRepeatDays(28)
        let next = try await makeModel()
        XCTAssertEqual(next.mealTypes, ["breakfast", "dinner"])
        XCTAssertEqual(next.rules, .init(isQuickOnWeeknights: false, repeatDays: 28))
        XCTAssertEqual(next.slots.count, 7)
    }

    func testSaveKeepsAMealPlannedBySomeoneElseMeanwhile() async throws {
        let model = try await makeModel()
        client.mealsByWeek["2027-01-01"]?.append(meal("2027-01-04", "pizza"))
        let added = await model.save()
        XCTAssertEqual(added?.map(\.date), ["2027-01-06", "2027-01-07"])
        XCTAssertEqual(client.savedMeals.map(\.recipeID), ["noodles", "soup"])
    }

    func testFailedSaveKeepsWhatIsLeftToSave() async throws {
        let model = try await makeModel()
        client.failsSavingMealID = dinner(6).id
        let failed = await model.save()
        XCTAssertNil(failed)
        XCTAssertEqual(model.actionError, .offline)
        XCTAssertEqual(model.slots, [dinner(6), dinner(7)])
        XCTAssertEqual(model.picks[dinner(6)]?.id, "noodles")

        client.failsSavingMealID = nil
        let added = await model.save()
        XCTAssertEqual(added?.count, 3)
    }

    func testFailedLoadIsShown() async throws {
        client.recipesResult = .failure(APIError.offline)
        let model = try await makeModel()
        guard case .failed(.offline) = model.state else { return XCTFail("Expected the load error") }
    }

    func testUndoLeavesMealsChangedSinceFilling() async throws {
        let model = MealsViewModel(apiClient: client)
        model.currentWeek = try XCTUnwrap(APIDate.parse("2027-01-01"))
        await model.finishFilling([meal("2027-01-05", "tacos"), meal("2027-01-06", "curry")])
        XCTAssertEqual(model.filledMeals.count, 2)
        client.mealsByWeek["2027-01-01"] = [meal("2027-01-05", "tacos"), meal("2027-01-06", "pizza")]
        await model.undoFill()
        XCTAssertEqual(client.deletedMealIDs, ["2027-01-05-dinner"])
        XCTAssertTrue(model.filledMeals.isEmpty)
    }
}
