import XCTest
import UIKit

final class MealPlanningSettingsUITests: XCTestCase {
    @MainActor
    func testAdminChangesMealWeekAndPlannerUsesTheNewRange() {
        continueAfterFailure = false
        let app = launchDemo(arguments: ["-AppleLanguages", "(en)", "-AppleLocale", "en_GB"])
        XCTAssertTrue(app.buttons["Open profile"].waitForExistence(timeout: 10))
        app.buttons["Open profile"].tap()
        let entry = app.buttons["Family details"]
        reveal(entry, in: app)
        entry.tap()
        XCTAssertTrue(app.navigationBars["Family details"].waitForExistence(timeout: 5))
        let save = app.buttons["Save"]
        XCTAssertFalse(save.isEnabled)
        app.buttons["Meal week starts on"].tap()
        app.buttons["Monday"].tap()
        XCTAssertTrue(save.isEnabled)
        capture(app, "Meal planning weekday setting")
        save.tap()
        XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 5))
        app.buttons["Done"].tap()
        selectFamilyTab("Food", in: app)
        if UIDevice.current.userInterfaceIdiom == .phone {
            let mealPlan = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Meal plan")).firstMatch
            XCTAssertTrue(mealPlan.waitForExistence(timeout: 5))
            XCTAssertEqual(mealPlan.value as? String, "Monday–Sunday")
            mealPlan.tap()
        }
        let range = app.staticTexts["meal-week-range"]
        XCTAssertTrue(range.waitForExistence(timeout: 5))
        XCTAssertTrue(range.label.contains("Monday"), range.label)
        XCTAssertTrue(range.label.contains("Sunday"), range.label)
        capture(app, "Configured meal week")
    }
}
