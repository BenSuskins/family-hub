import Foundation
import FamilyHubKit

/// Follows the server's rules, so the demo behaves like a real household.
struct DemoBills {
    private(set) var book: BillBook

    init(userID: String, otherID: String) {
        let bills = [
            BillRequest(name: "Mortgage", category: .housing, amountPence: 124_000, period: .monthly, due: 1),
            BillRequest(name: "Council tax", category: .housing, amountPence: 18_600, period: .monthly, due: 4),
            BillRequest(name: "Gas and electric", category: .energy, amountPence: 14_200, period: .monthly, due: 14),
            BillRequest(name: "Water", category: .energy, amountPence: 3_800, period: .monthly, due: 20),
            BillRequest(name: "Broadband", category: .communications, amountPence: 3_200, period: .monthly, due: 9),
            BillRequest(name: "Car insurance", category: .insurance, amountPence: 46_800, period: .yearly, due: 9),
            BillRequest(name: "Phone", category: .communications, amountPence: 1_400, period: .monthly, due: 22, userID: userID)
        ]
        book = BillBook(
            bills: bills.enumerated().map { Bill(id: "demo-bill-\($0.offset + 1)", $0.element) },
            people: [
                BillPerson(userID: userID, payPence: 265_000, period: .monthly),
                BillPerson(userID: otherID, payPence: 2_820_000, period: .yearly)
            ]
        )
    }

    mutating func save(id: String?, _ request: BillRequest) throws -> Bill {
        var bills = book.bills
        let bill = Bill(id: id ?? UUID().uuidString, request)
        if id == nil {
            bills.append(bill)
        } else if let index = bills.firstIndex(where: { $0.id == id }) {
            bills[index] = bill
        } else {
            throw APIError.notFound
        }
        change(bills: bills)
        return bill
    }

    mutating func delete(id: String) throws {
        guard book.bills.contains(where: { $0.id == id }) else { throw APIError.notFound }
        change(bills: book.bills.filter { $0.id != id })
    }

    mutating func savePay(userID: String, _ request: PayRequest) {
        var people = book.people
        let index = people.firstIndex { $0.userID == userID }
        let person = BillPerson(userID: userID, payPence: request.payPence, period: request.period, share: index.map { people[$0].share } ?? 0)
        if let index { people[index] = person } else { people.append(person) }
        change(people: people)
    }

    mutating func removePerson(userID: String) {
        let bills = book.bills.map { bill in
            guard bill.userID == userID else { return bill }
            return Bill(id: bill.id, BillRequest(name: bill.name, category: bill.category, amountPence: bill.amountPence, period: bill.period, due: bill.due))
        }
        book = BillBook(bills: bills, people: book.people.filter { $0.userID != userID }, split: .equal)
    }

    mutating func saveSplit(_ request: BillSplitRequest) {
        let people = book.people.map {
            BillPerson(userID: $0.userID, payPence: $0.payPence, period: $0.period, share: request.shares?[$0.userID] ?? 0)
        }
        change(people: people, split: request.split)
    }

    private mutating func change(bills: [Bill]? = nil, people: [BillPerson]? = nil, split: BillSplit? = nil) {
        book = BillBook(bills: bills ?? book.bills, people: people ?? book.people, split: split ?? book.split)
    }
}

extension DemoAPIClient {
    func fetchBills() async throws -> BillBook { demoBills.book }
    func createBill(_ request: BillRequest) async throws -> Bill { try demoBills.save(id: nil, request) }
    func updateBill(id: String, _ request: BillRequest) async throws -> Bill { try demoBills.save(id: id, request) }
    func deleteBill(id: String) async throws { try demoBills.delete(id: id) }
    func savePay(userID: String, _ request: PayRequest) async throws { demoBills.savePay(userID: userID, request) }
    func removeBillPerson(userID: String) async throws { demoBills.removePerson(userID: userID) }
    func saveBillSplit(_ request: BillSplitRequest) async throws { demoBills.saveSplit(request) }
}
