import Foundation
import Observation
import FamilyHubKit

@Observable
@MainActor
final class ChoresViewModel {
    var state: ViewState<[ChoreDefinition]> = .idle
    var actionError: APIError?
    var refreshError: APIError?
    var snapshotMetadata: SnapshotMetadata?
    var users: [String: User] = [:]
    var categories: [ChoreCategory] = []
    var showInactive = false
    private(set) var loadedFilter: Bool?
    private var loadID = UUID()
    private let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    func definition(id: String) -> ChoreDefinition? {
        guard case .loaded(let definitions) = state else { return nil }
        return definitions.first { $0.id == id }
    }

    func categoryName(_ id: String?) -> String? {
        categories.first { $0.id == id }?.name
    }

    func load(refresh: Bool = false) async {
        let id = UUID()
        loadID = id
        let filter = showInactive
        if case .loaded = state {} else { state = .loading }
        refreshError = nil
        async let definitions = apiClient.fetchChoreDefinitions(includeInactive: filter, forceRefresh: refresh)
        async let people = apiClient.fetchUsers(forceRefresh: refresh)
        async let categoryList = apiClient.fetchCategories(forceRefresh: refresh)
        do {
            let (loaded, userList) = try await (definitions, people)
            let resolvedCategories = try? await categoryList
            let metadata = await apiClient.snapshotMetadata(for: "chore-definitions-\(filter)")
            guard !Task.isCancelled, loadID == id, showInactive == filter else { return }
            users = userList.keyedByID
            if let resolvedCategories { categories = resolvedCategories }
            loadedFilter = filter
            snapshotMetadata = metadata
            state = .loaded(loaded)
        } catch {
            guard !Task.isCancelled, loadID == id, showInactive == filter else { return }
            if case .loaded = state { refreshError = .from(error) }
            else { state = .failed(.from(error)) }
        }
    }

    func createChore(_ request: ChoreRequest) async -> Chore? {
        await save { try await self.apiClient.createChoreDefinition(request) }
    }

    func updateChore(id: String, _ request: ChoreRequest) async -> Chore? {
        await save { try await self.apiClient.updateChoreDefinition(id: id, request) }
    }

    private func save(_ operation: () async throws -> ChoreDefinition) async -> Chore? {
        actionError = nil
        do {
            let result = try await operation()
            await changed()
            return result.chore
        } catch {
            actionError = .from(error)
            return nil
        }
    }

    func deleteChore(id: String) async -> Bool {
        actionError = nil
        do {
            try await apiClient.deleteChoreDefinition(id: id)
            await changed()
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    private func changed() async {
        WidgetPublisher.invalidate()
        await load(refresh: true)
    }
}
