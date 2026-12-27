import XCTest
@testable import FamilyHubKit

@MainActor
final class BillsTests: XCTestCase {
    private func bill(_ name: String, _ pence: Int, _ period: BillPeriod = .monthly, _ category: BillCategory = .housing, due: Int = 0, userID: String? = nil) -> Bill {
        Bill(id: name, BillRequest(name: name, category: category, amountPence: pence, period: period, due: due, userID: userID))
    }

    private let people = [
        BillPerson(userID: "ben", payPence: 300_000, period: .monthly, share: 70),
        BillPerson(userID: "alex", payPence: 1_200_000, period: .yearly, share: 30)
    ]

    func testYearlyBillsAndPayCountTowardsEachMonth() async {
        let book = BillBook(bills: [bill("Rent", 100_000), bill("Insurance", 24_000, .yearly, .insurance)], people: people)
        let month = BillBreakdown(book, period: .monthly)
        XCTAssertEqual(month.pay, 400_000)
        XCTAssertEqual(month.total, 102_000)
        XCTAssertEqual(month.left, 298_000)
        let year = BillBreakdown(book, period: .yearly)
        XCTAssertEqual(year.pay, 4_800_000)
        XCTAssertEqual(year.total, 1_224_000)
        XCTAssertEqual(year.groups.map(\.category), [.housing, .insurance])
    }

    func testEachSplitDividesOnlySharedBills() async {
        let bills = [bill("Rent", 100_000), bill("Phone", 1_000, .monthly, .communications, userID: "alex")]
        func paid(_ split: BillSplit) -> [Int] {
            BillBreakdown(BillBook(bills: bills, people: people, split: split), period: .monthly).people.map(\.bills)
        }
        XCTAssertEqual(paid(.equal), [50_000, 51_000])
        XCTAssertEqual(paid(.income), [75_000, 26_000])
        XCTAssertEqual(paid(.custom), [70_000, 31_000])
    }

    func testIncomeSplitIsEqualUntilEveryoneHasPay() async {
        let book = BillBook(bills: [bill("Rent", 100_000)], people: [people[0], BillPerson(userID: "alex", payPence: 0, period: .monthly)], split: .income)
        XCTAssertEqual(book.splitInUse, .equal)
        XCTAssertEqual(BillBreakdown(book, period: .monthly).people.map(\.bills), [50_000, 50_000])
    }

    func testPartsAlwaysAddUp() async {
        XCTAssertEqual(BillBreakdown.divide(100, weights: [1, 1, 1]).reduce(0, +), 100)
        XCTAssertEqual(BillBreakdown.divide(100, weights: [0, 0]), [0, 0])
        XCTAssertEqual(BillBreakdown.divide(100, weights: []), [])
    }

    func testNoPeopleStillShowsTheTotal() async {
        let breakdown = BillBreakdown(BillBook(bills: [bill("Rent", 100_000)]), period: .monthly)
        XCTAssertEqual(breakdown.total, 100_000)
        XCTAssertTrue(breakdown.people.isEmpty)
    }

    func testLargestCategoriesAndBillsComeFirst() async {
        let breakdown = BillBreakdown(BillBook(bills: [
            bill("Music", 1_099, .monthly, .subscriptions), bill("Water", 3_800, .monthly, .energy),
            bill("Gas", 14_250, .monthly, .energy), bill("Films", 1_099, .monthly, .subscriptions)
        ]), period: .monthly)
        XCTAssertEqual(breakdown.groups.map { $0.bills.map(\.name) }, [["Gas", "Water"], ["Films", "Music"]])
    }

    func testBillDetailSaysWhenItGoesOut() async {
        XCTAssertEqual(bill("Rent", 124_000, due: 1).detail, "£1,240 a month, on the 1st")
        XCTAssertEqual(bill("Films", 799, due: 12).detail, "£7.99 a month, on the 12th")
        XCTAssertEqual(bill("Phone", 1_400, due: 22).detail, "£14 a month, on the 22nd")
        XCTAssertEqual(bill("Car", 18_000, .yearly, due: 9).detail, "£180 a year, in September")
        XCTAssertEqual(bill("Gym", 2_500).detail, "£25 a month")
    }

    func testMoneyReadsWhatPeopleType() async {
        for (text, pence) in ["1240": 124_000, "£1,240.50": 124_050, " 7.9 ": 790, "0": 0, "1000000": 100_000_000] {
            XCTAssertEqual(Money.pence(from: text), pence, text)
        }
        for text in ["", "abc", "-5", "1.234", "7,99", "1,24", "1000000.01", "12.", "99999999999999999999"] {
            XCTAssertNil(Money.pence(from: text), text)
        }
        XCTAssertEqual(Money.editable(799), "7.99")
        XCTAssertEqual(Money.editable(124_000), "1240")
        XCTAssertEqual(Money.rounded(118_151), "£1,182")
    }

    func testServerJSONAndUnknownCategoryDecode() async throws {
        let json = #"{"bills":[{"id":"1","name":"Vet","category":"pets","amountPence":900,"period":"monthly","due":0,"userID":null}],"people":[{"userID":"ben","payPence":1,"period":"yearly","share":0}],"split":"custom"}"#
        let book = try JSONDecoder().decode(BillBook.self, from: Data(json.utf8))
        XCTAssertEqual(book.bills.first?.category, .other)
        XCTAssertNil(book.bills.first?.userID)
        XCTAssertEqual(book.split, .custom)
    }
}
