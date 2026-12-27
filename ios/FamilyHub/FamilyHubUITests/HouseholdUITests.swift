import XCTest
import UIKit

final class HouseholdUITests: XCTestCase {
    @MainActor
    func testWeatherAndShoppingInDemo() {
        let app = launchDemo()
        let weather = app.buttons["home-weather"]
        reveal(weather, in: app)
        XCTAssertTrue(weather.waitForExistence(timeout: 10))
        capture(app, "household-home")
        weather.tap()
        XCTAssertTrue(app.navigationBars["Home weather"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Take a raincoat."].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Next 24 hours"].exists)
        capture(app, "household-weather")
        app.navigationBars.buttons["BackButton"].tap()
        selectFamilyTab("More", in: app)
        XCTAssertTrue(app.navigationBars["More"].waitForExistence(timeout: 5))
        openShoppingListIfNeeded(in: app)
        let field = app.textFields["Item name"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.tap()
        field.typeText("Test bread")
        app.buttons["Add item"].tap()
        let itemName = app.buttons["Rename Test bread"]
        XCTAssertTrue(itemName.waitForExistence(timeout: 5))
        itemName.tap()
        let renameField = app.textFields["Rename item inline"]
        XCTAssertTrue(renameField.waitForExistence(timeout: 5))
        XCTAssertTrue(app.keyboards.firstMatch.exists)
        app.staticTexts.matching(NSPredicate(format: "label ENDSWITH %@", "to buy")).firstMatch.tap()
        XCTAssertTrue(app.keyboards.firstMatch.waitForNonExistence(timeout: 2))
        XCTAssertTrue(renameField.exists)
        let save = app.buttons["Save item name"]
        XCTAssertTrue(save.waitForExistence(timeout: 5))
        XCTAssertTrue(save.isHittable)
        save.tap()
        XCTAssertTrue(itemName.waitForExistence(timeout: 5))
        app.buttons["Purchase Test bread"].tap()
        XCTAssertTrue(app.buttons["Restore Test bread"].waitForExistence(timeout: 5))
        capture(app, "household-shopping")
    }
}

extension HouseholdUITests {
    @MainActor
    func testDeniedLocationKeepsHomeSettingsAvailable() {
        continueAfterFailure = false
        let app = launchDemo()
        XCTAssertTrue(app.buttons["Open profile"].waitForExistence(timeout: 5))
        app.buttons["Open profile"].tap()
        let details = app.buttons["Family details"]
        reveal(details, in: app)
        details.tap()
        XCTAssertTrue(app.navigationBars["Family details"].waitForExistence(timeout: 5))
        let homeInfo = app.buttons["Home location"]
        reveal(homeInfo, in: app)
        XCTAssertTrue(homeInfo.waitForExistence(timeout: 5))
        homeInfo.tap()
        let homeLocation = app.navigationBars["Home location"]
        // A busy simulator sometimes drops this tap and stays on Family details.
        if !homeLocation.waitForExistence(timeout: 5) { homeInfo.tap() }
        XCTAssertTrue(homeLocation.waitForExistence(timeout: 5))
        let useLocation = app.buttons["Use device location"]
        reveal(useLocation, in: app)
        useLocation.tap()
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let deny = springboard.alerts.buttons.matching(NSPredicate(format: "label CONTAINS[c] %@", "Don")).firstMatch
        if deny.waitForExistence(timeout: 3) { deny.tap() }
        let explanation = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Allow location access")).firstMatch
        XCTAssertTrue(explanation.waitForExistence(timeout: 5))
        XCTAssertTrue(app.navigationBars["Home location"].exists)
    }

    @MainActor
    func testWeatherWithLargeText() {
        defer { XCUIDevice.shared.orientation = .portrait }
        let app = launchDemo(largeText: true)
        let weather = app.buttons["home-weather"]
        reveal(weather, in: app)
        XCTAssertTrue(weather.waitForExistence(timeout: 10))
        if UIDevice.current.userInterfaceIdiom == .pad {
            XCUIDevice.shared.orientation = .landscapeLeft
        }
        XCTAssertGreaterThanOrEqual(weather.frame.minX, 0)
        XCTAssertLessThanOrEqual(weather.frame.maxX, app.windows.firstMatch.frame.maxX)
        if !weather.isHittable { app.swipeUp() }
        capture(app, "household-large-text")
        weather.tap()
        XCTAssertTrue(app.navigationBars["Home weather"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Take a raincoat."].waitForExistence(timeout: 5))
        capture(app, "weather-large-text")
    }
}

extension HouseholdUITests {
    @MainActor
    func testBillsShowWhatIsLeftAndUpdateWhenABillIsAdded() {
        continueAfterFailure = false
        let app = launchDemo()
        selectFamilyTab("More", in: app)
        let bills = app.buttons["Bills"]
        reveal(bills, in: app)
        bills.tap()
        XCTAssertTrue(app.navigationBars["Bills"].waitForExistence(timeout: 5))
        let left = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "£3,309")).firstMatch
        XCTAssertTrue(left.waitForExistence(timeout: 5))
        capture(app, "bills")
        app.buttons["New bill"].tap()
        let name = app.textFields["Name"]
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        name.tap()
        name.typeText("Gym")
        let amount = app.textFields.matching(NSPredicate(format: "label CONTAINS %@", "Amount")).firstMatch
        amount.tap()
        amount.typeText("25")
        capture(app, "bills-form")
        app.buttons["Save"].tap()
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "£3,284")).firstMatch.waitForExistence(timeout: 5))
        app.buttons["Change how shared bills are split"].tap()
        XCTAssertTrue(app.navigationBars["Split shared bills"].waitForExistence(timeout: 5))
        app.buttons["Your own split"].tap()
        XCTAssertTrue(app.sliders.firstMatch.waitForExistence(timeout: 5))
        capture(app, "bills-split")
        app.buttons["Cancel"].tap()
        app.buttons["Open all"].tap()
        XCTAssertTrue(app.buttons["Close all"].waitForExistence(timeout: 5))
        capture(app, "bills-open")
    }

    @MainActor
    func testUpkeepCanBeMarkedAsDoneAndUndone() {
        continueAfterFailure = false
        let app = launchDemo()
        let viewAll = app.buttons["View all home upkeep"]
        reveal(viewAll, in: app)
        capture(app, "upkeep-home")
        viewAll.tap()
        XCTAssertTrue(app.navigationBars["Home upkeep"].waitForExistence(timeout: 5))
        capture(app, "upkeep-list")
        let alarms = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Test smoke alarms")).firstMatch
        XCTAssertTrue(alarms.waitForExistence(timeout: 5))
        alarms.tap()
        app.buttons["Mark as done"].tap()
        XCTAssertTrue(app.textFields.matching(NSPredicate(format: "label CONTAINS %@", "Cost")).firstMatch.waitForExistence(timeout: 5))
        capture(app, "upkeep-done-form")
        app.buttons["Save"].tap()
        let undo = app.buttons["Undo Test smoke alarms"]
        XCTAssertTrue(undo.waitForExistence(timeout: 5))
        capture(app, "upkeep-detail")
        undo.tap()
        XCTAssertTrue(undo.waitForNonExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["3 days overdue"].exists)
        app.navigationBars.buttons["BackButton"].tap()
        app.buttons["New upkeep"].tap()
        XCTAssertTrue(app.buttons["Chimney sweep"].waitForExistence(timeout: 5))
        app.buttons["Chimney sweep"].tap()
        capture(app, "upkeep-form")
        app.buttons["Save"].tap()
        XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", "Chimney sweep")).firstMatch.waitForExistence(timeout: 5))
    }
}
