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

/// Opens Server and data from the Settings screen.
@MainActor
func openServerSettings(in app: XCUIApplication) {
    let entry = app.buttons["Server and data"]
    _ = entry.waitForExistence(timeout: 5)
    for _ in 0..<12 where !entry.exists || !entry.isHittable { app.swipeUp() }
    XCTAssertTrue(entry.exists)
    entry.tap()
    XCTAssertTrue(app.navigationBars["Server and data"].waitForExistence(timeout: 5))
}

@MainActor
func openChores(in app: XCUIApplication) {
    selectFamilyTab("More", in: app)
    let chores = app.buttons["Open chores"]
    XCTAssertTrue(app.navigationBars["More"].waitForExistence(timeout: 5))
    // Large text pushes this row off the first screen.
    for _ in 0..<8 where !chores.exists || !chores.isHittable { app.swipeUp() }
    XCTAssertTrue(chores.exists)
    chores.tap()
    XCTAssertTrue(app.navigationBars["Chores"].waitForExistence(timeout: 5))
}

@MainActor
func closeChores(in app: XCUIApplication) {
    app.navigationBars.buttons.element(boundBy: 0).tap()
    selectFamilyTab("Home", in: app)
}
