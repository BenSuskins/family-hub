import Foundation
import XCTest
@testable import FamilyHubKit

@MainActor
final class MealSuggestionsTests: XCTestCase {
    // Friday 1 to Thursday 7 January 2027.
    private let week = (1...7).map { "2027-01-0\($0)" }

    private func recipe(_ id: String, minutes: String? = "20 min", type: String = "dinner", planned: Int? = nil) -> Recipe {
        Recipe(id: id, title: id.capitalized, mealType: type, cookTime: minutes, timesPlanned: planned)
    }

    private func meal(_ date: String, _ recipeID: String?, name: String = "Meal") -> MealPlan {
        MealPlan(date: date, mealType: "dinner", name: name, notes: "", recipeID: recipeID)
    }

    private func dinner(_ date: String) -> MealSlot { MealSlot(date: date, mealType: "dinner") }

    private func suggester(_ recipes: [Recipe], meals: [MealPlan] = [], quick: Bool = true, repeatDays: Int = 14) -> MealSuggester {
        MealSuggester(recipes: recipes, meals: meals, week: week, rules: .init(isQuickOnWeeknights: quick, repeatDays: repeatDays))
    }

    func testMostPlannedRecipesOfTheRightTypeComeFirst() async {
        let recipes = [recipe("a"), recipe("soup", planned: 2), recipe("curry", planned: 9), recipe("toast", type: "breakfast", planned: 20)]
        XCTAssertEqual(suggester(recipes).candidates(for: dinner("2027-01-01")).map(\.id), ["curry", "soup", "a"])
    }

    func testWeeknightDinnersNeedAKnownQuickTime() async {
        let recipes = [recipe("stew", minutes: "2 hours"), recipe("mystery", minutes: nil), recipe("wraps", minutes: "30 mins")]
        // Thursday, then Friday.
        XCTAssertEqual(suggester(recipes).candidates(for: dinner("2027-01-07")).map(\.id), ["wraps"])
        XCTAssertEqual(suggester(recipes).candidates(for: dinner("2027-01-01")).count, 3)
        XCTAssertEqual(suggester(recipes, quick: false).candidates(for: dinner("2027-01-07")).count, 3)
    }

    func testQuickRuleLeavesOtherMealsAlone() async {
        let lunch = MealSlot(date: "2027-01-05", mealType: "lunch")
        XCTAssertEqual(suggester([recipe("quiche", minutes: "50 min", type: "lunch")]).candidates(for: lunch).count, 1)
    }

    func testRecentAndUpcomingMealsAreNotRepeated() async {
        let recipes = [recipe("before"), recipe("after"), recipe("edge")]
        let meals = [meal("2026-12-20", "before"), meal("2027-01-14", "after"), meal("2026-12-18", "edge")]
        XCTAssertEqual(suggester(recipes, meals: meals).candidates(for: dinner("2027-01-01")).map(\.id), ["edge"])
        XCTAssertEqual(suggester(recipes, meals: meals, repeatDays: 0).candidates(for: dinner("2027-01-01")).count, 3)
    }

    func testAMealIsNeverRepeatedInTheSameWeek() async {
        let recipes = [recipe("curry"), recipe("soup")]
        let meals = [meal("2027-01-01", "curry"), meal("2027-01-02", nil, name: "soup")]
        XCTAssertTrue(suggester(recipes, meals: meals, repeatDays: 0).candidates(for: dinner("2027-01-07")).isEmpty)
    }

    func testWeeknightsChooseBeforeTheWeekend() async {
        let recipes = [recipe("wraps", planned: 9), recipe("pie", minutes: "1 hr", planned: 1)]
        let friday = dinner("2027-01-01"), monday = dinner("2027-01-04")
        let picks = suggester(recipes).fill([friday, monday])
        XCTAssertEqual(picks[monday]?.id, "wraps")
        XCTAssertEqual(picks[friday]?.id, "pie")
    }

    func testFillKeepsPicksAndLeavesMealsWithNoMatchEmpty() async {
        let recipes = [recipe("wraps", planned: 9), recipe("noodles")]
        let slots = [dinner("2027-01-04"), dinner("2027-01-05"), dinner("2027-01-06")]
        let picks = suggester(recipes).fill(slots, keeping: [slots[2]: recipes[0]])
        XCTAssertEqual(picks[slots[2]]?.id, "wraps")
        XCTAssertEqual(picks[slots[0]]?.id, "noodles")
        XCTAssertNil(picks[slots[1]])
    }

    func testAlternativeGoesRoundTheOtherChoices() async {
        let recipes = [recipe("wraps", planned: 9), recipe("noodles", planned: 3), recipe("soup")]
        let monday = dinner("2027-01-04"), tuesday = dinner("2027-01-05")
        let suggestions = suggester(recipes)
        var picks = [monday: recipes[0], tuesday: recipes[1]]
        XCTAssertEqual(suggestions.alternative(for: monday, picks: picks)?.id, "soup")
        picks[monday] = recipes[2]
        XCTAssertEqual(suggestions.alternative(for: monday, picks: picks)?.id, "wraps")
        XCTAssertNil(suggester([recipes[0]]).alternative(for: monday, picks: [monday: recipes[0]]))
    }

    func testTotalMinutesReadsTypedTimes() async {
        let cases: [(String?, String?, Int?)] = [
            ("10 min", "15 mins", 25), (nil, "1 hr 15 mins", 75), ("", "1h30m", 90), (nil, "45", 45),
            (nil, "20-25 min", 25), (nil, "1.5 hours", 90), (nil, nil, nil), ("overnight", "20 min", nil),
        ]
        for (prep, cook, expected) in cases {
            XCTAssertEqual(Recipe(id: "a", title: "A", prepTime: prep, cookTime: cook).totalMinutes, expected, "\(prep ?? "-"), \(cook ?? "-")")
        }
    }

    func testSlotsSortByDayThenMeal() async {
        let slots = [dinner("2027-01-01"), MealSlot(date: "2027-01-02", mealType: "breakfast"), MealSlot(date: "2027-01-01", mealType: "breakfast")]
        XCTAssertEqual(slots.sorted().map(\.id), ["2027-01-01-breakfast", "2027-01-01-dinner", "2027-01-02-breakfast"])
    }
}
