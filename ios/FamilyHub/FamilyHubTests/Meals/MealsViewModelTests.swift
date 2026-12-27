import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class MealsViewModelTests: XCTestCase {
    func testEarlierWeekResponseCannotReplaceTheSelectedWeek() async {
        let client = FakeAPIClient()
        client.mealsByWeek = [
            "2026-10-16": [makeMeal(date: "2026-10-18", mealType: "dinner", name: "Pasta")],
            "2026-10-23": [makeMeal(date: "2026-10-24", mealType: "dinner", name: "Soup")],
        ]
        let started = expectation(description: "Earlier week request starts")
        var finishEarlierWeek: CheckedContinuation<Void, Never>?
        client.beforeFetchMeals = { week in
            if APIDate.dayString(week) == "2026-10-16" {
                await withCheckedContinuation { continuation in
                    finishEarlierWeek = continuation
                    started.fulfill()
                }
            }
        }
        let model = MealsViewModel(apiClient: client)
        model.currentWeek = APIDate.parse("2026-10-16T00:00:00Z")!
        let loading = Task { await model.load() }
        await fulfillment(of: [started], timeout: 2)

        await model.selectDay(APIDate.parse("2026-10-24T12:00:00Z")!)
        finishEarlierWeek?.resume()
        await loading.value

        guard case .loaded(let meals) = model.state else {
            return XCTFail("The selected week stays loaded.")
        }
        XCTAssertEqual(meals.first?.name, "Soup")
        XCTAssertEqual(APIDate.dayString(model.selectedDay), "2026-10-24")
    }

    func testUncachedWeekShowsLoadingUntilItsOwnMealsArrive() async {
        let client = FakeAPIClient()
        let model = MealsViewModel(apiClient: client)
        await model.selectDay(APIDate.parse("2026-10-18T12:00:00Z")!)

        let started = expectation(description: "Selected week starts loading")
        var finish: CheckedContinuation<Void, Never>?
        client.beforeFetchMeals = { _ in
            await withCheckedContinuation { continuation in
                finish = continuation
                started.fulfill()
            }
        }
        let selection = Task {
            await model.selectDay(APIDate.parse("2026-10-24T12:00:00Z")!)
        }
        await fulfillment(of: [started], timeout: 2)
        if case .loading = model.state {} else {
            XCTFail("An unseen week must not present the preceding week’s empty result.")
        }
        finish?.resume()
        await selection.value
        guard case .loaded(let meals) = model.state else { return XCTFail("Expected loaded week") }
        XCTAssertTrue(meals.isEmpty)
    }

    func testTodaySelectsTodayAfterAnotherWeek() async {
        let model = MealsViewModel(apiClient: FakeAPIClient())
        await model.selectDay(APIDate.parse("2020-01-01T12:00:00Z")!)

        model.goToCurrentWeek()

        XCTAssertEqual(APIDate.dayString(model.selectedDay), APIDate.dayString(Date()))
        XCTAssertEqual(model.weekDays.first.map { Calendar.current.component(.weekday, from: $0) }, 6)
        XCTAssertTrue(model.weekDays.contains { Calendar.current.isDateInToday($0) })
    }

    func testPreviousWeekSelectsThursdayAcrossTheMonthBoundary() async {
        let model = MealsViewModel(apiClient: FakeAPIClient())
        await model.selectDay(APIDate.parse("2026-11-02T12:00:00Z")!)

        model.previousWeek()

        XCTAssertEqual(APIDate.dayString(model.currentWeek), "2026-10-23")
        XCTAssertEqual(APIDate.dayString(model.selectedDay), "2026-10-29")
    }

    func testNextWeekSelectsFridayAcrossTheYearBoundary() async {
        let model = MealsViewModel(apiClient: FakeAPIClient())
        await model.selectDay(APIDate.parse("2026-12-30T12:00:00Z")!)

        model.nextWeek()

        XCTAssertEqual(APIDate.dayString(model.currentWeek), "2027-01-01")
        XCTAssertEqual(APIDate.dayString(model.selectedDay), "2027-01-01")
    }

    func testSelectingADayLoadsItsFridayWeek() async {
        let client = FakeAPIClient()
        client.mealsByWeek = [
            "2026-10-16": [makeMeal(date: "2026-10-18", mealType: "dinner", name: "Pasta")],
            "2026-10-23": [makeMeal(date: "2026-10-24", mealType: "dinner", name: "Soup")],
        ]
        let model = MealsViewModel(apiClient: client)
        model.currentWeek = APIDate.parse("2026-10-16T12:00:00Z")!
        await model.load()

        await model.selectDay(APIDate.parse("2026-10-24T12:00:00Z")!)

        XCTAssertEqual(APIDate.dayString(model.currentWeek), "2026-10-23")
        XCTAssertEqual(APIDate.dayString(model.selectedDay), "2026-10-24")
        guard case .loaded(let meals) = model.state else {
            return XCTFail("The selected week must load.")
        }
        XCTAssertEqual(meals.first?.name, "Soup")
    }

    func testChangingWeekStartKeepsSelectedDateAndLoadsItsNewWeek() async {
        let client = FakeAPIClient()
        let model = MealsViewModel(apiClient: client)
        await model.selectDay(APIDate.parse("2026-10-25T12:00:00Z")!)
        client.settingsResult = .success(AppSettings(familyName: "Family", mealWeekStart: .monday))
        client.mealsByWeek = ["2026-10-19": [makeMeal(date: "2026-10-25", mealType: "dinner", name: "Soup")]]

        await model.load(forceRefresh: true)

        XCTAssertEqual(APIDate.dayString(model.currentWeek), "2026-10-19")
        XCTAssertEqual(APIDate.dayString(model.selectedDay), "2026-10-25")
        XCTAssertEqual(model.mealWeekStart, .monday)
        guard case .loaded(let meals) = model.state else { return XCTFail("New meal week must load") }
        XCTAssertEqual(meals.first?.name, "Soup")
        client.settingsResult = .failure(APIError.offline)
        await model.load()
        XCTAssertEqual(model.mealWeekStart, .monday)
        model.nextWeek()
        XCTAssertEqual(APIDate.dayString(model.currentWeek), "2026-10-26")
        model.goToCurrentWeek()
        XCTAssertEqual(Calendar.current.component(.weekday, from: model.currentWeek), 2)
    }

    func testEarlierSettingsResponseCannotRestoreTheOldWeekday() async {
        let client = FakeAPIClient()
        let started = expectation(description: "Earlier settings request starts")
        var finishEarlierRequest: CheckedContinuation<Void, Never>?
        client.beforeFetchSettings = {
            await withCheckedContinuation { continuation in
                finishEarlierRequest = continuation
                started.fulfill()
            }
        }
        let model = MealsViewModel(apiClient: client)
        let earlier = Task { await model.load() }
        await fulfillment(of: [started], timeout: 2)
        client.beforeFetchSettings = nil
        client.settingsResult = .success(AppSettings(familyName: "Family", mealWeekStart: .monday))
        await model.load()
        finishEarlierRequest?.resume()
        await earlier.value
        XCTAssertEqual(model.mealWeekStart, .monday)
        XCTAssertEqual(Calendar.current.component(.weekday, from: model.currentWeek), 2)
    }

    private func makeMeal(date: String, mealType: String, name: String) -> MealPlan {
        MealPlan(date: date, mealType: mealType, name: name, notes: "", recipeID: nil)
    }

    func testFailedSaveKeepsLoadedMealsAndReportsError() async {
        let fake = FakeAPIClient()
        fake.mealsResult = .success([makeMeal(date: "2026-10-18", mealType: "dinner", name: "Pasta")])
        fake.saveMealResult = .failure(APIError.server(status: 500, serverMessage: nil))
        let viewModel = MealsViewModel(apiClient: fake)
        await viewModel.load()

        let saved = await viewModel.saveMeal(date: "2026-10-18", mealType: "dinner", name: "Soup")

        XCTAssertFalse(saved)
        XCTAssertNotNil(viewModel.actionError)
        guard case .loaded(let meals) = viewModel.state else {
            return XCTFail("The existing meal plan stays available after a failed save.")
        }
        XCTAssertEqual(meals.first?.name, "Pasta")
    }

    func testFailedRefreshKeepsPreviouslyLoadedMeals() async {
        let fake = FakeAPIClient()
        let original = makeMeal(date: "2026-10-18", mealType: "dinner", name: "Pasta")
        fake.mealsResult = .success([original])
        let viewModel = MealsViewModel(apiClient: fake)
        await viewModel.load()
        fake.mealsResult = .failure(APIError.offline)

        await viewModel.load(forceRefresh: true)

        guard case .loaded(let meals) = viewModel.state else { return XCTFail("Previous meal content stays visible") }
        XCTAssertEqual(meals.first?.name, "Pasta")
        XCTAssertEqual(viewModel.refreshError, .offline)
    }

    func testSuccessfulSaveStaysSuccessfulWhenRefreshFails() async {
        let fake = FakeAPIClient()
        fake.mealsResult = .success([makeMeal(date: "2026-10-18", mealType: "dinner", name: "Pasta")])
        let viewModel = MealsViewModel(apiClient: fake)
        await viewModel.load()
        fake.saveMealResult = .success(makeMeal(date: "2026-10-18", mealType: "dinner", name: "Soup"))
        fake.mealsResult = .failure(APIError.offline)

        let saved = await viewModel.saveMeal(date: "2026-10-18", mealType: "dinner", name: "Soup")

        XCTAssertTrue(saved)
        XCTAssertNil(viewModel.actionError)
        XCTAssertNotNil(viewModel.refreshError)
        guard case .loaded = viewModel.state else { return XCTFail("Loaded meals stay visible") }
    }

}

final class MealDraftTests: XCTestCase {
    func testTypingPreservesTheRecipeUntilTheUserChoosesNameOnly() {
        var draft = MealDraft(name: "Chicken Stir Fry", recipeID: "chicken")
        draft.name = "Chicken for dinner"
        XCTAssertEqual(draft.recipeID, "chicken")
        draft.useNameOnly()
        XCTAssertNil(draft.recipeID)
        XCTAssertEqual(draft.name, "Chicken for dinner")
        draft.select(Recipe(id: "pasta", title: "Pasta"))
        XCTAssertEqual(draft.name, "Pasta")
        XCTAssertEqual(draft.recipeID, "pasta")
    }
}

@MainActor
final class MealRecipeFilterTests: XCTestCase {
    private let recipes = [
        Recipe(id: "stir-fry", title: "Chicken Stir Fry", mealType: "dinner", timesPlanned: 4),
        Recipe(id: "salad", title: "Chicken Salad", mealType: "lunch", timesPlanned: 1),
        Recipe(id: "toast", title: "Toast", timesPlanned: 9),
    ]

    private func matchingIDs(name: String, mealType: String?, sort: MealRecipeSort = .name) -> [String] {
        MealEditSheet.matchingRecipes(recipes, name: name, mealType: mealType, sort: sort).map(\.id)
    }

    func testShowsEveryRecipeWithoutAMealType() {
        XCTAssertEqual(matchingIDs(name: "", mealType: nil), ["salad", "stir-fry", "toast"])
    }

    func testShowsOnlyRecipesOfTheSelectedMealType() {
        XCTAssertEqual(matchingIDs(name: "", mealType: "lunch"), ["salad"])
        XCTAssertEqual(matchingIDs(name: "", mealType: "dessert"), [])
    }

    func testCombinesTheMealTypeWithTheTypedName() {
        XCTAssertEqual(matchingIDs(name: "chicken", mealType: nil), ["salad", "stir-fry"])
        XCTAssertEqual(matchingIDs(name: "chicken", mealType: "dinner"), ["stir-fry"])
        XCTAssertEqual(matchingIDs(name: "toast", mealType: "dinner"), [])
    }

    func testMostPlannedPutsTheMostUsedRecipesFirst() {
        XCTAssertEqual(matchingIDs(name: "", mealType: nil, sort: .mostPlanned), ["toast", "stir-fry", "salad"])
        XCTAssertEqual(matchingIDs(name: "chicken", mealType: nil, sort: .mostPlanned), ["stir-fry", "salad"])
    }

    func testMostPlannedOrdersUnplannedRecipesByName() {
        let unplanned = [Recipe(id: "soup", title: "Soup"), Recipe(id: "curry", title: "Curry", timesPlanned: 0)]
        let sorted = MealEditSheet.matchingRecipes(unplanned, name: "", mealType: nil, sort: .mostPlanned)
        XCTAssertEqual(sorted.map(\.id), ["curry", "soup"])
    }
}
