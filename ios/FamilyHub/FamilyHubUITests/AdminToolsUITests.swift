import XCTest

final class AdminToolsUITests: XCTestCase {
    @MainActor
    func testAdminCanManageCalendarFeedsAndCreateBackup() {
        let app = launchDemo()
        XCTAssertTrue(app.buttons["Open profile"].waitForExistence(timeout: 10))
        app.buttons["Open profile"].tap()

        let calendarSettings = app.buttons["Calendar feeds settings"]
        reveal(calendarSettings, in: app)
        calendarSettings.tap()
        XCTAssertTrue(app.navigationBars["Calendars"].waitForExistence(timeout: 5))

        app.buttons["Add Calendar"].tap()
        let name = app.textFields["Calendar name"]
        XCTAssertTrue(name.waitForExistence(timeout: 5))
        name.tap()
        name.typeText("School")
        let url = app.textFields["Calendar URL"]
        url.tap()
        url.typeText("https://example.com/school.ics")
        app.buttons["Add"].tap()
        XCTAssertTrue(app.staticTexts["School"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH %@", "Refresh calendar")).firstMatch.exists)

        app.navigationBars.buttons.element(boundBy: 0).tap()
        openServerSettings(in: app)
        let backupSettings = app.buttons["Database backup settings"]
        reveal(backupSettings, in: app)
        backupSettings.tap()
        XCTAssertTrue(app.navigationBars["Database Backup"].waitForExistence(timeout: 5))
        app.buttons["Create Database Backup"].tap()
        XCTAssertTrue(app.buttons["Save Database Backup"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.buttons["Choose Database Backup"].exists)
    }

    @MainActor
    func testMemberCannotSeeAdminCalendarOrBackupSettings() {
        let app = launchDemo(arguments: ["-demo-member"])
        XCTAssertTrue(app.buttons["Open profile"].waitForExistence(timeout: 10))
        app.buttons["Open profile"].tap()
        XCTAssertTrue(app.buttons["Server and data"].waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Calendar feeds settings"].exists)
        openServerSettings(in: app)
        XCTAssertTrue(app.buttons["Server configuration"].exists)
        XCTAssertFalse(app.buttons["API Tokens"].exists)
        XCTAssertFalse(app.buttons["Database backup settings"].exists)
    }
}
