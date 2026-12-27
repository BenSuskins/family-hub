import XCTest
import UIKit

final class MarketingScreenshotsUITests: XCTestCase {
    @MainActor
    func testCaptureMarketingScreens() {
        captureMarketingScreens(suffix: nil)
    }

    @MainActor
    func testCaptureMarketingScreensOnIPadPortrait() throws {
        guard UIDevice.current.userInterfaceIdiom == .pad else {
            throw XCTSkip("This capture pass is for iPad.")
        }
        XCUIDevice.shared.orientation = .portrait
        captureMarketingScreens(suffix: "ipad-portrait")
    }

    @MainActor
    private func captureMarketingScreens(suffix: String?) {
        continueAfterFailure = false

        let app = launchDemo(arguments: ["-marketing-screenshots", "-AppleInterfaceStyle", "Light"])
        XCTAssertTrue(app.navigationBars["Today"].waitForExistence(timeout: 10))
        XCTAssertTrue(app.staticTexts["Blueberry Pancakes"].waitForExistence(timeout: 10))
        capture(app, named: "01-home", suffix: suffix)
        captureCommute(in: app, suffix: suffix)
        captureCalendarAndChores(in: app, suffix: suffix)
        captureFood(in: app, suffix: suffix)
        captureGoals(in: app, suffix: suffix)
        captureHousehold(in: app, suffix: suffix)
    }

    @MainActor
    private func captureCommute(in app: XCUIApplication, suffix: String?) {
        let route = app.staticTexts["Home → Work"]
        let lastTrain = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "Platform unconfirmed")).firstMatch
        XCTAssertTrue(route.waitForExistence(timeout: 5))
        // A full swipe can pass the card, so scroll in short steps.
        reveal(route, in: app)
        reveal(lastTrain, in: app)
        XCTAssertTrue(route.isHittable)
        XCTAssertTrue(lastTrain.isHittable)
        capture(app, named: "10-commute", suffix: suffix)
    }

    @MainActor
    private func captureCalendarAndChores(in app: XCUIApplication, suffix: String?) {
        selectFamilyTab("Calendar", in: app)
        XCTAssertTrue(app.buttons["calendar-view-menu"].waitForExistence(timeout: 5))
        capture(app, named: "06-calendar", suffix: suffix)

        openChores(in: app)
        XCTAssertTrue(app.navigationBars["Chores"].waitForExistence(timeout: 5))
        capture(app, named: "07-chores", suffix: suffix)
        closeChores(in: app)
    }

    @MainActor
    private func captureFood(in app: XCUIApplication, suffix: String?) {
        selectFamilyTab("Food", in: app)
        XCTAssertTrue(app.navigationBars["Food"].waitForExistence(timeout: 5))
        if UIDevice.current.userInterfaceIdiom == .phone {
            let mealPlan = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Meal plan")).firstMatch
            XCTAssertTrue(mealPlan.waitForExistence(timeout: 5))
            mealPlan.tap()
        }
        XCTAssertTrue(app.buttons["Previous week"].waitForExistence(timeout: 5))
        capture(app, named: "03-meals", suffix: suffix)

        selectFamilyTab("Food", in: app)
        let recipes = app.buttons["Recipes"]
        XCTAssertTrue(recipes.waitForExistence(timeout: 5))
        recipes.tap()
        XCTAssertTrue(app.navigationBars["Recipes"].waitForExistence(timeout: 5))
        let recipe = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Chicken Stir Fry")).firstMatch
        XCTAssertTrue(recipe.waitForExistence(timeout: 5))
        recipe.tap()
        XCTAssertTrue(app.buttons["Start cooking"].waitForExistence(timeout: 5))
        capture(app, named: "02-recipe-detail", suffix: suffix)
    }

    @MainActor
    private func captureGoals(in app: XCUIApplication, suffix: String?) {
        selectFamilyTab("Goals", in: app)
        XCTAssertTrue(app.navigationBars["Goals"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Start goals check-in"].waitForExistence(timeout: 5))
        capture(app, named: "04-goals", suffix: suffix)
    }

    @MainActor
    private func captureHousehold(in app: XCUIApplication, suffix: String?) {
        selectFamilyTab("More", in: app)
        XCTAssertTrue(app.navigationBars["More"].waitForExistence(timeout: 5))
        capture(app, named: "08-household", suffix: suffix)
        captureMoreFeature("Home upkeep", showing: "Boiler service", named: "05-upkeep", in: app, suffix: suffix)
        selectFamilyTab("More", in: app)
        captureMoreFeature("Bills", showing: "Each of you", named: "09-bills", in: app, suffix: suffix)
    }

    @MainActor
    private func captureMoreFeature(_ title: String, showing text: String, named name: String, in app: XCUIApplication, suffix: String?) {
        let link = app.buttons[title]
        XCTAssertTrue(link.waitForExistence(timeout: 5))
        link.tap()
        XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
        let content = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS[c] %@", text)).firstMatch
        XCTAssertTrue(content.waitForExistence(timeout: 5))
        capture(app, named: name, suffix: suffix)
    }

    @MainActor
    private func capture(_ app: XCUIApplication, named name: String, suffix: String?) {
        capture(app, suffix.map { "\(name)-\($0)" } ?? name)
    }
}
