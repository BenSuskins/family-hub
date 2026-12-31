import Foundation
import AppIntents
import WidgetKit
import FamilyHubKit

/// Puts something that is running low on the shopping list, from the widget. Hidden from Shortcuts
/// because it takes raw identifiers.
struct AddLowStockIntent: AppIntent {
    nonisolated static var title: LocalizedStringResource { "Add Low Stock to Shopping" }
    nonisolated static var description: IntentDescription {
        IntentDescription("Adds an item from the Low stock widget to the shopping list.")
    }
    nonisolated static var isDiscoverable: Bool { false }

    @Parameter(title: "Item")
    var itemID: String

    @Parameter(title: "Name")
    var name: String

    init() {}

    init(itemID: String, name: String) {
        self.itemID = itemID
        self.name = name
    }

    func perform() async throws -> some IntentResult {
        guard let client = await WidgetEnvironment.client() else { return .result() }
        try await HubWidgetSync.addToList(itemID: itemID) {
            WidgetCenter.shared.reloadTimelines(ofKind: HubWidgetSource.lowStock.kind)
        } send: {
            try await client.addShopping(name: name, inventoryItemID: itemID)
        }
        WidgetCenter.shared.reloadTimelines(ofKind: HubWidgetSource.shopping.kind)
        return .result()
    }
}
