import Foundation

public enum BillPeriod: String, Codable, CaseIterable, Sendable {
    case monthly, yearly

    public var title: String { self == .monthly ? "Monthly" : "Yearly" }
    public var phrase: String { self == .monthly ? "a month" : "a year" }

    func perYear(_ pence: Int) -> Int { self == .monthly ? pence * 12 : pence }

    /// Turns a yearly amount into the amount for this period.
    func share(ofYear pence: Int) -> Int {
        self == .monthly ? Int((Double(pence) / 12).rounded()) : pence
    }
}

public enum BillCategory: String, Codable, CaseIterable, Sendable {
    case housing, energy, communications, insurance, transport, subscriptions, other

    /// A newer server can send a category that this app does not know.
    public init(from decoder: any Decoder) throws {
        self = BillCategory(rawValue: try decoder.singleValueContainer().decode(String.self)) ?? .other
    }

    public var title: String {
        switch self {
        case .housing: return "Housing"
        case .energy: return "Energy and water"
        case .communications: return "Phone, TV and internet"
        case .insurance: return "Insurance"
        case .transport: return "Transport"
        case .subscriptions: return "Subscriptions"
        case .other: return "Other"
        }
    }

    public var symbol: String {
        switch self {
        case .housing: return "house"
        case .energy: return "bolt"
        case .communications: return "wifi"
        case .insurance: return "umbrella"
        case .transport: return "car"
        case .subscriptions: return "play.rectangle"
        case .other: return "ellipsis"
        }
    }
}

public enum BillSplit: String, Codable, CaseIterable, Sendable {
    case equal, income, custom
}

/// A regular payment that goes out by itself, such as a direct debit.
public struct Bill: Codable, Identifiable, Equatable, Sendable {
    public let id: String
    public let name: String
    public let category: BillCategory
    public let amountPence: Int
    public let period: BillPeriod
    /// The day of the month for a monthly bill, or the month for a yearly one. 0 means not set.
    public let due: Int
    /// The only person who pays this bill. Nil means it is shared.
    public let userID: String?

    public init(id: String, _ request: BillRequest) {
        self.id = id
        name = request.name
        category = request.category
        amountPence = request.amountPence
        period = request.period
        due = request.due
        userID = request.userID
    }

    /// "£186 a month, on the 1st"
    public var detail: String {
        let amount = "\(Money.text(amountPence)) \(period.phrase)"
        guard let dueText = Self.dueText(due, period: period) else { return amount }
        return "\(amount), \(period == .monthly ? "on the" : "in") \(dueText)"
    }

    /// "1st" for a monthly bill, "September" for a yearly one, or nil when not set.
    public static func dueText(_ due: Int, period: BillPeriod) -> String? {
        switch period {
        case .monthly:
            guard (1...31).contains(due) else { return nil }
            let suffix = (11...13).contains(due) ? "th" : [1: "st", 2: "nd", 3: "rd"][due % 10] ?? "th"
            return "\(due)\(suffix)"
        case .yearly:
            guard (1...12).contains(due) else { return nil }
            var calendar = Calendar(identifier: .gregorian)
            calendar.locale = Money.locale
            return calendar.monthSymbols[due - 1]
        }
    }
}

public struct BillRequest: Encodable, Equatable, Sendable {
    public let name: String
    public let category: BillCategory
    public let amountPence: Int
    public let period: BillPeriod
    public let due: Int
    public let userID: String?

    public init(name: String, category: BillCategory, amountPence: Int, period: BillPeriod, due: Int = 0, userID: String? = nil) {
        self.name = name
        self.category = category
        self.amountPence = amountPence
        self.period = period
        self.due = due
        self.userID = userID
    }
}

/// Someone who pays the household's bills, with their take-home pay.
public struct BillPerson: Codable, Equatable, Sendable {
    public let userID: String
    public let payPence: Int
    public let period: BillPeriod
    /// A percentage, used only by the custom split.
    public let share: Int

    public init(userID: String, payPence: Int, period: BillPeriod, share: Int = 0) {
        self.userID = userID
        self.payPence = payPence
        self.period = period
        self.share = share
    }
}

public struct PayRequest: Encodable, Equatable, Sendable {
    public let payPence: Int
    public let period: BillPeriod

    public init(payPence: Int, period: BillPeriod) {
        self.payPence = payPence
        self.period = period
    }
}

public struct BillSplitRequest: Encodable, Equatable, Sendable {
    public let split: BillSplit
    public let shares: [String: Int]?

    public init(split: BillSplit, shares: [String: Int]? = nil) {
        self.split = split
        self.shares = shares
    }
}

public struct BillBook: Codable, Equatable, Sendable {
    public let bills: [Bill]
    public let people: [BillPerson]
    public let split: BillSplit

    public init(bills: [Bill] = [], people: [BillPerson] = [], split: BillSplit = .equal) {
        self.bills = bills
        self.people = people
        self.split = split
    }

    /// Splitting by income needs everyone's pay. Until then, shared bills are split equally.
    public var splitInUse: BillSplit {
        split == .income && people.contains { $0.payPence == 0 } ? .equal : split
    }
}

/// What comes in, what goes out and what is left, for a month or a year.
public struct BillBreakdown: Sendable {
    public struct Person: Identifiable, Equatable, Sendable {
        public let id: String
        public let pay: Int
        public let bills: Int
        public var left: Int { pay - bills }
    }

    public struct Group: Identifiable, Sendable {
        public let category: BillCategory
        public let total: Int
        /// Largest first.
        public let bills: [Bill]
        public var id: BillCategory { category }
    }

    public let pay: Int
    public let total: Int
    public let people: [Person]
    /// Largest first.
    public let groups: [Group]
    public var left: Int { pay - total }

    /// Amounts are worked out for a year first, so a yearly bill counts towards every month.
    public init(_ book: BillBook, period: BillPeriod) {
        let shared = book.bills.filter { $0.userID == nil }.reduce(0) { $0 + $1.yearly }
        let shares = Self.divide(shared, weights: Self.weights(book))
        people = zip(book.people, shares).map { person, share in
            let own = book.bills.filter { $0.userID == person.userID }.reduce(0) { $0 + $1.yearly }
            return Person(id: person.userID, pay: period.share(ofYear: person.period.perYear(person.payPence)),
                          bills: period.share(ofYear: own + share))
        }
        pay = period.share(ofYear: book.people.reduce(0) { $0 + $1.period.perYear($1.payPence) })
        total = period.share(ofYear: book.bills.reduce(0) { $0 + $1.yearly })
        groups = BillCategory.allCases.compactMap { category in
            let bills = book.bills.filter { $0.category == category }
                .sorted { ($1.yearly, $0.name) < ($0.yearly, $1.name) }
            guard !bills.isEmpty else { return nil }
            return Group(category: category, total: period.share(ofYear: bills.reduce(0) { $0 + $1.yearly }), bills: bills)
        }.sorted { $0.total > $1.total }
    }

    private static func weights(_ book: BillBook) -> [Int] {
        switch book.splitInUse {
        case .equal: return book.people.map { _ in 1 }
        case .income: return book.people.map { $0.period.perYear($0.payPence) }
        case .custom: return book.people.map(\.share)
        }
    }

    /// Divides an amount so that the parts always add up to it.
    static func divide(_ amount: Int, weights: [Int]) -> [Int] {
        var weightLeft = weights.reduce(0, +)
        var amountLeft = amount
        return weights.map { weight in
            guard weightLeft > 0 else { return 0 }
            let part = Int((Double(amountLeft) * Double(weight) / Double(weightLeft)).rounded())
            amountLeft -= part
            weightLeft -= weight
            return part
        }
    }
}

extension Bill {
    var yearly: Int { period.perYear(amountPence) }
}

/// Pounds and pence, stored as whole pence.
public enum Money {
    static let locale = Locale(identifier: "en_GB")
    private static let maximumPence = 100_000_000

    /// "£186" or "£7.99"
    public static func text(_ pence: Int) -> String {
        format(pence, digits: pence.isMultiple(of: 100) ? 0 : 2)
    }

    /// Rounded to whole pounds, for totals.
    public static func rounded(_ pence: Int) -> String {
        format(Int((Double(pence) / 100).rounded()) * 100, digits: 0)
    }

    /// The text to edit, without the pound sign.
    public static func editable(_ pence: Int) -> String {
        pence.isMultiple(of: 100) ? "\(pence / 100)" : String(format: "%d.%02d", pence / 100, pence % 100)
    }

    /// Reads "1240", "£1,240" or "7.99". Returns nil for anything else.
    public static func pence(from text: String) -> Int? {
        var text = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if text.hasPrefix("£") { text.removeFirst() }
        guard text.range(of: #"^([0-9]{1,3}(,[0-9]{3})+|[0-9]{1,9})(\.[0-9]{1,2})?$"#, options: .regularExpression) != nil else { return nil }
        let parts = text.replacingOccurrences(of: ",", with: "").split(separator: ".")
        guard let pounds = Int(parts[0]) else { return nil }
        let fraction = parts.count > 1 ? Int(parts[1].padding(toLength: 2, withPad: "0", startingAt: 0)) ?? 0 : 0
        let pence = pounds * 100 + fraction
        return pence <= maximumPence ? pence : nil
    }

    private static func format(_ pence: Int, digits: Int) -> String {
        (Decimal(pence) / 100).formatted(.currency(code: "GBP").precision(.fractionLength(digits)).locale(locale))
    }
}
