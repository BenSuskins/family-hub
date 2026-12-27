import XCTest

final class ChoreSetupUITests: XCTestCase {
    @MainActor
    func testTasksShowsSetupAndHomeShowsActions() {
        inspectChores(largeText: false)
    }

    @MainActor
    func testChoresWithAccessibilityText() {
        inspectChores(largeText: true)
    }

    @MainActor
    private func inspectChores(largeText: Bool) {
        continueAfterFailure = false
        let app = launchDemo(largeText: largeText)
        openChores(in: app)
        reveal(app.staticTexts["Chore rules"], in: app)
        XCTAssertTrue(app.staticTexts["Chore rules"].waitForExistence(timeout: 5))
        let vacuum = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Vacuum living room")).firstMatch
        reveal(vacuum, in: app)
        XCTAssertTrue(vacuum.waitForExistence(timeout: 5))
        // Home stays loaded in its own tab, so look only in the chore list.
        let setupList = app.collectionViews.containing(NSPredicate(format: "label BEGINSWITH %@", "Vacuum living room")).firstMatch
        XCTAssertTrue(setupList.exists)
        XCTAssertFalse(setupList.buttons["Complete Vacuum living room"].exists)
        capture(app, "chore-setup-list")
        vacuum.tap()
        let edit = app.buttons["Edit Chore"]
        reveal(edit, in: app)
        XCTAssertTrue(edit.exists)
        capture(app, "chore-setup-detail")
        edit.tap()
        XCTAssertTrue(app.navigationBars["Edit Chore"].waitForExistence(timeout: 5))
        app.buttons["Cancel"].tap()
        app.navigationBars.buttons.element(boundBy: 0).tap()
        closeChores(in: app)
        let complete = app.buttons["Complete Vacuum living room"]
        reveal(complete, in: app)
        XCTAssertTrue(complete.exists)
        capture(app, "home-chores")
        app.buttons["Actions for Vacuum living room"].tap()
        app.buttons["Skip this task"].tap()
        app.buttons["Skip task"].tap()
        XCTAssertTrue(complete.waitForNonExistence(timeout: 5))
    }
}
