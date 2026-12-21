import XCTest
@testable import FamilyHub

@MainActor
final class AppNavigationTests: XCTestCase {
    func testMealWidgetOpensTheMealPlanFromAnotherFoodScreen() {
        let navigation = AppNavigation()
        navigation.foodPath = [.recipes]
        navigation.open(URL(string: "familyhub://meals")!)
        XCTAssertEqual(navigation.selectedTab, .food)
        XCTAssertEqual(navigation.foodPath, [.mealPlan])
    }

    func testTodayAndCalendarLinksPreserveOtherGroups() {
        let navigation = AppNavigation()
        navigation.foodPath = [.recipes]
        navigation.householdPath = [.shopping]
        navigation.open(URL(string: "familyhub://calendar")!)
        XCTAssertEqual(navigation.selectedTab, .calendar)
        navigation.open(URL(string: "familyhub://today")!)
        XCTAssertEqual(navigation.selectedTab, .today)
        XCTAssertEqual(navigation.foodPath, [.recipes])
        XCTAssertEqual(navigation.householdPath, [.shopping])
    }

    func testSelectingFoodAgainReturnsToFoodOverview() {
        let navigation = AppNavigation()
        navigation.selectedTab = .food
        navigation.foodPath = [.recipes]

        navigation.select(.food)

        XCTAssertEqual(navigation.selectedTab, .food)
        XCTAssertEqual(navigation.foodPath, [])
    }

    func testSwitchingAwayFromFoodPreservesItsNavigationPath() {
        let navigation = AppNavigation()
        navigation.selectedTab = .food
        navigation.foodPath = [.recipes]

        navigation.select(.calendar)
        navigation.select(.food)

        XCTAssertEqual(navigation.foodPath, [.recipes])
    }

    func testSelectingHouseholdAgainReturnsToHouseholdOverview() {
        let navigation = AppNavigation()
        navigation.selectedTab = .household
        navigation.householdPath = [.inventory]

        navigation.select(.household)

        XCTAssertEqual(navigation.selectedTab, .household)
        XCTAssertEqual(navigation.householdPath, [])
    }

    func testSwitchingAwayFromHouseholdPreservesItsNavigationPath() {
        let navigation = AppNavigation()
        navigation.selectedTab = .household
        navigation.householdPath = [.inventory]

        navigation.select(.calendar)
        navigation.select(.household)

        XCTAssertEqual(navigation.householdPath, [.inventory])
    }

    func testCheckInNotificationOpensTheGoalsTab() {
        let navigation = AppNavigation()
        navigation.selectedTab = .food
        navigation.open(URL(string: "familyhub://goals")!)
        XCTAssertEqual(navigation.selectedTab, .goals)
        XCTAssertNil(navigation.goalCheckInID)
        navigation.open(URL(string: "familyhub://goals/check-in")!)
        XCTAssertNotNil(navigation.goalCheckInID)
    }

    func testNewGoalNotificationOpensThatGoal() throws {
        let id = "0b0e1f5c-3f0e-4c55-9d5e-0d4b2f1f7a10"
        let link = try XCTUnwrap(URL(string: "familyhub://goals/\(id)"))
        let navigation = AppNavigation()
        navigation.open(link)
        XCTAssertEqual(navigation.selectedTab, .goals)
        XCTAssertEqual(navigation.goalsPath, [.detail(id)])
        XCTAssertTrue(NotificationLink.isAllowed(link))
        for allowed in ["familyhub://today", "familyhub://goals/check-in"] {
            XCTAssertTrue(NotificationLink.isAllowed(try XCTUnwrap(URL(string: allowed))))
        }
        for refused in ["familyhub://goals/other", "familyhub://goals/\(id)/edit", "https://goals/\(id)", "familyhub://chores/\(id)"] {
            XCTAssertFalse(NotificationLink.isAllowed(try XCTUnwrap(URL(string: refused))), refused)
        }
    }

    func testSelectingGoalsAgainReturnsToTheList() {
        let navigation = AppNavigation()
        navigation.selectedTab = .goals
        navigation.goalsPath = [.past, .detail("run")]
        navigation.select(.goals)
        XCTAssertEqual(navigation.goalsPath, [])
    }

    func testUnknownLinksKeepTheCurrentScreen() {
        let navigation = AppNavigation()
        navigation.selectedTab = .calendar
        navigation.open(URL(string: "https://meals")!)
        navigation.open(URL(string: "familyhub://unknown")!)
        XCTAssertEqual(navigation.selectedTab, .calendar)
    }
}
