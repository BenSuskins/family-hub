import SwiftUI
import FamilyHubKit

/// The features without their own tab. Add a row here for each new one.
struct MoreView: View {
    let apiClient: any APIClientProtocol
    let shopping: ShoppingViewModel
    let bills: BillsViewModel
    let upkeep: UpkeepViewModel
    @State private var inventory: InventoryViewModel
    @State private var isAdmin = false
    @Environment(\.scenePhase) private var scenePhase

    init(apiClient: any APIClientProtocol, shopping: ShoppingViewModel, bills: BillsViewModel, upkeep: UpkeepViewModel) {
        self.apiClient = apiClient
        self.shopping = shopping
        self.bills = bills
        self.upkeep = upkeep
        _inventory = State(wrappedValue: InventoryViewModel(apiClient: apiClient))
    }

    var body: some View {
        List {
            Section {
                Text("Shopping, stock, chores, bills and more.").foregroundStyle(AppTheme.secondary)
                    .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0))
            }.listRowBackground(Color.clear)
            householdSection
            moneySection
            if isAdmin { familySection }
        }
        .listStyle(.insetGrouped)
        .appListStyle()
        .navigationTitle("More")
        .refreshable { await load() }
        .errorAlert($inventory.actionError)
        .task { await load() }
        .onReceive(NotificationCenter.default.publisher(for: .familyHubIntentChanged)) { _ in Task { await load() } }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await load() } } }
    }

    private var householdSection: some View {
        Section("Household") {
            NavigationLink(value: MoreDestination.shopping) {
                FeatureEntryLabel(title: "Shopping list", subtitle: shoppingSummary, systemImage: "cart")
            }
            .accessibilityLabel("Shopping list")
            .accessibilityHint(shoppingSummary)
            NavigationLink(value: MoreDestination.inventory) {
                FeatureEntryLabel(title: "Inventory", subtitle: inventorySummary, systemImage: "cabinet")
            }
            .accessibilityLabel("Inventory")
            .accessibilityHint(inventorySummary)
            NavigationLink(value: MoreDestination.chores) {
                FeatureEntryLabel(title: "Chores", subtitle: "Set up chores and repeat rules", systemImage: "checklist")
            }
            .accessibilityIdentifier("Open chores")
            NavigationLink(value: MoreDestination.upkeep) {
                FeatureEntryLabel(title: "Home upkeep", subtitle: upkeep.summary, systemImage: "wrench.and.screwdriver")
            }
            .accessibilityLabel("Home upkeep")
            .accessibilityHint(upkeep.summary)
        }
        .listRowBackground(AppTheme.surface)
    }

    private var moneySection: some View {
        Section("Money") {
            NavigationLink(value: MoreDestination.bills) {
                FeatureEntryLabel(title: "Bills", subtitle: bills.summary, systemImage: "sterlingsign")
            }
            .accessibilityLabel("Bills")
            .accessibilityHint(bills.summary)
        }
        .listRowBackground(AppTheme.surface)
    }

    private var familySection: some View {
        Section("Family") {
            NavigationLink(value: MoreDestination.familyMessage) {
                FeatureEntryLabel(title: "Send family message", subtitle: "Message all registered iPhones", systemImage: "megaphone")
            }
            .accessibilityIdentifier("Family message")
        }
        .listRowBackground(AppTheme.surface)
    }

    private var shoppingSummary: String {
        if shopping.canEdit || shopping.capturedAt != nil { return "\(shopping.remainingCount) to buy" }
        return shopping.hasAttemptedLoad ? "Shopping list unavailable" : "Loading shopping list"
    }

    private var inventorySummary: String {
        switch inventory.state {
        case .idle, .loading: return "Checking stock…"
        case .failed: return "Stock unavailable"
        case .loaded:
            let count = inventory.totalRunningLow
            if inventory.areas.isEmpty { return "Track stock around your home" }
            return count == 0 ? "All items in stock" : "\(count) \(count == 1 ? "item" : "items") running low"
        }
    }

    private func load() async {
        async let shoppingLoad: Void = shopping.load()
        async let inventoryLoad: Void = inventory.load()
        async let billsLoad: Void = bills.load()
        async let upkeepLoad: Void = upkeep.load()
        // Keep the last known role when the request fails.
        if let user = try? await apiClient.fetchMe() { isAdmin = user.isAdmin }
        _ = await (shoppingLoad, inventoryLoad, billsLoad, upkeepLoad)
    }
}
