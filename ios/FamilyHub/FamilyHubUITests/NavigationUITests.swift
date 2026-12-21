import XCTest

final class NavigationUITests: XCTestCase {
    @MainActor
    func testTaskGroupsKeepTheirDestinations() {
        let app = XCUIApplication()
        app.launch()
        XCTAssertTrue(app.buttons["Try Demo"].waitForExistence(timeout: 10))
        app.buttons["Try Demo"].tap()

        XCTAssertTrue(app.buttons["Today"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.tabBars.buttons["Chores"].exists)
        openChoresSettings(in: app)
        closeChoresSettings(in: app)
        selectFamilyTab("Goals", in: app)
        XCTAssertTrue(app.navigationBars["Goals"].waitForExistence(timeout: 5))
        let addRun = app.buttons["Add 1 to Go for a run"]
        XCTAssertTrue(addRun.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Goal notifications"].exists)
        addRun.tap()
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "2 of 3 runs")).firstMatch.waitForExistence(timeout: 5))
        selectFamilyTab("Food", in: app)
        XCTAssertTrue(app.staticTexts["Meal plan"].waitForExistence(timeout: 5))
        app.buttons["Recipes"].tap()
        XCTAssertTrue(app.navigationBars["Recipes"].waitForExistence(timeout: 5))
        selectFamilyTab("Household", in: app)
        XCTAssertTrue(app.navigationBars["Household"].waitForExistence(timeout: 5))
        app.buttons["Inventory"].tap()
        XCTAssertTrue(app.navigationBars["Inventory"].waitForExistence(timeout: 5))
        selectFamilyTab("Food", in: app)
        XCTAssertTrue(app.navigationBars["Recipes"].waitForExistence(timeout: 5))
        selectFamilyTab("Household", in: app)
        XCTAssertTrue(app.navigationBars["Inventory"].waitForExistence(timeout: 5))
    }
}
