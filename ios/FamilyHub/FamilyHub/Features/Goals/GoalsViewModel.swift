import Foundation
import Observation
import UIKit
import FamilyHubKit

struct GoalCelebration: Equatable, Identifiable {
    let id = UUID()
    let title: String
    let detail: String
    let variety: GoalPlantVariety
}

struct GoalUndo: Equatable {
    let goalID: String
    let entryID: String
    let title: String
}

enum GoalScope: CaseIterable, Hashable {
    case mine, everyone
    var title: String { self == .mine ? "Mine" : "Everyone" }
}

/// Shared by the Goals tab, the Today card and the check-in, so progress logged in one shows in all.
@Observable
@MainActor
final class GoalsViewModel: MutableListViewModel {
    var state: ViewState<[Goal]> = .idle
    var actionError: APIError?
    private(set) var refreshError: APIError?
    private(set) var users: [String: User] = [:]
    private(set) var currentUserID: String?
    private(set) var savingGoalIDs: Set<String> = []
    /// The latest entry, offered for undo beside the quick actions.
    private(set) var undo: GoalUndo?
    var celebration: GoalCelebration?
    let apiClient: any APIClientProtocol
    private var loadID = UUID()
    /// Requests that failed keep their identifier, so trying again cannot count twice.
    private var failedRequests: [String: GoalProgressRequest] = [:]

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    var goals: [Goal] {
        guard case .loaded(let goals) = state else { return [] }
        return goals
    }
    var people: [User] { users.values.sorted { $0.name < $1.name } }

    func goal(id: String) -> Goal? { goals.first { $0.id == id } }

    func isMine(_ goal: Goal) -> Bool { goal.isAssigned(to: currentUserID) }

    /// Goals in progress or coming up.
    func openGoals(_ scope: GoalScope) -> [Goal] {
        goals.filter { !$0.archived && !$0.openPeriods.isEmpty && (scope == .everyone || isMine($0)) }
    }

    var myActiveGoals: [Goal] { goals.active(for: currentUserID) }

    /// Goals completed at least once, most recent first. Deleted goals stay here.
    func wins(_ scope: GoalScope) -> [Goal] {
        goals.filter { $0.wins > 0 && (scope == .everyone || isMine($0)) }
            .sorted { ($0.lastCompletedAt ?? "") > ($1.lastCompletedAt ?? "") }
    }

    func names(_ goal: Goal) -> String {
        goal.assigneeIDs.map { $0 == currentUserID ? "You" : users[$0]?.name ?? "Unknown person" }.joined(separator: ", ")
    }

    func load() async {
        let id = UUID()
        loadID = id
        if case .loaded = state {} else { state = .loading }
        do {
            async let goals = apiClient.fetchGoals()
            async let people = apiClient.fetchUsers()
            async let me = apiClient.fetchMe()
            let (loaded, userList, user) = try await (goals, people, me)
            guard !Task.isCancelled, loadID == id else { return }
            users = userList.keyedByID
            currentUserID = user.id
            refreshError = nil
            state = .loaded(loaded)
            undo = nil
            publish()
        } catch {
            guard !Task.isCancelled, loadID == id else { return }
            if case .loaded = state { refreshError = .from(error) } else { state = .failed(.from(error)) }
        }
    }

    // MARK: - Progress

    @discardableResult
    func log(_ goal: Goal, period: GoalPeriod, amount: Double? = nil, milestoneID: String? = nil) async -> Bool {
        guard !savingGoalIDs.contains(goal.id) else { return false }
        savingGoalIDs.insert(goal.id)
        defer { savingGoalIDs.remove(goal.id) }
        let key = "\(period.id)|\(amount.map { String($0) } ?? "")|\(milestoneID ?? "")"
        let request = failedRequests[key] ?? GoalProgressRequest(periodID: period.id, amount: amount, milestoneID: milestoneID)
        do {
            let updated = try await apiClient.logGoalProgress(goalID: goal.id, request)
            failedRequests[key] = nil
            replace(updated)
            undo = GoalUndo(goalID: goal.id, entryID: request.id, title: goal.title)
            celebrate(updated, periodID: period.id, wasComplete: period.isComplete)
            return true
        } catch {
            failedRequests[key] = request
            actionError = .from(error)
            return false
        }
    }

    /// One tap for goals that have an obvious next step.
    @discardableResult
    func quickLog(_ goal: Goal) async -> Bool {
        guard let period = goal.focusPeriod else { return false }
        return await log(goal, period: period, amount: goal.measure == .count ? 1 : nil)
    }

    @discardableResult
    func undoProgress(goalID: String, entryID: String) async -> Bool {
        guard !savingGoalIDs.contains(goalID) else { return false }
        savingGoalIDs.insert(goalID)
        defer { savingGoalIDs.remove(goalID) }
        do {
            replace(try await apiClient.undoGoalProgress(goalID: goalID, entryID: entryID))
            if undo?.entryID == entryID { undo = nil }
            celebration = nil
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    private func celebrate(_ goal: Goal, periodID: String, wasComplete: Bool) {
        guard !wasComplete, goal.openPeriods.first(where: { $0.id == periodID })?.isComplete == true else {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            return
        }
        let detail: String
        if goal.repeating && Goal.streakMilestones.contains(goal.streak) {
            detail = "\(goal.streak) \(goal.period.noun)s in a row. That’s a habit."
        } else {
            detail = goal.streakText.map { $0 + ". Nicely done." } ?? "You did it. Nicely done."
        }
        celebration = GoalCelebration(title: goal.title, detail: detail, variety: GoalPlantVariety(goalID: goal.id))
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        UIAccessibility.post(notification: .announcement, argument: "\(goal.title). \(detail)")
    }

    // MARK: - Changes

    func create(_ request: GoalRequest) async -> Bool {
        do {
            let created = try await apiClient.createGoals(request)
            discardLoadInProgress()
            mutateLoaded { $0.append(contentsOf: created) }
            publish()
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    func update(id: String, _ request: GoalRequest) async -> Bool {
        await change { try await self.apiClient.updateGoal(id: id, request) }
    }

    func setPaused(_ goal: Goal, paused: Bool) async {
        _ = await change { try await self.apiClient.setGoalPaused(id: goal.id, paused: paused) }
    }

    func delete(_ goal: Goal) async -> Bool {
        do {
            try await apiClient.deleteGoal(id: goal.id)
            discardLoadInProgress()
            mutateLoaded { goals in
                if let index = goals.firstIndex(where: { $0.id == goal.id }) { goals[index].archived = true }
            }
            publish()
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    private func change(_ operation: () async throws -> Goal) async -> Bool {
        do {
            replace(try await operation())
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    private func publish() { WidgetPublisher.publish(goals: goals, userID: currentUserID) }

    /// A refresh that started before a change would bring back the old goals.
    private func discardLoadInProgress() { loadID = UUID() }

    private func replace(_ goal: Goal) {
        discardLoadInProgress()
        mutateLoaded { goals in
            if let index = goals.firstIndex(where: { $0.id == goal.id }) { goals[index] = goal }
        }
        publish()
    }
}
