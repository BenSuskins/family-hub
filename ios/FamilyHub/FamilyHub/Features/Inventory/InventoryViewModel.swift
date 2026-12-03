import Foundation
import Observation
import FamilyHubKit

@Observable
@MainActor
final class InventoryViewModel: @MainActor MutableListViewModel {
    var state: ViewState<[InventoryArea]> = .idle
    var actionError: APIError?
    private var isLoading = false
    private var stockRevision = 0
    private var pendingStock: [String: InventoryItem] = [:]
    private var savingStock: Set<String> = []

    private let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    var shoppingMessage: String?
    func addToShopping(_ item: InventoryItem) async {
        do {
            _ = try await apiClient.addShopping(name: item.name, inventoryItemID: item.id)
            shoppingMessage = "Added \(item.name) to the shopping list."
        } catch { actionError = .from(error) }
    }

    // MARK: - Derived

    var areas: [InventoryArea] {
        guard case .loaded(let areas) = state else { return [] }
        return areas
    }

    /// Every low item across all areas, each carrying its area for display and
    /// navigation — backs the home screen's "Running low" rollup.
    var runningLow: [RunningLowItem] {
        areas.flatMap { area in
            area.lowItems.map { RunningLowItem(area: area, item: $0) }
        }
    }

    var totalRunningLow: Int { runningLow.count }

    /// The current snapshot of an area by id (so detail screens reflect edits).
    func area(id: String) -> InventoryArea? {
        areas.first { $0.id == id }
    }

    // MARK: - Loading

    func load() async {
        guard !isLoading, savingStock.isEmpty else { return }
        isLoading = true
        let revision = stockRevision
        let hasLoadedAreas: Bool
        if case .loaded = state { hasLoadedAreas = true } else { hasLoadedAreas = false }
        if !hasLoadedAreas { state = .loading }
        defer { isLoading = false }
        do {
            let areas = try await apiClient.fetchInventory()
            guard !Task.isCancelled, revision == stockRevision else { return }
            state = .loaded(areas)
        } catch {
            if hasLoadedAreas {
                actionError = .from(error)
            } else {
                state = .failed(.from(error))
            }
        }
    }

    // MARK: - Area mutations

    func createArea(_ request: AreaRequest) async -> InventoryArea? {
        await performMutation { try await apiClient.createArea(request) } applying: { created, areas in
            areas.append(created)
            areas.sort { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        }
    }

    func updateArea(id: String, _ request: AreaRequest) async -> InventoryArea? {
        await performMutation { try await apiClient.updateArea(id: id, request) } applying: { updated, areas in
            if let index = areas.firstIndex(where: { $0.id == id }) {
                areas[index] = updated
            }
            areas.sort { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        }
    }

    func deleteArea(id: String) async -> Bool {
        await performDeletion { try await apiClient.deleteArea(id: id) } applying: { areas in
            areas.removeAll { $0.id == id }
        }
    }

    // MARK: - Item mutations

    func createItem(areaID: String, _ request: ItemRequest) async -> InventoryItem? {
        do {
            let created = try await apiClient.createItem(areaID: areaID, request)
            mutateLoaded { Self.upsertItem(created, in: areaID, areas: &$0) }
            return created
        } catch {
            actionError = .from(error)
            return nil
        }
    }

    func updateItem(areaID: String, id: String, _ request: ItemRequest) async -> InventoryItem? {
        do {
            let updated = try await apiClient.updateItem(id: id, request)
            mutateLoaded { Self.upsertItem(updated, in: areaID, areas: &$0) }
            return updated
        } catch {
            actionError = .from(error)
            return nil
        }
    }

    func deleteItem(areaID: String, id: String) async -> Bool {
        await performDeletion { try await apiClient.deleteItem(id: id) } applying: { areas in
            guard let index = areas.firstIndex(where: { $0.id == areaID }) else { return }
            let items = areas[index].items.filter { $0.id != id }
            areas[index] = Self.replacingItems(areas[index], items)
        }
    }

    /// Step an item's quantity by `delta`. Applies the change locally first so the
    /// stepper feels instant, then persists; on failure the local value is
    /// reverted and `actionError` surfaced.
    func adjustQuantity(item: InventoryItem, by delta: Int) async {
        guard let item = area(id: item.areaID)?.items.first(where: { $0.id == item.id }) else { return }
        let target = item.adjusting(by: delta)
        if target.quantity == item.quantity { return } // already clamped at 0
        await persistOptimistically(target, previous: item)
    }

    /// Set a level item's fill percentage, optimistically and then persisted.
    func adjustLevel(item: InventoryItem, by delta: Int) async {
        guard let current = area(id: item.areaID)?.items.first(where: { $0.id == item.id }) else { return }
        await setLevel(item: current, to: current.level + delta)
    }

    func setLevel(item: InventoryItem, to newLevel: Int) async {
        let target = item.withLevel(newLevel)
        if target.level == item.level { return }
        await persistOptimistically(target, previous: item)
    }

    /// Apply `target` locally so the control feels instant, persist it, then
    /// revert to `previous` and surface `actionError` if the save fails.
    private func persistOptimistically(_ target: InventoryItem, previous: InventoryItem) async {
        stockRevision += 1
        pendingStock[target.id] = target
        mutateLoaded { Self.upsertItem(target, in: target.areaID, areas: &$0) }
        guard savingStock.insert(target.id).inserted else { return }
        defer { savingStock.remove(target.id) }

        var confirmed = previous
        while let next = pendingStock.removeValue(forKey: target.id) {
            do {
                confirmed = try await apiClient.updateItem(id: next.id, next.asRequest)
            } catch {
                actionError = .from(error)
            }
            if pendingStock[target.id] == nil {
                mutateLoaded { Self.upsertItem(confirmed, in: confirmed.areaID, areas: &$0) }
            }
        }
    }

    // MARK: - Helpers

    private static func upsertItem(_ item: InventoryItem, in areaID: String, areas: inout [InventoryArea]) {
        guard let index = areas.firstIndex(where: { $0.id == areaID }) else { return }
        var items = areas[index].items
        if let i = items.firstIndex(where: { $0.id == item.id }) {
            items[i] = item
        } else {
            items.append(item)
            items.sort { $0.name.localizedCaseInsensitiveCompare($1.name) == .orderedAscending }
        }
        areas[index] = replacingItems(areas[index], items)
    }

    private static func replacingItems(_ area: InventoryArea, _ items: [InventoryItem]) -> InventoryArea {
        InventoryArea(id: area.id, name: area.name, icon: area.icon, tint: area.tint, items: items)
    }
}
