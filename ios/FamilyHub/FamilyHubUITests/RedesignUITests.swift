import XCTest
import UIKit

final class RedesignUITests: XCTestCase {
    @MainActor
    func testShoppingRenameStaysInlineAndPurchaseCanBeUndoneBeforeItHides() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launch()
        app.buttons["Try Demo"].tap()
        capture(app, "small-today")
        selectFamilyTab("Household", in: app)
        capture(app, "small-household")
        openShoppingListIfNeeded(in: app)
        let renameMilk = app.buttons["Rename Milk"]
        XCTAssertTrue(renameMilk.waitForExistence(timeout: 5))
        renameMilk.tap()
        let field = app.textFields["Rename item inline"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        XCTAssertTrue(app.navigationBars["Shopping List"].exists)
        let save = app.buttons["Save item name"]
        XCTAssertTrue(save.waitForExistence(timeout: 5))
        field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4))
        XCTAssertFalse(save.isEnabled)
        field.typeText("Oat milk")
        app.staticTexts.matching(NSPredicate(format: "label ENDSWITH %@", "to buy")).firstMatch.tap()
        XCTAssertTrue(app.keyboards.firstMatch.waitForNonExistence(timeout: 2))
        XCTAssertTrue(field.exists)
        XCTAssertEqual(field.value as? String, "Oat milk")
        XCTAssertTrue(save.isHittable)
        XCTAssertTrue(save.isEnabled)
        capture(app, "small-shopping-inline")
        save.tap()
        let purchase = app.buttons["Purchase Oat milk"]
        XCTAssertTrue(purchase.waitForExistence(timeout: 5))
        purchase.tap()
        XCTAssertTrue(app.buttons["Undo"].waitForExistence(timeout: 2))
        XCTAssertFalse(app.staticTexts["Purchased"].exists)
        capture(app, "small-shopping-undo")
        app.buttons["Undo"].tap()
        XCTAssertTrue(purchase.waitForExistence(timeout: 5))
        purchase.tap()
        XCTAssertTrue(app.buttons["Restore Oat milk"].waitForNonExistence(timeout: 8))
        capture(app, "small-shopping-hidden")
        XCTAssertFalse(app.buttons["Rename Oat milk"].exists)
        XCTAssertFalse(app.navigationBars["Restock inventory"].exists)
    }
    @MainActor
    func testShoppingRenameCanBeCancelledAtLargestText() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        let demo = app.buttons["Try Demo"]
        reveal(demo, in: app)
        demo.tap()
        selectFamilyTab("Household", in: app)
        openShoppingListIfNeeded(in: app)
        let rename = app.buttons["Rename Milk"]
        reveal(rename, in: app)
        XCTAssertTrue(rename.isHittable)
        rename.tap()
        let field = app.textFields["Rename item inline"]
        XCTAssertTrue(field.waitForExistence(timeout: 5))
        field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 4) + "Oat milk")
        app.staticTexts.matching(NSPredicate(format: "label ENDSWITH %@", "to buy")).firstMatch.tap()
        XCTAssertTrue(app.keyboards.firstMatch.waitForNonExistence(timeout: 2))
        let save = app.buttons["Save item name"]
        let cancel = app.buttons["Cancel"]
        reveal(save, in: app)
        XCTAssertTrue(save.isHittable)
        XCTAssertTrue(cancel.isHittable)
        XCTAssertGreaterThanOrEqual(save.frame.height, 44)
        XCTAssertGreaterThanOrEqual(cancel.frame.height, 44)
        XCTAssertLessThanOrEqual(cancel.frame.maxY, save.frame.minY)
        capture(app, "large-shopping-rename")
        cancel.tap()
        XCTAssertTrue(rename.waitForExistence(timeout: 5))
        XCTAssertFalse(app.buttons["Rename Oat milk"].exists)
    }

    @MainActor
    func testCookingAndEmptyTokensRemainReadableAtLargestText() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-UIPreferredContentSizeCategoryName", "UICTContentSizeCategoryAccessibilityXXXL"]
        app.launch()
        reveal(app.buttons["Try Demo"], in: app)
        app.buttons["Try Demo"].tap()
        app.buttons["Open profile"].tap()
        reveal(app.buttons["API Tokens"], in: app)
        app.buttons["API Tokens"].tap()
        let emptyState = app.cells.containing(.staticText, identifier: "No Tokens").firstMatch
        reveal(emptyState, in: app)
        XCTAssertTrue(emptyState.exists)
        capture(app, "large-tokens-empty")
        app.navigationBars.buttons["BackButton"].tap()
        app.buttons["Done"].tap()
        selectFamilyTab("Food", in: app)
        reveal(app.buttons["Recipes"], in: app)
        app.buttons["Recipes"].tap()
        let recipe = app.buttons.matching(NSPredicate(format: "label CONTAINS %@", "Chicken Stir Fry")).firstMatch
        reveal(recipe, in: app)
        recipe.tap()
        reveal(app.buttons["Start cooking"], in: app)
        app.buttons["Start cooking"].tap()
        app.buttons["Start step 1"].tap()
        XCTAssertGreaterThanOrEqual(app.buttons["Ingredients"].frame.width, 280)
        XCTAssertGreaterThanOrEqual(app.buttons["Previous step"].frame.width, 280)
        capture(app, "large-cook-actions")
        app.buttons["Close"].tap()
        selectFamilyTab("Household", in: app)
        reveal(app.buttons["Inventory"], in: app)
        app.buttons["Inventory"].tap()
        let areaName = app.staticTexts["Laundry cupboard"].firstMatch
        reveal(areaName, in: app)
        XCTAssertGreaterThanOrEqual(areaName.frame.width, 200)
        capture(app, "large-inventory-rows")
    }

    @MainActor
    private func reveal(_ element: XCUIElement, in app: XCUIApplication) {
        _ = element.waitForExistence(timeout: 3)
        for _ in 0..<12 {
            if element.exists && element.isHittable { return }
            app.swipeUp()
        }
        XCTAssertTrue(element.exists)
    }

    @MainActor
    private func capture(_ app: XCUIApplication, _ name: String) {
        Thread.sleep(forTimeInterval: 0.4)
        let attachment = XCTAttachment(screenshot: app.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
