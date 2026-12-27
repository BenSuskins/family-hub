import Foundation
import Observation
import FamilyHubKit

struct UpkeepUndo: Equatable {
    let entryID: String
    let name: String
}

@Observable
@MainActor
final class UpkeepViewModel {
    private(set) var state: ViewState<UpkeepBook> = .idle
    var actionError: APIError?
    /// The latest completion, offered for undo.
    private(set) var undo: UpkeepUndo?
    /// Only the newest load may change the screen.
    private var latestLoad = 0
    private let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    var book: UpkeepBook {
        guard case .loaded(let book) = state else { return UpkeepBook() }
        return book
    }

    var today: String { APIDate.dayString(Date()) }

    /// The line under Home upkeep in More.
    var summary: String {
        switch state {
        case .idle, .loading: return "Loading home upkeep"
        case .failed: return "Home upkeep unavailable"
        case .loaded(let book): return book.summary(on: today)
        }
    }

    func job(id: String) -> UpkeepJob? { book.jobs.first { $0.id == id } }
    func history(jobID: String) -> [UpkeepEntry] { book.history.filter { $0.jobID == jobID } }

    func load() async {
        latestLoad += 1
        let load = latestLoad
        if case .loaded = state {} else { state = .loading }
        do {
            let book = try await apiClient.fetchUpkeep()
            guard load == latestLoad else { return }
            state = .loaded(book)
            actionError = nil
            if let undo, !book.history.contains(where: { $0.id == undo.entryID }) { self.undo = nil }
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

    func save(_ request: UpkeepJobRequest, id: String?) async -> Bool {
        await change {
            if let id {
                _ = try await apiClient.updateUpkeepJob(id: id, request)
            } else {
                _ = try await apiClient.createUpkeepJob(request)
            }
        }
    }

    func delete(id: String) async -> Bool {
        await change { try await apiClient.deleteUpkeepJob(id: id) }
    }

    func complete(_ job: UpkeepJob, _ completion: UpkeepCompletion) async -> Bool {
        await change {
            try await apiClient.completeUpkeepJob(id: job.id, completion)
            undo = UpkeepUndo(entryID: completion.id, name: job.name)
        }
    }

    @discardableResult
    func undoCompletion(entryID: String) async -> Bool {
        await change {
            try await apiClient.undoUpkeepCompletion(id: entryID)
            if undo?.entryID == entryID { undo = nil }
        }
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

/// What someone has typed so far for an upkeep job.
struct UpkeepDraft {
    var name = ""
    var due = Date()
    var repeatMonths = 12
    var cost = ""
    var contact = ""

    init() {}

    init(_ job: UpkeepJob) {
        name = job.name
        due = APIDate.day.date(from: job.dueDate) ?? Date()
        repeatMonths = job.repeatMonths
        cost = job.costPence > 0 ? Money.editable(job.costPence) : ""
        contact = job.contact
    }

    mutating func use(_ idea: UpkeepIdea) {
        name = idea.name
        repeatMonths = idea.repeatMonths
    }

    /// Nil until there is a name and any cost makes sense.
    var request: UpkeepJobRequest? {
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let contact = contact.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty, name.count <= 100, contact.count <= 100, let pence = Self.pence(cost) else { return nil }
        return UpkeepJobRequest(name: name, dueDate: APIDate.dayString(due), repeatMonths: repeatMonths, costPence: pence, contact: contact)
    }

    /// An empty cost means there was none. Nil means it cannot be read.
    static func pence(_ cost: String) -> Int? {
        cost.trimmingCharacters(in: .whitespaces).isEmpty ? 0 : Money.pence(from: cost)
    }
}
