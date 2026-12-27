import XCTest
import UIKit

final class DesignUITests: XCTestCase {
    @MainActor
    func testScreensInDemo() {
        inspectScreens(largeText: false)
    }

    @MainActor
    func testScreensWithAccessibilityText() {
        inspectScreens(largeText: true)
    }

    @MainActor
    private func inspectScreens(largeText: Bool) {
        continueAfterFailure = false
        if UIDevice.current.userInterfaceIdiom == .pad {
            XCUIDevice.shared.orientation = .landscapeLeft
        }
        defer { XCUIDevice.shared.orientation = .portrait }
        let app = XCUIApplication()
        app.launchArguments = ["-UIPreferredContentSizeCategoryName",
                               largeText ? "UICTContentSizeCategoryAccessibilityXXXL" : "UICTContentSizeCategoryL"]
        app.launch()
        // The login screen has no navigation bar to settle.
        XCTAssertTrue(app.buttons["Try Demo"].waitForExistence(timeout: 10))
        capture(app, "login")
        tap(app.buttons["Try Demo"], in: app)
        XCTAssertTrue(app.navigationBars["Today"].waitForExistence(timeout: 5))
        captureSettled(app, "today")

        inspectSettings(in: app)
        inspectCalendarAndChores(in: app)
        inspectMeals(in: app)
        inspectRecipes(in: app)
        inspectHousehold(in: app)
    }

    @MainActor
    private func inspectSettings(in app: XCUIApplication) {
        tap(app.buttons["Open profile"], in: app)
        XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 5))
        captureSettled(app, "settings")
        tap(app.buttons["Family details"], in: app)
        captureSettled(app, "family-details")
        tap(app.buttons["Home location"], in: app)
        captureSettled(app, "home-info")
        back(app)
        back(app)
        tap(app.buttons["Family Members"], in: app)
        captureSettled(app, "members")
        back(app)
        openServerSettings(in: app)
        tap(app.buttons["API Tokens"], in: app)
        captureSettled(app, "tokens")
        tap(app.buttons["New Token"], in: app)
        captureSettled(app, "token-form")
        let tokenName = app.textFields["Token name"]
        tap(tokenName, in: app)
        tokenName.typeText("Screen Test\n")
        tap(app.buttons["Create token"], in: app)
        XCTAssertTrue(app.staticTexts["Save your token"].waitForExistence(timeout: 5))
        tap(app.buttons["Copy Token"], in: app)
        captureSettled(app, "token-created")
        tap(app.buttons["Done"], in: app)
        back(app)
        back(app)
        tap(app.buttons["Done"], in: app)
    }

    @MainActor
    private func inspectCalendarAndChores(in app: XCUIApplication) {
        selectFamilyTab("Calendar", in: app)
        captureSettled(app, "calendar")
        openChores(in: app)
        captureSettled(app, "chores")
        tap(app.buttons["Categories"], in: app)
        captureSettled(app, "categories")
        back(app)
        tap(app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Vacuum living room")).firstMatch, in: app)
        captureSettled(app, "chore-detail")
        back(app)
        tap(app.buttons["New Chore"], in: app)
        captureSettled(app, "chore-form")
        tap(app.buttons["Cancel"], in: app)
        closeChores(in: app)
    }

    @MainActor
    private func inspectMeals(in app: XCUIApplication) {
        selectFamilyTab("Food", in: app)
        captureSettled(app, "food-overview")
        if UIDevice.current.userInterfaceIdiom == .phone { tap(app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Meal plan")).firstMatch, in: app) }
        captureSettled(app, "meal-plan")
        let meal = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Add breakfast")).firstMatch
        tap(meal, in: app)
        captureSettled(app, "meal-form")
        tap(app.buttons["Cancel"], in: app)
        if UIDevice.current.userInterfaceIdiom == .phone { back(app) }
    }

    @MainActor
    private func inspectRecipes(in app: XCUIApplication) {
        tap(app.buttons["Recipes"], in: app)
        captureSettled(app, "recipes")
        tap(app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Chicken Stir Fry")).firstMatch, in: app)
        XCTAssertTrue(app.buttons["Start cooking"].waitForExistence(timeout: 5))
        captureSettled(app, "recipe-detail")
        tap(app.buttons["Start cooking"], in: app)
        captureSettled(app, "cook-ingredients")
        tap(app.buttons["Start step 1"], in: app)
        captureSettled(app, "cook-step")
        tap(app.buttons["Close"], in: app)
        back(app)
        tap(app.buttons["New Recipe"], in: app)
        captureSettled(app, "recipe-form")
        tap(app.buttons["Cancel"], in: app)
    }

    @MainActor
    private func inspectHousehold(in app: XCUIApplication) {
        selectFamilyTab("More", in: app)
        captureSettled(app, "more")
        openShoppingListIfNeeded(in: app)
        captureSettled(app, "shopping")
        back(app)
        tap(app.buttons["Inventory"], in: app)
        captureSettled(app, "inventory")
        tap(app.buttons["New Area"], in: app)
        captureSettled(app, "area-form")
        tap(app.buttons["Cancel"], in: app)
        tap(app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Laundry cupboard")).firstMatch, in: app)
        captureSettled(app, "area-detail")
        tap(app.buttons["New Item"], in: app)
        captureSettled(app, "item-form")
        tap(app.buttons["Cancel"], in: app)
    }

    @MainActor
    private func tap(_ element: XCUIElement, in app: XCUIApplication) {
        reveal(element, in: app)
        element.tap()
    }

    @MainActor
    private func back(_ app: XCUIApplication) {
        app.navigationBars.buttons["BackButton"].tap()
    }

    @MainActor
    private func captureSettled(_ app: XCUIApplication, _ name: String) {
        var previousFrames: [CGRect] = []
        let stableLayout = NSPredicate { _, _ in
            let frames = app.navigationBars.allElementsBoundByIndex.map(\.frame)
            defer { previousFrames = frames }
            return !frames.isEmpty && frames == previousFrames
        }
        // Each check reads the whole screen, which takes seconds at the largest text size.
        let settled = XCTNSPredicateExpectation(predicate: stableLayout, object: app)
        XCTAssertEqual(XCTWaiter.wait(for: [settled], timeout: 15), .completed)
        capture(app, name)
    }
}
