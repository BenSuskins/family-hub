import Foundation
import AppIntents
import WidgetKit
import FamilyHubKit

/// Ticks an item off the shopping list from the widget. Hidden from Shortcuts
/// because it takes raw identifiers.
struct BuyShoppingItemIntent: AppIntent {
    nonisolated static var title: LocalizedStringResource { "Tick Off Shopping" }
    nonisolated static var description: IntentDescription {
        IntentDescription("Ticks an item off from the Shopping widget.")
    }
    nonisolated static var isDiscoverable: Bool { false }

    @Parameter(title: "Item")
    var itemID: String

    /// The server refuses the tick if someone has changed the item since.
    @Parameter(title: "Version")
    var version: Int

    init() {}

    init(itemID: String, version: Int) {
        self.itemID = itemID
        self.version = version
    }

    func perform() async throws -> some IntentResult {
        guard let client = await WidgetEnvironment.client() else { return .result() }
        try await HubWidgetSync.buy(itemID: itemID, version: version) {
            WidgetCenter.shared.reloadTimelines(ofKind: HubWidgetSource.shopping.kind)
        } send: { change in
            try await client.updateShopping(id: itemID, change: change)
        }
        return .result()
    }
}
