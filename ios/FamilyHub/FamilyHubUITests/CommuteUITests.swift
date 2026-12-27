import XCTest

final class CommuteUITests: XCTestCase {
    @MainActor
    func testCommuteSettingsAndHomeOnlyProfileButton() {
        continueAfterFailure = false
        let app = launchDemo(arguments: ["-demo-commute"])
        XCTAssertTrue(app.buttons["Open profile"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["To work"].waitForExistence(timeout: 5))
        capture(app, "commute-today")
        app.swipeUp()
        capture(app, "commute-trains")
        app.swipeDown()
        app.buttons["Open profile"].tap()
        app.buttons["Commute settings"].tap()
        let enabled = app.switches["commute-to_work-enabled"]
        XCTAssertTrue(enabled.waitForExistence(timeout: 5))
        XCTAssertEqual(enabled.value as? String, "1")
        capture(app, "commute-settings")
        enabled.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        XCTAssertEqual(enabled.value as? String, "0")
        app.buttons["Save"].tap()
        XCTAssertTrue(app.staticTexts["Settings saved to this display."].waitForExistence(timeout: 5))
        app.navigationBars.buttons["BackButton"].tap()
        app.buttons["Done"].tap()
        XCTAssertTrue(app.staticTexts["To work"].waitForNonExistence(timeout: 5))
        for tab in ["Calendar", "Food", "Goals", "More"] {
            selectFamilyTab(tab, in: app)
            XCTAssertFalse(app.buttons["Open profile"].exists, "Only Home exposes Settings")
        }
        selectFamilyTab("Home", in: app)
        XCTAssertTrue(app.buttons["Open profile"].exists)
    }

    @MainActor
    func testCommuteAtAccessibilityTextSize() {
        continueAfterFailure = false
        let app = launchDemo(arguments: ["-demo-commute"], largeText: true)
        XCTAssertTrue(app.staticTexts["To work"].waitForExistence(timeout: 5))
        let train = app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS[c] %@", "expected departure")).firstMatch
        XCTAssertTrue(train.waitForExistence(timeout: 5))
        reveal(train, in: app)
        XCTAssertTrue(train.isHittable)
        XCTAssertLessThanOrEqual(train.frame.maxX, app.windows.firstMatch.frame.maxX)
        capture(app, "commute-large-text")
        app.buttons["Open profile"].tap()
        let settings = app.buttons["Commute settings"]
        reveal(settings, in: app)
        settings.tap()
        XCTAssertTrue(app.navigationBars["Commute"].waitForExistence(timeout: 5))
        // At this size the station fields fill the screen, and the form only creates rows near it.
        let enabled = app.switches["commute-to_work-enabled"]
        reveal(enabled, in: app)
        capture(app, "commute-large-settings")
    }
}
