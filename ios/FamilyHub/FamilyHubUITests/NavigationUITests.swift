import XCTest

final class NavigationUITests: XCTestCase {
    @MainActor
    func testTaskGroupsKeepTheirDestinations() {
        let app = XCUIApplication()
        app.launch()
        XCTAssertTrue(app.buttons["Try Demo"].waitForExistence(timeout: 10))
        app.buttons["Try Demo"].tap()

        XCTAssertTrue(app.buttons["Home"].waitForExistence(timeout: 10))
        XCTAssertFalse(app.tabBars.buttons["Chores"].exists)
        openChores(in: app)
        closeChores(in: app)
        selectFamilyTab("Goals", in: app)
        XCTAssertTrue(app.navigationBars["Goals"].waitForExistence(timeout: 5))
        let addRun = app.buttons["Add 1 to Go for a run"]
        XCTAssertTrue(addRun.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Goal notifications"].exists)
        addRun.tap()
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "2 of 3 runs")).firstMatch.waitForExistence(timeout: 5))
        openGoalScreens(in: app)
        selectFamilyTab("Food", in: app)
        XCTAssertTrue(app.staticTexts["Meal plan"].waitForExistence(timeout: 5))
        app.buttons["Recipes"].tap()
        XCTAssertTrue(app.navigationBars["Recipes"].waitForExistence(timeout: 5))
        selectFamilyTab("More", in: app)
        XCTAssertTrue(app.navigationBars["More"].waitForExistence(timeout: 5))
        openShoppingListIfNeeded(in: app)
        XCTAssertTrue(app.navigationBars["Shopping List"].waitForExistence(timeout: 5))
        app.navigationBars.buttons.element(boundBy: 0).tap()
        app.buttons["Inventory"].tap()
        XCTAssertTrue(app.navigationBars["Inventory"].waitForExistence(timeout: 5))
        selectFamilyTab("Food", in: app)
        XCTAssertTrue(app.navigationBars["Recipes"].waitForExistence(timeout: 5))
        selectFamilyTab("More", in: app)
        XCTAssertTrue(app.navigationBars["Inventory"].waitForExistence(timeout: 5))
        openTodayGoal(in: app)
    }

    @MainActor
    private func openTodayGoal(in app: XCUIApplication) {
        selectFamilyTab("Home", in: app)
        let run = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Go for a run")).firstMatch
        for _ in 0..<5 where !run.exists || !run.isHittable { app.swipeUp() }
        XCTAssertTrue(run.waitForExistence(timeout: 5))
        run.tap()
        XCTAssertTrue(app.navigationBars["Go for a run"].waitForExistence(timeout: 5))
    }

    @MainActor
    private func openGoalScreens(in app: XCUIApplication) {
        XCTAssertFalse(app.buttons["Plant another goal"].exists)
        app.buttons["New Goal"].tap()
        XCTAssertTrue(app.navigationBars["New Goal"].waitForExistence(timeout: 5))
        let tulip = app.buttons["Tulip"]
        XCTAssertTrue(tulip.waitForExistence(timeout: 5))
        tulip.tap()
        XCTAssertTrue(tulip.isSelected)
        app.buttons["Cancel"].tap()

        let checkIn = app.buttons["Start goals check-in"]
        XCTAssertTrue(checkIn.waitForExistence(timeout: 5))
        checkIn.tap()
        XCTAssertTrue(app.staticTexts["Go for a run"].waitForExistence(timeout: 5))
        app.buttons["Skip for now"].tap()
        XCTAssertTrue(app.staticTexts["Redecorate the spare room"].waitForExistence(timeout: 5))
        app.buttons["Finish"].tap()
        XCTAssertTrue(app.staticTexts["All checked in"].waitForExistence(timeout: 5))
        app.buttons["Close"].tap()

        let wins = app.buttons["Goal wins"]
        XCTAssertTrue(checkIn.waitForExistence(timeout: 5))
        if !wins.exists || !wins.isHittable { app.swipeUp() }
        XCTAssertTrue(wins.waitForExistence(timeout: 5))
        wins.tap()
        XCTAssertTrue(app.navigationBars["Wins"].waitForExistence(timeout: 5))
        app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Hit 6 times")).firstMatch.tap()
        XCTAssertTrue(app.buttons["Edit"].waitForExistence(timeout: 5))
    }
}
