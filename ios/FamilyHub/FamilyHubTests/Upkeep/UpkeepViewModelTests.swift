import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class UpkeepViewModelTests: XCTestCase {
    private let boiler = UpkeepJob(id: "boiler", UpkeepJobRequest(name: "Boiler service", dueDate: "2027-01-08", repeatMonths: 12, costPence: 9_500))

    private func makeModel() async -> (UpkeepViewModel, FakeAPIClient) {
        let client = FakeAPIClient()
        client.upkeepBook = UpkeepBook(jobs: [boiler])
        let model = UpkeepViewModel(apiClient: client)
        await model.load()
        return (model, client)
    }

    func testCompletingOffersUndo() async {
        let (model, _) = await makeModel()
        let saved = await model.complete(boiler, UpkeepCompletion(id: "done", doneOn: "2026-12-27"))
        XCTAssertTrue(saved)
        XCTAssertEqual(model.undo, UpkeepUndo(entryID: "done", name: "Boiler service"))
        XCTAssertEqual(model.history(jobID: "boiler").map(\.id), ["done"])
        await model.undoCompletion(entryID: "done")
        XCTAssertNil(model.undo)
        XCTAssertTrue(model.book.history.isEmpty)
    }

    func testFailedCompletionChangesNothing() async {
        let (model, client) = await makeModel()
        client.upkeepChangeError = APIError.offline
        let saved = await model.complete(boiler, UpkeepCompletion(id: "done", doneOn: "2026-12-27"))
        XCTAssertFalse(saved)
        XCTAssertNil(model.undo)
        XCTAssertNotNil(model.actionError)
    }

    func testFailedUndoCanBeTriedAgain() async {
        let (model, client) = await makeModel()
        _ = await model.complete(boiler, UpkeepCompletion(id: "done", doneOn: "2026-12-27"))
        client.upkeepChangeError = APIError.offline
        await model.undoCompletion(entryID: "done")
        XCTAssertNotNil(model.undo)
    }

    func testFailedRefreshKeepsTheList() async {
        let (model, client) = await makeModel()
        client.upkeepError = APIError.offline
        await model.load()
        XCTAssertEqual(model.book.jobs, [boiler])
        XCTAssertNotNil(model.actionError)
    }

    func testSummaryWhenUnavailable() async {
        let client = FakeAPIClient()
        client.upkeepError = APIError.offline
        let model = UpkeepViewModel(apiClient: client)
        XCTAssertEqual(model.summary, "Loading home upkeep")
        await model.load()
        XCTAssertEqual(model.summary, "Home upkeep unavailable")
    }

    func testDraftAllowsNoCostButNotNonsense() async {
        var draft = UpkeepDraft()
        XCTAssertNil(draft.request)
        draft.use(UpkeepIdea.all[2])
        XCTAssertEqual(draft.request?.name, "Test smoke alarms")
        XCTAssertEqual(draft.request?.repeatMonths, 6)
        XCTAssertEqual(draft.request?.costPence, 0)
        draft.cost = "lots"
        XCTAssertNil(draft.request)
        XCTAssertEqual(UpkeepDraft(boiler).request, UpkeepJobRequest(name: "Boiler service", dueDate: "2027-01-08", repeatMonths: 12, costPence: 9_500))
    }

    func testDemoFollowsTheServerRules() async throws {
        var demo = DemoUpkeep()
        let job = try demo.save(id: nil, UpkeepJobRequest(name: "Warranty", dueDate: "2027-01-01"))
        try demo.complete(jobID: job.id, UpkeepCompletion(id: "done", doneOn: "2026-12-27"))
        XCTAssertFalse(demo.book.jobs.contains { $0.id == job.id })
        try demo.undo(entryID: "done")
        XCTAssertTrue(demo.book.jobs.contains(job))
    }
}
