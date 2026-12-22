import Foundation
import FamilyHubKit

/// Keeps demo goals in memory and applies the server's basic progress rules.
@MainActor
struct DemoGoals {
    private(set) var goals: [Goal]
    private let userID: String
    private static let calendar: Calendar = {
        var calendar = Calendar(identifier: .iso8601)
        calendar.timeZone = .current
        return calendar
    }()

    init(userID: String, otherID: String) {
        self.userID = userID
        let results: [GoalPeriodState] = [.completed, .completed, .missed, .completed, .completed, .completed, .completed, .active]
        let week = Self.calendar.dateInterval(of: .weekOfYear, for: Date())!.start
        let recent = results.enumerated().map { index, state in
            GoalResult(start: APIDate.dayString(Self.calendar.date(byAdding: .weekOfYear, value: index - results.count + 1, to: week)!), state: state)
        }
        var run = Self.make(id: "demo-goal-run", GoalRequest(title: "Go for a run", notes: "Clears my head before the school run.", target: 3, unit: "runs", flower: "daisy", assigneeIDs: [userID], period: .weekly, measure: .count, repeating: true), creator: userID)
        run.recent = recent
        run.streak = 4
        run.bestStreak = 4
        run.wins = 6
        run.lastCompletedAt = APIDate.iso.string(from: Date().addingTimeInterval(-7 * 86_400))
        run.openPeriods[0].entries = [GoalEntry(id: "demo-run-1", userID: userID, amount: 1, createdAt: APIDate.iso.string(from: Date()))]
        let room = Self.make(id: "demo-goal-room", GoalRequest(title: "Redecorate the spare room", flower: "lupin", assigneeIDs: [userID, otherID],
                                                                milestones: ["Choose the paint", "Clear the room", "Paint the walls"].enumerated().map { GoalMilestone(id: "demo-step-\($0.offset)", title: $0.element) },
                                                                period: .monthly, measure: .milestones), creator: userID)
        let read = Self.make(id: "demo-goal-read", GoalRequest(title: "Read more books", target: 12, unit: "books", flower: "sunflower", assigneeIDs: [otherID], period: .annual, measure: .count, repeating: true), creator: otherID)
        goals = [run, room, read].map(Self.recalculated)
    }

    mutating func create(_ request: GoalRequest) -> [Goal] {
        let owners = request.sharing == .each ? request.assigneeIDs.map { [$0] } : [request.assigneeIDs]
        let created = owners.map { people in
            var copy = request
            copy.assigneeIDs = people
            copy.milestones = request.milestones.map { GoalMilestone(id: UUID().uuidString, title: $0.title) }
            return Self.recalculated(Self.make(id: UUID().uuidString, copy, creator: userID))
        }
        goals += created
        return created
    }

    mutating func update(id: String, _ request: GoalRequest) throws -> Goal {
        try change(id) { goal in
            goal.title = request.title
            goal.notes = request.notes
            goal.unit = request.unit
            goal.flower = request.flower ?? goal.flower
            goal.assigneeIDs = request.assigneeIDs
            goal.target = request.target
            goal.startValue = request.startValue
            goal.milestones = request.milestones.map { GoalMilestone(id: $0.id.isEmpty ? UUID().uuidString : $0.id, title: $0.title) }
            if goal.measure == .milestones { goal.target = Double(goal.milestones.count) }
            goal.openPeriods[0].target = goal.target
            goal.openPeriods[0].startValue = goal.startValue
        }
    }

    /// Rebuilds past periods from the recent results, newest first.
    func history(id: String) -> [GoalPeriod] {
        guard let goal = goals.first(where: { $0.id == id }) else { return [] }
        let past = goal.recent.dropLast().reversed().compactMap { result -> GoalPeriod? in
            guard let start = APIDate.day.date(from: result.start), let lastDay = Self.calendar.date(byAdding: .day, value: 6, to: start) else { return nil }
            return GoalPeriod(id: "\(id)-\(result.start)", start: result.start, lastDay: APIDate.dayString(lastDay), current: false, target: goal.target,
                              progress: result.state == .completed ? goal.target : goal.target - 1, state: result.state)
        }
        return goal.openPeriods + past
    }

    mutating func delete(id: String) throws { _ = try change(id) { $0.archived = true } }

    mutating func setPaused(id: String, paused: Bool) throws -> Goal {
        try change(id) { goal in
            goal.status = paused ? .paused : .active
            if !goal.openPeriods[0].isComplete { goal.openPeriods[0].state = paused ? .paused : .active }
        }
    }

    mutating func log(id: String, _ request: GoalProgressRequest) throws -> Goal {
        guard let goal = goals.first(where: { $0.id == id }) else { throw APIError.notFound }
        guard goal.isAssigned(to: userID) else { throw APIError.forbidden }
        guard goal.loggablePeriods.contains(where: { $0.id == request.periodID }) else { throw APIError.conflict }
        let entry = GoalEntry(id: request.id, userID: userID, amount: request.amount ?? 1, milestoneID: request.milestoneID ?? "", createdAt: APIDate.iso.string(from: Date()))
        return try change(id) { goal in
            goal.openPeriods[0].entries.append(entry)
        }
    }

    mutating func undo(id: String, entryID: String) throws -> Goal {
        try change(id) { $0.openPeriods[0].entries.removeAll { $0.id == entryID } }
    }

    private mutating func change(_ id: String, _ apply: (inout Goal) -> Void) throws -> Goal {
        guard let index = goals.firstIndex(where: { $0.id == id }) else { throw APIError.notFound }
        apply(&goals[index])
        goals[index] = Self.recalculated(goals[index])
        return goals[index]
    }

    private static func make(id: String, _ request: GoalRequest, creator: String) -> Goal {
        let cadence = request.period ?? .weekly
        let measure = request.measure ?? .count
        let component: Calendar.Component = cadence == .weekly ? .weekOfYear : cadence == .monthly ? .month : .year
        var interval = calendar.dateInterval(of: component, for: Date())!
        let startsNext = request.starts == .next
        if startsNext { interval = calendar.dateInterval(of: component, for: interval.end)! }
        let target = measure == .milestones ? Double(request.milestones.count) : request.target
        let lastDay = calendar.date(byAdding: .day, value: -1, to: interval.end)!
        let closes = calendar.date(byAdding: .day, value: 2, to: interval.end)!
        let start = APIDate.dayString(interval.start)
        let period = GoalPeriod(id: "\(id)-period", start: start, lastDay: APIDate.dayString(lastDay), closesAt: APIDate.iso.string(from: closes),
                                current: !startsNext, target: target, startValue: request.startValue)
        return Goal(id: id, title: request.title, notes: request.notes, period: cadence, measure: measure, repeating: request.repeating ?? false,
                    target: target, startValue: request.startValue, unit: request.unit, flower: request.flower, status: startsNext ? .upcoming : .active,
                    createdByUserID: creator, assigneeIDs: request.assigneeIDs, milestones: request.milestones,
                    recent: [GoalResult(start: start, state: .active)], openPeriods: [period])
    }

    private static func recalculated(_ original: Goal) -> Goal {
        var goal = original
        var period = goal.openPeriods[0]
        let wasComplete = period.isComplete
        if goal.measure == .milestones {
            period.entries.removeAll { entry in !goal.milestones.contains { $0.id == entry.milestoneID } }
        }
        if goal.measure == .value {
            period.progress = period.entries.last?.amount ?? period.startValue
        } else {
            period.progress = period.entries.reduce(0) { $0 + $1.amount }
        }
        let span = period.target - period.startValue
        period.fraction = span == 0 ? 0 : min(max((period.progress - period.startValue) / span, 0), 1)
        let isComplete = span != 0 && period.fraction >= 1
        if isComplete {
            period.state = .completed
            period.completedAt = period.completedAt ?? APIDate.iso.string(from: Date())
            goal.lastCompletedAt = period.completedAt
        } else {
            if period.state == .completed { period.state = .active }
            period.completedAt = nil
        }
        if isComplete != wasComplete {
            let step = isComplete ? 1 : -1
            goal.wins += step
            goal.streak += step
            goal.bestStreak = max(goal.bestStreak, goal.streak)
        }
        if !goal.repeating && goal.status != .upcoming { goal.status = isComplete ? .completed : .active }
        let last = APIDate.day.date(from: period.lastDay) ?? Date()
        let days = calendar.dateComponents([.day], from: calendar.startOfDay(for: Date()), to: last).day ?? 0
        period.pace = GoalPace(status: isComplete ? .complete : .onTrack, remaining: isComplete ? 0 : abs(period.target - period.progress), daysLeft: days + 1)
        if !goal.recent.isEmpty { goal.recent[goal.recent.count - 1].state = period.state }
        goal.openPeriods[0] = period
        return goal
    }
}

extension DemoAPIClient {
    func fetchGoals() async throws -> [Goal] { demoGoals.goals }
    func createGoals(_ request: GoalRequest) async throws -> [Goal] { demoGoals.create(request) }
    func updateGoal(id: String, _ request: GoalRequest) async throws -> Goal { try demoGoals.update(id: id, request) }
    func deleteGoal(id: String) async throws { try demoGoals.delete(id: id) }
    func setGoalPaused(id: String, paused: Bool) async throws -> Goal { try demoGoals.setPaused(id: id, paused: paused) }
    func fetchGoalHistory(id: String) async throws -> [GoalPeriod] { demoGoals.history(id: id) }
    func logGoalProgress(goalID: String, _ request: GoalProgressRequest) async throws -> Goal { try demoGoals.log(id: goalID, request) }
    func undoGoalProgress(goalID: String, entryID: String) async throws -> Goal { try demoGoals.undo(id: goalID, entryID: entryID) }
    func fetchGoalPreferences() async throws -> GoalPreferences { goalPreferences }
    func updateGoalPreferences(_ preferences: GoalPreferences) async throws -> GoalPreferences {
        goalPreferences = preferences
        return preferences
    }
}
