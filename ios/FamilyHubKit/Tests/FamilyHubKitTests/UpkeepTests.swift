import XCTest
@testable import FamilyHubKit

@MainActor
final class UpkeepTests: XCTestCase {
    private let today = "2026-12-27"

    private func job(_ name: String, due: String) -> UpkeepJob {
        UpkeepJob(id: name, UpkeepJobRequest(name: name, dueDate: due))
    }

    func testDueTextUsesPlainWords() async {
        for (day, text) in [
            "2026-12-24": "3 days overdue", "2026-12-26": "1 day overdue", "2026-12-27": "Due today",
            "2026-12-28": "Due tomorrow", "2027-01-08": "Due in 12 days", "2027-03-08": "Due 8 March 2027"
        ] {
            XCTAssertEqual(UpkeepDates.dueText(day, today: today), text)
        }
    }

    func testNextDateMatchesTheServerInShortMonths() async {
        XCTAssertEqual(UpkeepDates.adding(months: 6, to: "2026-08-31"), "2027-02-28")
        XCTAssertEqual(UpkeepDates.adding(months: 12, to: "2028-02-29"), "2029-02-28")
        XCTAssertEqual(UpkeepDates.adding(months: 12, to: today), "2027-12-27")
    }

    func testDaysIgnoreClockChanges() async {
        XCTAssertEqual(UpkeepDates.days(from: "2027-03-27", to: "2027-03-29"), 2)
        XCTAssertEqual(UpkeepDates.days(from: "2026-10-26", to: "2026-10-24"), -2)
    }

    func testSummaryCountsOverdueAndComingUp() async {
        let overdue = job("Smoke alarms", due: "2026-12-24")
        let soon = job("Boiler", due: "2027-01-26")
        let later = job("Gutters", due: "2027-01-27")
        XCTAssertEqual(UpkeepBook().summary(on: today), "Services, checks and renewals")
        XCTAssertEqual(UpkeepBook(jobs: [later]).summary(on: today), "Nothing due this month")
        XCTAssertEqual(UpkeepBook(jobs: [soon, later]).summary(on: today), "1 coming up")
        XCTAssertEqual(UpkeepBook(jobs: [overdue]).summary(on: today), "1 overdue")
        XCTAssertEqual(UpkeepBook(jobs: [overdue, soon]).summary(on: today), "1 overdue, 1 coming up")
    }

    func testHomeFollowsTheReminderChoice() async {
        let jobs = [job("Late", due: "2026-12-01"), job("Edge", due: "2027-01-10"), job("After", due: "2027-01-11")]
        XCTAssertEqual(UpkeepBook(jobs: jobs).reminders(on: today).map(\.name), ["Late", "Edge"])
        XCTAssertEqual(UpkeepBook(jobs: jobs, reminders: UpkeepReminders(leadDays: 30)).reminders(on: today).count, 3)
        XCTAssertTrue(UpkeepBook(jobs: jobs, reminders: UpkeepReminders(enabled: false)).reminders(on: today).isEmpty)
    }

    func testSpendingCoversTwelveMonths() async {
        let history = [("a", "2026-12-27", 100), ("b", "2025-12-28", 20), ("c", "2025-12-27", 3)].map {
            UpkeepEntry(id: $0.0, jobID: nil, name: "Job", doneOn: $0.1, costPence: $0.2)
        }
        XCTAssertEqual(UpkeepBook(history: history).spentInTheLastYear(to: today), 120)
    }

    func testSymbolsMatchWholeWords() async {
        XCTAssertEqual(job("Annual boiler check", due: today).symbol, "flame")
        XCTAssertEqual(job("Clear the gutters", due: today).symbol, "house")
        XCTAssertEqual(job("Carpet clean", due: today).symbol, "wrench.and.screwdriver")
        for idea in UpkeepIdea.all { XCTAssertEqual(UpkeepIdea.symbol(for: idea.name), idea.symbol) }
    }

    func testRepeatAndLeadTitles() async {
        XCTAssertEqual([0, 3, 12, 24].map(UpkeepDates.repeatText), ["Never", "Every 3 months", "Every year", "Every 2 years"])
        XCTAssertEqual(UpkeepReminders.leadChoices.map { UpkeepReminders.title(leadDays: $0) }, ["1 week", "2 weeks", "1 month"])
    }

    func testServerJSONDecodes() async throws {
        let json = #"{"jobs":[{"id":"1","name":"Boiler","dueDate":"2027-01-08","repeatMonths":12,"costPence":9500,"contact":""}],"history":[{"id":"2","jobID":null,"name":"Old","doneOn":"2026-01-01","costPence":0}],"reminders":{"enabled":false,"leadDays":7,"pushAvailable":true}}"#
        let book = try JSONDecoder().decode(UpkeepBook.self, from: Data(json.utf8))
        XCTAssertEqual(book.jobs.first?.costPence, 9_500)
        XCTAssertNil(book.history.first?.jobID)
        XCTAssertEqual(book.reminders, UpkeepReminders(enabled: false, leadDays: 7, pushAvailable: true))
    }
}
