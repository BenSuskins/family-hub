import Foundation

public enum GoalCadence: String, Codable, CaseIterable {
    case weekly, monthly, annual

    public var title: String {
        switch self {
        case .weekly: return "Weekly"
        case .monthly: return "Monthly"
        case .annual: return "Annual"
        }
    }

    public var noun: String {
        switch self {
        case .weekly: return "week"
        case .monthly: return "month"
        case .annual: return "year"
        }
    }
}

public enum GoalMeasure: String, Codable, CaseIterable {
    case count, done, milestones, value
}

public enum GoalStatus: String, Codable {
    case upcoming, active, paused, completed, missed
}

public enum GoalPeriodState: String, Codable {
    case active, completed, missed, paused
}

public enum GoalPaceStatus: String, Codable {
    case complete, ahead, behind
    case onTrack = "on_track"
}

public struct GoalMilestone: Codable, Equatable, Identifiable {
    public var id: String
    public var title: String

    public init(id: String = "", title: String) {
        self.id = id
        self.title = title
    }
}

public struct GoalEntry: Codable, Equatable, Identifiable {
    public var id: String
    public var userID: String
    public var amount: Double
    public var milestoneID: String
    public var createdAt: String

    public init(id: String, userID: String, amount: Double, milestoneID: String = "", createdAt: String = "") {
        self.id = id
        self.userID = userID
        self.amount = amount
        self.milestoneID = milestoneID
        self.createdAt = createdAt
    }
}

public struct GoalPace: Codable, Equatable {
    public var status: GoalPaceStatus
    public var delta: Double
    public var remaining: Double
    public var daysLeft: Int

    public init(status: GoalPaceStatus = .onTrack, delta: Double = 0, remaining: Double = 0, daysLeft: Int = 1) {
        self.status = status
        self.delta = delta
        self.remaining = remaining
        self.daysLeft = daysLeft
    }
}

/// One week, month or year of a goal. Days are household calendar days.
public struct GoalPeriod: Codable, Equatable, Identifiable {
    public var id: String
    public var start: String
    public var lastDay: String
    /// When the period ends. Older servers leave it out.
    public var endsAt: String?
    /// When late progress stops being accepted.
    public var closesAt: String
    public var current: Bool
    public var target: Double
    public var startValue: Double
    public var progress: Double
    public var fraction: Double
    public var state: GoalPeriodState
    public var completedAt: String?
    public var pace: GoalPace
    public var entries: [GoalEntry]

    public init(id: String, start: String, lastDay: String, endsAt: String? = nil, closesAt: String = "", current: Bool = true, target: Double, startValue: Double = 0,
                progress: Double = 0, fraction: Double = 0, state: GoalPeriodState = .active, completedAt: String? = nil,
                pace: GoalPace = GoalPace(), entries: [GoalEntry] = []) {
        self.id = id
        self.start = start
        self.lastDay = lastDay
        self.endsAt = endsAt
        self.closesAt = closesAt
        self.current = current
        self.target = target
        self.startValue = startValue
        self.progress = progress
        self.fraction = fraction
        self.state = state
        self.completedAt = completedAt
        self.pace = pace
        self.entries = entries
    }

    public var isComplete: Bool { state == .completed }
}

public struct GoalResult: Codable, Equatable {
    public var start: String
    public var state: GoalPeriodState

    public init(start: String, state: GoalPeriodState) {
        self.start = start
        self.state = state
    }
}

public struct Goal: Codable, Equatable, Identifiable {
    public var id: String
    public var title: String
    public var notes: String
    public var period: GoalCadence
    public var measure: GoalMeasure
    public var repeating: Bool
    public var target: Double
    public var startValue: Double
    public var unit: String
    /// The chosen `GoalPlantVariety`. Empty when nobody chose one, and nil from older servers.
    public var flower: String?
    public var status: GoalStatus
    public var archived: Bool
    public var createdByUserID: String
    public var assigneeIDs: [String]
    public var milestones: [GoalMilestone]
    public var streak: Int
    public var bestStreak: Int
    public var wins: Int
    public var lastCompletedAt: String?
    /// The latest results, oldest first.
    public var recent: [GoalResult]
    /// Periods that accept progress, oldest first. A goal that has not started has its first period here.
    public var openPeriods: [GoalPeriod]

    public init(id: String, title: String, notes: String = "", period: GoalCadence = .weekly, measure: GoalMeasure = .count, repeating: Bool = false,
                target: Double = 1, startValue: Double = 0, unit: String = "", flower: String? = nil, status: GoalStatus = .active, archived: Bool = false,
                createdByUserID: String = "", assigneeIDs: [String] = [], milestones: [GoalMilestone] = [], streak: Int = 0, bestStreak: Int = 0,
                wins: Int = 0, lastCompletedAt: String? = nil, recent: [GoalResult] = [], openPeriods: [GoalPeriod] = []) {
        self.id = id
        self.title = title
        self.notes = notes
        self.period = period
        self.measure = measure
        self.repeating = repeating
        self.target = target
        self.startValue = startValue
        self.unit = unit
        self.flower = flower
        self.status = status
        self.archived = archived
        self.createdByUserID = createdByUserID
        self.assigneeIDs = assigneeIDs
        self.milestones = milestones
        self.streak = streak
        self.bestStreak = bestStreak
        self.wins = wins
        self.lastCompletedAt = lastCompletedAt
        self.recent = recent
        self.openPeriods = openPeriods
    }

    /// Streak lengths worth marking when a period is completed.
    public static let streakMilestones: Set<Int> = [4, 10, 26, 52]

    /// Periods that can take progress now. Empty for paused and upcoming goals.
    public var loggablePeriods: [GoalPeriod] {
        guard !archived, status != .upcoming else { return [] }
        return openPeriods.filter { $0.state != .paused }
    }

    /// The period to show and log against by default.
    public var focusPeriod: GoalPeriod? {
        openPeriods.first(where: \.current) ?? openPeriods.last
    }

    /// The period a check-in starts on: an unfinished one that is about to close comes first.
    public var checkInPeriod: GoalPeriod? {
        loggablePeriods.first { !$0.current && !$0.isComplete } ?? loggablePeriods.first(where: \.current) ?? loggablePeriods.last
    }

    public func isAssigned(to userID: String?) -> Bool {
        userID.map(assigneeIDs.contains) ?? false
    }
}

// MARK: - Wording

extension Goal {
    /// Formats a number with the goal's unit. Currency symbols go in front.
    public func amountText(_ value: Double) -> String {
        let number = GoalNumber.text(value)
        if unit.isEmpty { return number }
        if isCurrency { return unit + number }
        return "\(number) \(unit)"
    }

    private var isCurrency: Bool { ["£", "€", "$"].contains(unit) }

    /// One logged entry, such as "+1" or "+£20". A reading, such as a weight, has no plus sign.
    public func entryText(_ amount: Double) -> String {
        guard measure == .count else { return amountText(amount) }
        return "+" + (isCurrency ? amountText(amount) : GoalNumber.text(amount))
    }

    public func progressText(_ period: GoalPeriod) -> String {
        switch measure {
        case .count:
            if isCurrency { return "\(amountText(period.progress)) of \(amountText(period.target))" }
            return "\(GoalNumber.text(period.progress)) of \(amountText(period.target))"
        case .done:
            return period.isComplete ? "Done" : "Not done yet"
        case .milestones:
            return "\(GoalNumber.text(period.progress)) of \(GoalNumber.text(period.target)) steps"
        case .value:
            return "\(amountText(period.progress)), aiming for \(amountText(period.target))"
        }
    }

    /// Says what to do next. It encourages, and never counts failures.
    public func paceText(_ period: GoalPeriod) -> String {
        if period.isComplete { return "Goal hit" }
        if status == .upcoming { return "Starts \(GoalDates.day(period.start))" }
        if period.state == .paused { return "Paused" }
        if !period.current { return "\(periodLabel(period)) · still open" }
        let days = period.pace.daysLeft <= 1 ? "last day" : "\(period.pace.daysLeft) days left"
        switch measure {
        case .done: return days.prefix(1).uppercased() + days.dropFirst()
        case .milestones: return "\(GoalNumber.text(period.pace.remaining)) to go · \(days)"
        case .count: return "\(countLead(period.pace)) · \(days)"
        case .value: return "\(valueLead(period.pace)) · \(days)"
        }
    }

    private func countLead(_ pace: GoalPace) -> String {
        switch pace.status {
        case .ahead: "\(GoalNumber.text(max(1, pace.delta.rounded(.down)))) ahead of pace"
        case .behind: "\(GoalNumber.text((-pace.delta).rounded(.up))) to catch up"
        default: "\(GoalNumber.text(pace.remaining)) to go"
        }
    }

    private func valueLead(_ pace: GoalPace) -> String {
        switch pace.status {
        case .ahead: "Ahead of pace"
        case .behind: "A push will help"
        default: "On track"
        }
    }

    public func periodLabel(_ period: GoalPeriod) -> String {
        if period.current { return "This \(self.period.noun)" }
        if status == .upcoming { return "Starts \(GoalDates.day(period.start))" }
        if openPeriods.contains(where: { $0.id == period.id }) { return "Last \(self.period.noun)" }
        return GoalDates.range(self.period, start: period.start, lastDay: period.lastDay)
    }

    /// For example "6 of the last 8 weeks". Open and paused periods are left out.
    public var recentText: String? {
        let decided = recent.filter { $0.state == .completed || $0.state == .missed }
        guard repeating, decided.count > 1 else { return nil }
        let hits = decided.filter { $0.state == .completed }.count
        return "\(hits) of the last \(decided.count) \(period.noun)s"
    }

    public var streakText: String? {
        guard repeating, streak > 1 else { return nil }
        return "\(streak) \(period.noun)s in a row"
    }

    public var summaryText: String {
        repeating ? "Repeats every \(period.noun)" : "One \(period.noun)"
    }
}

public enum GoalNumber {
    private static let formatter: NumberFormatter = {
        let formatter = NumberFormatter()
        formatter.numberStyle = .decimal
        formatter.maximumFractionDigits = 2
        return formatter
    }()

    public static func text(_ value: Double) -> String {
        formatter.string(from: NSNumber(value: value)) ?? String(value)
    }

    private static let editingFormatter: NumberFormatter = {
        let formatter = NumberFormatter()
        formatter.numberStyle = .decimal
        formatter.usesGroupingSeparator = false
        formatter.maximumFractionDigits = 15
        return formatter
    }()

    /// Keeps every decimal place, so saving a form does not round the number.
    public static func editingText(_ value: Double) -> String {
        editingFormatter.string(from: NSNumber(value: value)) ?? String(value)
    }

    /// Reads a number typed with the person's own decimal separator.
    public static func parse(_ text: String) -> Double? {
        let trimmed = text.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty else { return nil }
        return formatter.number(from: trimmed)?.doubleValue ?? Double(trimmed)
    }
}

public enum GoalDates {
    private static func formatter(_ template: String) -> DateFormatter {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_GB")
        formatter.dateFormat = template
        return formatter
    }
    private static let dayMonth = formatter("d MMMM")
    private static let shortDay = formatter("d MMM")
    private static let monthYear = formatter("MMMM yyyy")
    private static let year = formatter("yyyy")

    public static func day(_ value: String) -> String {
        APIDate.day.date(from: value).map { dayMonth.string(from: $0) } ?? value
    }

    public static func range(_ cadence: GoalCadence, start: String, lastDay: String) -> String {
        guard let first = APIDate.day.date(from: start), let last = APIDate.day.date(from: lastDay) else { return start }
        switch cadence {
        case .weekly: return "\(shortDay.string(from: first)) – \(shortDay.string(from: last))"
        case .monthly: return monthYear.string(from: first)
        case .annual: return year.string(from: first)
        }
    }
}

// MARK: - Requests

/// Creates or edits a goal. The last five fields only apply to a new goal.
public struct GoalRequest: Encodable, Equatable {
    public enum Sharing: String, Encodable, CaseIterable { case together, each }
    public enum Starts: String, Encodable, CaseIterable { case current, next }

    public var title: String
    public var notes: String
    public var target: Double
    public var startValue: Double
    public var unit: String
    /// Nil keeps the saved flower.
    public var flower: String?
    public var assigneeIDs: [String]
    public var milestones: [GoalMilestone]
    public var period: GoalCadence?
    public var measure: GoalMeasure?
    public var repeating: Bool?
    public var sharing: Sharing?
    public var starts: Starts?

    public init(title: String, notes: String = "", target: Double = 1, startValue: Double = 0, unit: String = "", flower: String? = nil, assigneeIDs: [String],
                milestones: [GoalMilestone] = [], period: GoalCadence? = nil, measure: GoalMeasure? = nil, repeating: Bool? = nil,
                sharing: Sharing? = nil, starts: Starts? = nil) {
        self.title = title
        self.notes = notes
        self.target = target
        self.startValue = startValue
        self.unit = unit
        self.flower = flower
        self.assigneeIDs = assigneeIDs
        self.milestones = milestones
        self.period = period
        self.measure = measure
        self.repeating = repeating
        self.sharing = sharing
        self.starts = starts
    }
}

public struct GoalProgressRequest: Encodable, Equatable {
    /// Chosen by the client, so sending the same request again does not count twice.
    public let id: String
    public let periodID: String
    public let amount: Double?
    public let milestoneID: String?

    public init(id: String = UUID().uuidString, periodID: String, amount: Double? = nil, milestoneID: String? = nil) {
        self.id = id
        self.periodID = periodID
        self.amount = amount
        self.milestoneID = milestoneID
    }
}

public struct GoalPreferences: Codable, Equatable {
    public var checkInEnabled: Bool
    /// 1 is Sunday, as in `Calendar`.
    public var checkInWeekday: Int
    /// `HH:mm` in the household time zone.
    public var checkInTime: String
    /// Whether to send a push when someone else gives this person a goal.
    public var notifyWhenAssigned: Bool
    public var pushAvailable: Bool

    public init(checkInEnabled: Bool = true, checkInWeekday: Int = 1, checkInTime: String = "18:00", notifyWhenAssigned: Bool = true, pushAvailable: Bool = false) {
        self.checkInEnabled = checkInEnabled
        self.checkInWeekday = checkInWeekday
        self.checkInTime = checkInTime
        self.notifyWhenAssigned = notifyWhenAssigned
        self.pushAvailable = pushAvailable
    }

    public init(from decoder: any Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        checkInEnabled = try values.decode(Bool.self, forKey: .checkInEnabled)
        checkInWeekday = try values.decode(Int.self, forKey: .checkInWeekday)
        checkInTime = try values.decode(String.self, forKey: .checkInTime)
        // Servers before assignment notifications leave this out.
        notifyWhenAssigned = try values.decodeIfPresent(Bool.self, forKey: .notifyWhenAssigned) ?? true
        pushAvailable = try values.decode(Bool.self, forKey: .pushAvailable)
    }
}
