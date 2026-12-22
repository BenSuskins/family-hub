import Foundation

/// The signed-in person's unfinished goals, ready for the widget to draw.
public nonisolated struct GoalsWidgetData: Codable, Equatable, Sendable {
    public enum Action: String, Codable, Sendable {
        case addOne, markDone
        /// The goal needs steps or a number, so it opens in the app.
        case open
    }

    public struct Item: Codable, Equatable, Identifiable, Sendable {
        /// The goal's identifier.
        public let id: String
        public let periodID: String
        public let title: String
        public let progress: String
        public let fraction: Double
        public let action: Action
        /// The server accepts late progress after this, so an old button would
        /// count towards the period that ended.
        public let periodEnd: Date
        /// Missing from snapshots saved by older versions of the app.
        public let flower: String?

        public init(id: String, periodID: String, title: String, progress: String, fraction: Double, action: Action, periodEnd: Date, flower: String? = nil) {
            self.id = id
            self.periodID = periodID
            self.title = title
            self.progress = progress
            self.fraction = fraction
            self.action = action
            self.periodEnd = periodEnd
            self.flower = flower
        }

        @MainActor
        public var variety: GoalPlantVariety { GoalPlantVariety(flower: flower, goalID: id) }
    }

    public private(set) var items: [Item]
    /// Tells "every goal is hit" apart from "no goals yet".
    public let hasGoals: Bool
    /// When a period ends and this snapshot stops being right.
    public let nextPeriodEnd: Date?
    public let capturedAt: Date

    public init(items: [Item] = [], hasGoals: Bool = false, nextPeriodEnd: Date? = nil, capturedAt: Date) {
        self.items = items
        self.hasGoals = hasGoals
        self.nextPeriodEnd = nextPeriodEnd
        self.capturedAt = capturedAt
    }

    public func items(at date: Date) -> [Item] {
        items.filter { $0.periodEnd > date }
    }

    /// Whether a period has ended since this was captured.
    public func isOutOfDate(at date: Date) -> Bool {
        nextPeriodEnd.map { $0 <= date } ?? false
    }

    @MainActor
    public static func from(goals: [Goal], userID: String?, capturedAt: Date = Date()) -> GoalsWidgetData {
        let active = goals.active(for: userID)
        return GoalsWidgetData(items: active.compactMap(item), hasGoals: !active.isEmpty,
                               nextPeriodEnd: active.compactMap { $0.focusPeriod.flatMap(periodEnd) }.min(), capturedAt: capturedAt)
    }

    /// Applies the server's answer after logging from the widget.
    @MainActor
    public func updating(with goal: Goal) -> GoalsWidgetData {
        var copy = self
        guard let index = items.firstIndex(where: { $0.id == goal.id }) else { return copy }
        if let item = Self.item(goal) {
            copy.items[index] = item
        } else {
            copy.items.remove(at: index)
        }
        return copy
    }

    @MainActor
    private static func item(_ goal: Goal) -> Item? {
        guard let period = goal.focusPeriod, period.current, !period.isComplete, period.state != .paused, let end = periodEnd(period) else { return nil }
        let action: Action
        switch goal.measure {
        case .count: action = .addOne
        case .done: action = .markDone
        case .milestones, .value: action = .open
        }
        return Item(id: goal.id, periodID: period.id, title: goal.title, progress: goal.measure == .done ? goal.paceText(period) : goal.progressText(period),
                    fraction: period.fraction, action: action, periodEnd: end, flower: goal.variety.rawValue)
    }

    @MainActor
    private static func periodEnd(_ period: GoalPeriod) -> Date? {
        if let endsAt = period.endsAt { return APIDate.iso.date(from: endsAt) }
        // Older servers: right except when the clocks change just after the period.
        return APIDate.iso.date(from: period.closesAt)?.addingTimeInterval(-48 * 60 * 60)
    }
}

extension Array where Element == Goal {
    /// Goals this person can log against now, shortest period first.
    public func active(for userID: String?) -> [Goal] {
        GoalCadence.allCases.flatMap { cadence in
            filter { $0.period == cadence && $0.isAssigned(to: userID) && !$0.loggablePeriods.isEmpty }
        }
    }
}
