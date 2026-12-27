import XCTest

final class ChoreRemindersUITests: XCTestCase {
    @MainActor
    func testFamilyReminderSettingsShowBothTimesAndTimezone() {
        let app = XCUIApplication()
        app.launch()
        XCTAssertTrue(app.buttons["Try Demo"].waitForExistence(timeout: 10))
        app.buttons["Try Demo"].tap()
        XCTAssertTrue(app.buttons["Open profile"].waitForExistence(timeout: 10))
        app.buttons["Open profile"].tap()
        XCTAssertTrue(app.buttons["Notifications"].waitForExistence(timeout: 5))
        app.buttons["Notifications"].tap()
        XCTAssertTrue(app.navigationBars["Notifications"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.switches["Weekly check-in"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.switches["When someone gives me a goal"].exists)
        let zone = app.staticTexts["Time zone, Europe/London"]
        for _ in 0..<5 where !zone.exists || !zone.isHittable { app.swipeUp() }
        XCTAssertTrue(app.staticTexts["First reminder"].waitForExistence(timeout: 5))
        XCTAssertTrue(app.staticTexts["Second reminder"].exists)
        // The check-in time can still be on screen, so look for both times among the pickers.
        let times = app.buttons.matching(identifier: "Time Picker").allElementsBoundByIndex.map {
            (($0.value as? String) ?? "").split(whereSeparator: \.isWhitespace).joined(separator: " ")
        }
        XCTAssertTrue(times.contains("10:00") || times.contains("10:00 AM"), "\(times)")
        XCTAssertTrue(times.contains("16:30") || times.contains("4:30 PM"), "\(times)")
        XCTAssertTrue(zone.exists)
        XCTAssertTrue(app.switches["Family Reminders"].exists)
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "Chore reminder settings"
        screenshot.lifetime = .keepAlways
        add(screenshot)
    }
    @MainActor
    func testAdminCanComposeFamilyBroadcast() {
        let app = XCUIApplication()
        app.launch()
        XCTAssertTrue(app.buttons["Try Demo"].waitForExistence(timeout: 10))
        app.buttons["Try Demo"].tap()
        selectFamilyTab("More", in: app)
        XCTAssertTrue(app.navigationBars["More"].waitForExistence(timeout: 5))
        let entry = app.buttons["Family message"]
        for _ in 0..<5 where !entry.exists || !entry.isHittable { app.swipeUp() }
        entry.tap()
        XCTAssertTrue(app.navigationBars["Family message"].waitForExistence(timeout: 5))
        let send = app.buttons["Send to Family"]
        XCTAssertFalse(send.isEnabled)
        let field = app.textFields["Family message"].exists ? app.textFields["Family message"] : app.textViews["Family message"]
        field.tap()
        field.typeText("Dinner is ready.")
        XCTAssertTrue(send.isEnabled)
        if let done = app.buttons.matching(identifier: "Done").allElementsBoundByIndex.first(where: \.isHittable) { done.tap() }
        if !send.isHittable { app.swipeUp() }
        send.tap()
        XCTAssertTrue(app.staticTexts["No family iPhones have notifications enabled."].waitForExistence(timeout: 5))
        let screenshot = XCTAttachment(screenshot: app.screenshot())
        screenshot.name = "Family broadcast result"
        screenshot.lifetime = .keepAlways
        add(screenshot)
    }

}
