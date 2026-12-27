import Foundation

/// A service, check or renewal around the home.
public struct UpkeepJob: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let name: String
    /// A household date, `yyyy-MM-dd`.
    public let dueDate: String
    /// 0 when it happens once.
    public let repeatMonths: Int
    /// The usual cost. 0 when there is none.
    public let costPence: Int
    public let contact: String

    public init(id: String, _ request: UpkeepJobRequest) {
        self.id = id
        name = request.name
        dueDate = request.dueDate
        repeatMonths = request.repeatMonths
        costPence = request.costPence
        contact = request.contact
    }

    public var symbol: String { UpkeepIdea.symbol(for: name) }
}

public struct UpkeepJobRequest: Encodable, Equatable, Sendable {
    public let name: String
    public let dueDate: String
    public let repeatMonths: Int
    public let costPence: Int
    public let contact: String

    public init(name: String, dueDate: String, repeatMonths: Int = 0, costPence: Int = 0, contact: String = "") {
        self.name = name
        self.dueDate = dueDate
        self.repeatMonths = repeatMonths
        self.costPence = costPence
        self.contact = contact
    }
}

public struct UpkeepCompletion: Encodable, Equatable, Sendable {
    /// Chosen once per form, so sending it again does not count twice.
    public let id: String
    public let doneOn: String
    public let costPence: Int

    public init(id: String, doneOn: String, costPence: Int = 0) {
        self.id = id
        self.doneOn = doneOn
        self.costPence = costPence
    }
}

public struct UpkeepEntry: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    /// Nil once the job is deleted.
    public let jobID: String?
    public let name: String
    public let doneOn: String
    public let costPence: Int

    public init(id: String, jobID: String?, name: String, doneOn: String, costPence: Int = 0) {
        self.id = id
        self.jobID = jobID
        self.name = name
        self.doneOn = doneOn
        self.costPence = costPence
    }
}

public struct UpkeepReminders: Codable, Equatable, Sendable {
    public static let leadChoices = [7, 14, 30]

    public var enabled: Bool
    public var leadDays: Int
    public let pushAvailable: Bool

    public init(enabled: Bool = true, leadDays: Int = 14, pushAvailable: Bool = false) {
        self.enabled = enabled
        self.leadDays = leadDays
        self.pushAvailable = pushAvailable
    }

    public static func title(leadDays: Int) -> String {
        leadDays == 30 ? "1 month" : "\(leadDays / 7) week\(leadDays == 7 ? "" : "s")"
    }
}

public struct UpkeepBook: Codable, Equatable, Sendable {
    /// Soonest first.
    public let jobs: [UpkeepJob]
    /// Newest first.
    public let history: [UpkeepEntry]
    public let reminders: UpkeepReminders

    public init(jobs: [UpkeepJob] = [], history: [UpkeepEntry] = [], reminders: UpkeepReminders = UpkeepReminders()) {
        self.jobs = jobs
        self.history = history
        self.reminders = reminders
    }

    /// Overdue jobs, and those due within a number of days.
    public func due(within days: Int, of today: String) -> [UpkeepJob] {
        jobs.filter { UpkeepDates.days(from: today, to: $0.dueDate) <= days }
    }

    /// What Home shows. Empty when the family has turned reminders off.
    public func reminders(on today: String) -> [UpkeepJob] {
        reminders.enabled ? due(within: reminders.leadDays, of: today) : []
    }

    public func spentInTheLastYear(to today: String) -> Int {
        let start = UpkeepDates.adding(months: -12, to: today)
        return history.filter { $0.doneOn > start && $0.doneOn <= today }.reduce(0) { $0 + $1.costPence }
    }

    public func summary(on today: String) -> String {
        let overdue = due(within: -1, of: today).count
        let coming = due(within: 30, of: today).count - overdue
        if overdue > 0 { return "\(overdue) overdue" + (coming > 0 ? ", \(coming) coming up" : "") }
        if coming > 0 { return "\(coming) coming up" }
        return jobs.isEmpty ? "Services, checks and renewals" : "Nothing due this month"
    }
}

/// Upkeep uses whole household days, written as `yyyy-MM-dd`.
public enum UpkeepDates {
    private static let calendar = Calendar(identifier: .gregorian)

    public static func days(from start: String, to end: String) -> Int {
        guard let start = APIDate.day.date(from: start), let end = APIDate.day.date(from: end) else { return 0 }
        return calendar.dateComponents([.day], from: start, to: end).day ?? 0
    }

    /// A short month ends early, as on the server: a month after 31 January is the last day of February.
    public static func adding(months: Int, to day: String) -> String {
        guard let date = APIDate.day.date(from: day), let next = calendar.date(byAdding: .month, value: months, to: date) else { return day }
        return APIDate.dayString(next)
    }

    /// "8 January 2027"
    public static func text(_ day: String) -> String {
        guard let date = APIDate.day.date(from: day) else { return day }
        return date.formatted(.dateTime.day().month(.wide).year().locale(Money.locale))
    }

    /// "3 days overdue", "Due tomorrow", "Due in 12 days" or "Due 8 March 2027"
    public static func dueText(_ day: String, today: String) -> String {
        switch days(from: today, to: day) {
        case ..<(-1): return "\(-days(from: today, to: day)) days overdue"
        case -1: return "1 day overdue"
        case 0: return "Due today"
        case 1: return "Due tomorrow"
        case 2...30: return "Due in \(days(from: today, to: day)) days"
        default: return "Due \(text(day))"
        }
    }

    public static func repeatText(_ months: Int) -> String {
        switch months {
        case 0: return "Never"
        case 1: return "Every month"
        case 12: return "Every year"
        case let months where months.isMultiple(of: 12): return "Every \(months / 12) years"
        default: return "Every \(months) months"
        }
    }
}

/// A common job to start from.
public struct UpkeepIdea: Identifiable, Sendable {
    public let name: String
    public let repeatMonths: Int
    let symbol: String
    let keyword: String
    public var id: String { name }

    public static let all = [
        UpkeepIdea(name: "Boiler service", repeatMonths: 12, symbol: "flame", keyword: "boiler"),
        UpkeepIdea(name: "Car MOT", repeatMonths: 12, symbol: "car", keyword: "car"),
        UpkeepIdea(name: "Test smoke alarms", repeatMonths: 6, symbol: "smoke", keyword: "smoke"),
        UpkeepIdea(name: "Clear the gutters", repeatMonths: 12, symbol: "house", keyword: "gutter"),
        UpkeepIdea(name: "Chimney sweep", repeatMonths: 12, symbol: "fireplace", keyword: "chimney"),
        UpkeepIdea(name: "Appliance warranty", repeatMonths: 0, symbol: "refrigerator", keyword: "warranty")
    ]

    /// Matches whole words, so "Carpet clean" is not a car but "Car tax" is.
    static func symbol(for name: String) -> String {
        let words = name.lowercased().split { !$0.isLetter }.map(String.init)
        return all.first { idea in
            words.contains { $0 == idea.keyword || $0 == idea.keyword + "s" }
        }?.symbol ?? "wrench.and.screwdriver"
    }
}
