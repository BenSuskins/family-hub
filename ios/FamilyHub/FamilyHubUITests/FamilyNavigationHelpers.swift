import XCTest

@MainActor
func selectFamilyTab(_ name: String, in app: XCUIApplication) {
    let title = name
    let native = app.tabBars.buttons[title]
    if native.exists && native.isHittable { native.tap(); return }
    if let button = app.buttons.matching(NSPredicate(format: "label == %@", title)).allElementsBoundByIndex.first(where: { $0.isHittable }) {
        button.tap(); return
    }
    let sidebar = app.buttons["ToggleSidebar"]
    if sidebar.exists && sidebar.isHittable { sidebar.tap() }
    let accessibleItems = app.descendants(matching: .any).matching(NSPredicate(format: "label == %@", title))
    if let item = accessibleItems.allElementsBoundByIndex.first(where: { $0.isHittable }) {
        item.tap()
        return
    }
    app.collectionViews.staticTexts[title].tap()
}

@MainActor
func openShoppingListIfNeeded(in app: XCUIApplication) {
    if !app.navigationBars["Shopping List"].exists && !app.textFields["Item name"].exists {
        let link = app.buttons.matching(NSPredicate(format: "label BEGINSWITH %@", "Shopping list")).firstMatch
        XCTAssertTrue(link.waitForExistence(timeout: 5))
        link.tap()
    }
}

@MainActor
func openChoresSettings(in app: XCUIApplication) {
    selectFamilyTab("Today", in: app)
    let profile = app.buttons["Open profile"]
    XCTAssertTrue(profile.waitForExistence(timeout: 5))
    profile.tap()
    let chores = app.buttons["Chores settings"]
    XCTAssertTrue(app.navigationBars["Settings"].waitForExistence(timeout: 5))
    // Large text pushes this row off the first screen.
    for _ in 0..<8 where !chores.exists || !chores.isHittable { app.swipeUp() }
    XCTAssertTrue(chores.exists)
    chores.tap()
    XCTAssertTrue(app.navigationBars["Chores"].waitForExistence(timeout: 5))
}

@MainActor
func closeChoresSettings(in app: XCUIApplication) {
    app.navigationBars.buttons.element(boundBy: 0).tap()
    app.buttons["Done"].tap()
}
