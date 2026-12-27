import XCTest

let largestTextArguments = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]

@MainActor
func launchDemo(arguments: [String] = [], largeText: Bool = false) -> XCUIApplication {
    let app = XCUIApplication()
    app.launchArguments = arguments + (largeText ? largestTextArguments : [])
    app.launch()
    let demo = app.buttons["Try Demo"]
    XCTAssertTrue(demo.waitForExistence(timeout: 10))
    reveal(demo, in: app)
    demo.tap()
    return app
}

/// Scrolls until the element is clear of the navigation and tab bars, or can move no further.
@MainActor
func reveal(_ element: XCUIElement, in app: XCUIApplication, towardTop: Bool = false) {
    _ = element.waitForExistence(timeout: 3)
    var scrollTowardTop = towardTop
    var previousFrame = CGRect.null
    for _ in 0..<20 {
        if element.exists {
            let frame = element.frame
            let tabBar = app.tabBars.firstMatch
            // The last bar belongs to the sheet when one is open.
            let top = app.navigationBars.allElementsBoundByIndex.last?.frame.maxY ?? 0
            let bottom = tabBar.exists ? tabBar.frame.minY : app.windows.firstMatch.frame.maxY
            let isClear = frame.midY > top && frame.midY < bottom
            if element.isHittable && (isClear || frame == previousFrame) { return }
            if !isClear { scrollTowardTop = frame.midY <= top }
            previousFrame = frame
        }
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: scrollTowardTop ? 0.4 : 0.7))
        let end = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: scrollTowardTop ? 0.7 : 0.4))
        start.press(forDuration: 0.1, thenDragTo: end)
    }
    XCTAssertTrue(element.exists)
}

extension XCTestCase {
    @MainActor
    func capture(_ app: XCUIApplication, _ name: String) {
        // Lets animations finish.
        Thread.sleep(forTimeInterval: 0.4)
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}

@MainActor
func selectFamilyTab(_ title: String, in app: XCUIApplication) {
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
    reveal(entry, in: app)
    entry.tap()
    XCTAssertTrue(app.navigationBars["Server and data"].waitForExistence(timeout: 5))
}

@MainActor
func openChores(in app: XCUIApplication) {
    selectFamilyTab("More", in: app)
    let chores = app.buttons["Open chores"]
    XCTAssertTrue(app.navigationBars["More"].waitForExistence(timeout: 5))
    reveal(chores, in: app)
    chores.tap()
    XCTAssertTrue(app.navigationBars["Chores"].waitForExistence(timeout: 5))
}

@MainActor
func closeChores(in app: XCUIApplication) {
    app.navigationBars.buttons.element(boundBy: 0).tap()
    selectFamilyTab("Home", in: app)
}
