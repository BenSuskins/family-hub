import Foundation
import Observation
import FamilyHubKit

@Observable
@MainActor
final class HomeViewModel {
    var actionError: APIError?
    var state: ViewState<DashboardStats> = .idle
    var users: [String: User] = [:]
    var currentUser: User?
    var todayEvents: [CalendarEvent] { dashboard?.events ?? [] }
    private(set) var pendingChoreIDs: Set<String> = []
    private(set) var confirmingChoreIDs: Set<String> = []
    var completedChoreIDs: Set<String> = []
    private(set) var refreshErrors: [String: APIError] = [:]
    private(set) var snapshotMetadata: SnapshotMetadata?
    var dashboard: DashboardStats? {
        if case .loaded(let stats) = state { return stats }
        return nil
    }

    private var loadTask: Task<Void, Never>?

    let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    // Prevents an Xcode 26 crash where the Swift 6 runtime's isolated-deinit
    // mechanism tries to use task-local storage that doesn't exist when the
    // object is released outside an async context (e.g. sync unit tests).
    #if compiler(>=6.0)
    nonisolated deinit {}
    #endif

    func load(forceRefresh: Bool = false) async {
        if let loadTask {
            await loadTask.value
            return
        }
        let task = Task { await performLoad(forceRefresh: forceRefresh) }
        loadTask = task
        await task.value
        loadTask = nil
    }

    private func performLoad(forceRefresh: Bool) async {
        if dashboard?.isCurrentDay(at: Date()) != true { state = .loading }
        refreshErrors = [:]
        async let users: Void = loadUsers(forceRefresh: forceRefresh)
        async let profile: Void = loadProfile(forceRefresh: forceRefresh)
        await loadDashboard(forceRefresh: forceRefresh)
        _ = await (users, profile)
        if let stats = dashboard, stats.canPublishWidget, refreshErrors["dashboard"] == nil {
            WidgetPublisher.publish(stats: stats, events: todayEvents, users: self.users)
            if !stats.unavailable.contains("bins") { WidgetPublisher.publish(.bins(stats), for: .bins) }
        }
    }

    private func loadDashboard(forceRefresh: Bool) async {
        do {
            let stats = try await apiClient.fetchDashboardStats(forceRefresh: forceRefresh)
            guard !Task.isCancelled else { return }
            snapshotMetadata = await apiClient.snapshotMetadata(for: "today-\(APIDate.dayString(Date()))")
            state = .loaded(stats)
            let activeIDs = Set((stats.choresOverdueList + stats.choresDueTodayList).map(\.id))
            completedChoreIDs.formIntersection(activeIDs)
        } catch { record(error, section: "dashboard") }
    }

    private func loadUsers(forceRefresh: Bool) async {
        do {
            users = try await apiClient.fetchUsers(forceRefresh: forceRefresh).keyedByID
        } catch { record(error, section: "users") }
    }

    private func loadProfile(forceRefresh: Bool) async {
        do { currentUser = try await apiClient.fetchMe(forceRefresh: forceRefresh) }
        catch { record(error, section: "profile") }
    }

    private func record(_ error: Error, section: String) {
        guard !Task.isCancelled else { return }
        let apiError = APIError.from(error)
        refreshErrors[section] = apiError
        if section == "dashboard", case .idle = state { state = .failed(apiError) }
        if section == "dashboard", case .loading = state { state = .failed(apiError) }
    }

    func outstanding(_ chores: [Chore]) -> [Chore] {
        let pending = chores.filter { !completedChoreIDs.contains($0.id) }
        guard let id = currentUser?.id else { return pending }
        let mine = pending.filter { $0.assignedToUserID == id }
        let others = pending.filter { $0.assignedToUserID != nil && $0.assignedToUserID != id }
        return mine + others + pending.filter { $0.assignedToUserID == nil }
    }

    func myOverdueChores(_ chores: [Chore]) -> [Chore] {
        guard let id = currentUser?.id else { return [] }
        return chores.filter { $0.assignedToUserID == id && !completedChoreIDs.contains($0.id) }
    }

    func completeChore(id: String) async -> Bool {
        await resolveChore(id: id, showCompletion: true) { try await self.apiClient.completeChore(id: id) }
    }

    func skipChore(id: String) async -> Bool {
        await resolveChore(id: id) { try await self.apiClient.skipChore(id: id) }
    }

    private func resolveChore(id: String, showCompletion: Bool = false, operation: () async throws -> Void) async -> Bool {
        guard !completedChoreIDs.contains(id), pendingChoreIDs.insert(id).inserted else { return false }
        defer { pendingChoreIDs.remove(id) }
        actionError = nil
        do {
            try await operation()
            if showCompletion {
                confirmingChoreIDs.insert(id)
                try? await Task.sleep(for: .milliseconds(240))
            }
            completedChoreIDs.insert(id)
            confirmingChoreIDs.remove(id)
            WidgetPublisher.invalidate()
            NotificationCenter.default.post(name: .familyHubChoresChanged, object: nil)
            await load(forceRefresh: true)
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }
}
