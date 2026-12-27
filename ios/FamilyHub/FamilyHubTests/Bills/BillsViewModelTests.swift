import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class BillsViewModelTests: XCTestCase {
    private let rent = BillRequest(name: "Rent", category: .housing, amountPence: 100_000, period: .monthly)

    private func makeClient(split: BillSplit = .equal, pay: Int = 150_000) -> FakeAPIClient {
        let client = FakeAPIClient()
        client.usersResult = .success(["ben", "alex", "sam"].map { User(id: $0, name: $0.capitalized, email: "", avatarURL: "", role: "member") })
        client.billBook = BillBook(bills: [Bill(id: "rent", rent)], people: [
            BillPerson(userID: "ben", payPence: 200_000, period: .monthly, share: 60),
            BillPerson(userID: "alex", payPence: pay, period: .monthly, share: 40)
        ], split: split)
        return client
    }

    func testSummarySaysWhatIsLeft() async {
        let client = makeClient()
        let model = BillsViewModel(apiClient: client)
        XCTAssertEqual(model.summary, "Loading bills")
        await model.load()
        XCTAssertEqual(model.summary, "£2,500 left a month")
        XCTAssertEqual(model.usersToAdd.map(\.id), ["sam"])
        client.billBook = BillBook(bills: client.billBook.bills)
        await model.load()
        XCTAssertEqual(model.summary, "£1,000 a month")
        client.billBook = BillBook()
        await model.load()
        XCTAssertEqual(model.summary, "Add your direct debits")
    }

    func testSplitSummaryNamesTheSplitInUse() async {
        for (split, pay, text) in [
            (BillSplit.equal, 1, "Shared bills are split equally."),
            (.income, 1, "Shared bills are split by income."),
            (.income, 0, "Shared bills are split equally until everyone has added their pay."),
            (.custom, 1, "Shared bills are split Ben 60% and Alex 40%.")
        ] {
            let model = BillsViewModel(apiClient: makeClient(split: split, pay: pay))
            await model.load()
            XCTAssertEqual(model.splitSummary, text)
        }
    }

    func testSavingShowsTheNewBill() async {
        let client = makeClient()
        let model = BillsViewModel(apiClient: client)
        await model.load()
        let saved = await model.save(BillRequest(name: "Gym", category: .other, amountPence: 2_500, period: .monthly), id: nil)
        XCTAssertTrue(saved)
        XCTAssertEqual(model.book.bills.map(\.name), ["Rent", "Gym"])
    }

    func testFailedChangeKeepsTheBillsAndReportsTheError() async {
        let client = makeClient()
        let model = BillsViewModel(apiClient: client)
        await model.load()
        client.billChangeError = APIError.offline
        let deleted = await model.delete(id: "rent")
        XCTAssertFalse(deleted)
        XCTAssertNotNil(model.actionError)
        XCTAssertEqual(model.book.bills.map(\.id), ["rent"])
    }

    func testFailedReloadAfterSavingDoesNotAskToSaveAgain() async {
        let client = makeClient()
        let model = BillsViewModel(apiClient: client)
        await model.load()
        client.billsError = APIError.offline
        let saved = await model.save(rent, id: nil)
        XCTAssertTrue(saved)
        XCTAssertEqual(client.billRequests.count, 1)
        XCTAssertNotNil(model.actionError)
    }

    func testOlderLoadDoesNotReplaceANewerOne() async {
        let client = makeClient()
        let model = BillsViewModel(apiClient: client)
        client.beforeFetchBills = { [weak client] in
            client?.beforeFetchBills = nil
            client?.billBook = BillBook()
            await model.load()
        }
        await model.load()
        XCTAssertTrue(model.book.bills.isEmpty)
    }

    func testDraftNeedsANameAndAnAmount() async {
        var draft = BillDraft()
        XCTAssertNil(draft.request)
        draft.name = " Gym "
        XCTAssertNil(draft.request)
        draft.amount = "0"
        XCTAssertNil(draft.request)
        draft.amount = "£480"
        XCTAssertEqual(draft.request?.name, "Gym")
        XCTAssertEqual(draft.request?.amountPence, 48_000)
        XCTAssertEqual(draft.hint, "That’s £5,760 a year.")
        draft.due = 20
        draft.period = .yearly
        XCTAssertEqual(draft.due, 0)
        XCTAssertEqual(draft.hint, "That’s £40 a month.")
    }
}
