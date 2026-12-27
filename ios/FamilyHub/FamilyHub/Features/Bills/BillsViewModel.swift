import Foundation
import Observation
import FamilyHubKit

@Observable
@MainActor
final class BillsViewModel {
    private(set) var state: ViewState<BillBook> = .idle
    private(set) var users: [User] = []
    var actionError: APIError?
    /// Only the newest load may change the screen.
    private var latestLoad = 0
    private let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    var book: BillBook {
        guard case .loaded(let book) = state else { return BillBook() }
        return book
    }

    /// Family members whose pay is not part of the breakdown yet.
    var usersToAdd: [User] {
        users.filter { user in !book.people.contains { $0.userID == user.id } }
    }

    func user(_ id: String) -> User? { users.first { $0.id == id } }
    func name(_ id: String) -> String { user(id)?.name ?? "Someone" }

    /// The line under Bills in More.
    var summary: String {
        switch state {
        case .idle, .loading: return "Loading bills"
        case .failed: return "Bills unavailable"
        case .loaded(let book):
            let breakdown = BillBreakdown(book, period: .monthly)
            if book.bills.isEmpty { return "Add your direct debits" }
            if breakdown.pay == 0 { return "\(Money.rounded(breakdown.total)) a month" }
            return "\(Money.rounded(abs(breakdown.left))) \(breakdown.left < 0 ? "short" : "left") a month"
        }
    }

    /// Says how shared bills are divided, or nil when only one person pays.
    var splitSummary: String? {
        guard book.people.count > 1 else { return nil }
        switch book.splitInUse {
        case .equal where book.split == .income: return "Shared bills are split equally until everyone has added their pay."
        case .equal: return "Shared bills are split equally."
        case .income: return "Shared bills are split by income."
        case .custom:
            let shares = book.people.map { "\(name($0.userID)) \($0.share)%" }
            return "Shared bills are split \(shares.formatted(.list(type: .and)))."
        }
    }

    func load() async {
        latestLoad += 1
        let load = latestLoad
        if case .loaded = state {} else { state = .loading }
        do {
            async let users = apiClient.fetchUsers()
            async let book = apiClient.fetchBills()
            let loaded = try await (users, book)
            guard load == latestLoad else { return }
            self.users = loaded.0
            state = .loaded(loaded.1)
            actionError = nil
        } catch {
            guard load == latestLoad else { return }
            if Task.isCancelled {
                if case .loading = state { state = .idle }
            } else if case .loaded = state {
                actionError = .from(error)
            } else {
                state = .failed(.from(error))
            }
        }
    }

    func save(_ request: BillRequest, id: String?) async -> Bool {
        await change {
            if let id {
                _ = try await apiClient.updateBill(id: id, request)
            } else {
                _ = try await apiClient.createBill(request)
            }
        }
    }

    func delete(id: String) async -> Bool {
        await change { try await apiClient.deleteBill(id: id) }
    }

    func savePay(_ request: PayRequest, userID: String) async -> Bool {
        await change { try await apiClient.savePay(userID: userID, request) }
    }

    func removePerson(userID: String) async -> Bool {
        await change { try await apiClient.removeBillPerson(userID: userID) }
    }

    func saveSplit(_ request: BillSplitRequest) async -> Bool {
        await change { try await apiClient.saveBillSplit(request) }
    }

    /// Returns true once the server has saved the change, even if the reload after it fails.
    private func change(_ operation: () async throws -> Void) async -> Bool {
        do {
            try await operation()
        } catch {
            actionError = .from(error)
            return false
        }
        await load()
        return true
    }
}

/// What someone has typed so far for a bill.
struct BillDraft {
    var name = ""
    var amount = ""
    var category = BillCategory.housing
    /// A day and a month are not the same thing, so changing the period clears the date.
    var period = BillPeriod.monthly {
        didSet { if period != oldValue { due = 0 } }
    }
    var due = 0
    var userID: String?

    init() {}

    init(_ bill: Bill) {
        name = bill.name
        amount = Money.editable(bill.amountPence)
        category = bill.category
        period = bill.period
        due = bill.due
        userID = bill.userID
    }

    /// Nil until there is a name and an amount.
    var request: BillRequest? {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, name.count <= 100, let pence = Money.pence(from: amount), pence > 0 else { return nil }
        return BillRequest(name: name, category: category, amountPence: pence, period: period, due: due, userID: userID)
    }

    /// The same amount for the other period, such as "That’s £40 a month."
    var hint: String? {
        guard let pence = Money.pence(from: amount), pence > 0 else { return nil }
        let other = period == .monthly ? BillPeriod.yearly : .monthly
        let converted = period == .monthly ? pence * 12 : Int((Double(pence) / 12).rounded())
        return "That’s \(Money.text(converted)) \(other.phrase)."
    }
}
