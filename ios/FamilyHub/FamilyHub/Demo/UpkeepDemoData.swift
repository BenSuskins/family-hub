import Foundation
import FamilyHubKit

/// Follows the server's rules, so the demo behaves like a real household.
struct DemoUpkeep {
    private struct Undo { let entryID: String; let job: UpkeepJob }

    private var jobs: [UpkeepJob]
    private var history: [UpkeepEntry]
    private var completed: [Undo] = []
    var reminders = UpkeepReminders(pushAvailable: true)

    init(today: Date = Date()) {
        func day(_ offset: Int) -> String {
            APIDate.dayString(Calendar(identifier: .gregorian).date(byAdding: .day, value: offset, to: today) ?? today)
        }
        jobs = [
            UpkeepJob(id: "demo-smoke", UpkeepJobRequest(name: "Test smoke alarms", dueDate: day(-3), repeatMonths: 6)),
            UpkeepJob(id: "demo-boiler", UpkeepJobRequest(name: "Boiler service", dueDate: day(12), repeatMonths: 12, costPence: 9_500, contact: "Local gas engineer")),
            UpkeepJob(id: "demo-mot", UpkeepJobRequest(name: "Car MOT", dueDate: day(24), repeatMonths: 12, costPence: 5_485)),
            UpkeepJob(id: "demo-gutters", UpkeepJobRequest(name: "Clear the gutters", dueDate: day(71), repeatMonths: 12, costPence: 7_000))
        ]
        history = [
            UpkeepEntry(id: "demo-done-1", jobID: "demo-smoke", name: "Test smoke alarms", doneOn: day(-186)),
            UpkeepEntry(id: "demo-done-2", jobID: "demo-boiler", name: "Boiler service", doneOn: day(-353), costPence: 9_000)
        ]
    }

    var book: UpkeepBook {
        UpkeepBook(jobs: jobs.sorted { ($0.dueDate, $0.name) < ($1.dueDate, $1.name) },
                   history: history.sorted { $0.doneOn > $1.doneOn }, reminders: reminders)
    }

    mutating func save(id: String?, _ request: UpkeepJobRequest) throws -> UpkeepJob {
        let job = UpkeepJob(id: id ?? UUID().uuidString, request)
        if id == nil {
            jobs.append(job)
        } else if let index = jobs.firstIndex(where: { $0.id == id }) {
            jobs[index] = job
        } else {
            throw APIError.notFound
        }
        return job
    }

    mutating func delete(id: String) throws {
        guard jobs.contains(where: { $0.id == id }) else { throw APIError.notFound }
        jobs.removeAll { $0.id == id }
        completed.removeAll { $0.job.id == id }
        history = history.map {
            $0.jobID == id ? UpkeepEntry(id: $0.id, jobID: nil, name: $0.name, doneOn: $0.doneOn, costPence: $0.costPence) : $0
        }
    }

    mutating func complete(jobID: String, _ completion: UpkeepCompletion) throws {
        if history.contains(where: { $0.id == completion.id }) { return }
        guard let index = jobs.firstIndex(where: { $0.id == jobID }) else { throw APIError.notFound }
        let job = jobs[index]
        history.insert(UpkeepEntry(id: completion.id, jobID: jobID, name: job.name, doneOn: completion.doneOn, costPence: completion.costPence), at: 0)
        completed.append(Undo(entryID: completion.id, job: job))
        guard job.repeatMonths > 0 else {
            jobs.remove(at: index)
            return
        }
        jobs[index] = job.due(on: UpkeepDates.adding(months: job.repeatMonths, to: completion.doneOn))
    }

    mutating func undo(entryID: String) throws {
        guard let entry = history.first(where: { $0.id == entryID }) else { throw APIError.notFound }
        history.removeAll { $0.id == entryID }
        let latest = completed.last { $0.job.id == entry.jobID }
        completed.removeAll { $0.entryID == entryID }
        guard let latest, latest.entryID == entryID else { return }
        if let index = jobs.firstIndex(where: { $0.id == latest.job.id }) {
            jobs[index] = jobs[index].due(on: latest.job.dueDate)
        } else {
            jobs.append(latest.job)
        }
    }
}

private extension UpkeepJob {
    func due(on day: String) -> UpkeepJob {
        UpkeepJob(id: id, UpkeepJobRequest(name: name, dueDate: day, repeatMonths: repeatMonths, costPence: costPence, contact: contact))
    }
}

extension DemoAPIClient {
    func fetchUpkeep() async throws -> UpkeepBook { demoUpkeep.book }
    func createUpkeepJob(_ request: UpkeepJobRequest) async throws -> UpkeepJob { try demoUpkeep.save(id: nil, request) }
    func updateUpkeepJob(id: String, _ request: UpkeepJobRequest) async throws -> UpkeepJob { try demoUpkeep.save(id: id, request) }
    func deleteUpkeepJob(id: String) async throws { try demoUpkeep.delete(id: id) }
    func completeUpkeepJob(id: String, _ completion: UpkeepCompletion) async throws { try demoUpkeep.complete(jobID: id, completion) }
    func undoUpkeepCompletion(id: String) async throws { try demoUpkeep.undo(entryID: id) }
    func updateUpkeepReminders(_ reminders: UpkeepReminders) async throws { demoUpkeep.reminders = reminders }
}
