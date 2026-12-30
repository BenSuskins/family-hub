import Foundation

/// Questions Siri can answer aloud. Anyone in the room can hear the answers, so
/// they give the times of events and trips but not their names.
public nonisolated enum SiriQuestion: String, CaseIterable, Sendable {
    case today, bins, leave, chores, lowStock
}

public struct SiriAnswer {
    public let lines: [String]
    public let spoken: String

    init(_ lines: [String], empty: String) {
        self.lines = lines
        spoken = SiriNames.summary(lines, empty: empty)
    }
}

extension SiriActionService {
    public func answer(_ question: SiriQuestion) async throws -> SiriAnswer {
        switch question {
        case .today: return try await plan()
        case .bins: return try await bins()
        case .leave: return try await leave()
        case .chores: return SiriAnswer(try await myChores().map(\.name), empty: "You have no chores due today or overdue.")
        case .lowStock:
            let lines = try await inventory().flatMap { area in area.lowItems.map { "\($0.name) in \(area.name): \($0.statusLabel)" } }
            return SiriAnswer(lines, empty: "No tracked items are low in stock.")
        }
    }

    private func plan() async throws -> SiriAnswer {
        let stats = try await client.fetchWidgetDashboard()
        let day = HouseholdDay(stats: stats, now: now())
        var lines: [String] = []
        if stats.unavailable.contains("calendar") {
            lines.append("The calendar is not available")
        } else {
            let left = stats.events.filter { $0.allDay || ($0.endTime ?? $0.startTime) > now() }
            if !left.isEmpty { lines.append(left.count == 1 ? "1 event today" : "\(left.count) events today") }
            if let next = left.filter({ !$0.allDay && $0.startTime > now() }).min(by: { $0.startTime < $1.startTime }) {
                lines.append("The next one starts at \(HubWidgetData.clock(next.startTime, in: day.timezone))")
            }
        }
        let chores = stats.choresDueToday + stats.choresOverdue
        if stats.unavailable.contains("chores") { lines.append("Chores are not available") }
        else if chores > 0 { lines.append(chores == 1 ? "1 chore to do" : "\(chores) chores to do") }
        if stats.unavailable.contains("meals") { lines.append("The meal plan is not available") }
        else if let dinner = stats.todayMeals.first(where: { $0.mealType == "dinner" }) { lines.append("Dinner is \(dinner.name)") }
        if !stats.binCollectionsTomorrow.isEmpty {
            lines.append("Bins go out tonight: \(stats.binCollectionsTomorrow.names)")
        }
        return SiriAnswer(lines, empty: "Nothing is planned for the rest of today.")
    }

    private func bins() async throws -> SiriAnswer {
        let stats = try await client.fetchWidgetDashboard()
        guard !stats.unavailable.contains("bins") else { throw SiriActionError.invalid("The bin calendar is not available.") }
        guard let next = stats.nextBinCollections.first else { return SiriAnswer([], empty: "Family Hub has no bin days coming up.") }
        let names = stats.nextBinCollections.names
        let day = HouseholdDay(stats: stats, now: now()).name(of: next.date)
        return SiriAnswer(["\(names). They are collected \(["Today", "Tomorrow"].contains(day) ? day.lowercased() : "on \(day)")"], empty: "")
    }

    private func leave() async throws -> SiriAnswer {
        async let home = client.fetchHomeInfo()
        let departures = try await client.fetchDepartures()
        guard departures.status != "setup_required" else { throw SiriActionError.invalid("Set your home address in Family Hub first.") }
        let zone = TimeZone(identifier: try await home.timezone) ?? .current
        guard let trip = departures.upcoming(at: now()).first else { return SiriAnswer([], empty: "You have nowhere to be for the rest of today.") }
        let start = HubWidgetData.clock(trip.start, in: zone)
        let leaveAt = trip.leaveAt <= now() ? "Leave now" : "Leave at \(HubWidgetData.clock(trip.leaveAt, in: zone))"
        return SiriAnswer(["\(leaveAt) for your event at \(start)"], empty: "")
    }

    // MARK: - Quick updates

    /// The signed-in person's unfinished goals that need one tap. The others open in the app.
    public func loggableGoals() async throws -> [GoalsWidgetData.Item] {
        async let user = client.fetchMe()
        async let goals = client.fetchGoals()
        return try await GoalsWidgetData.from(goals: goals, userID: user.id, capturedAt: now()).items(at: now()).filter { $0.action != .open }
    }

    /// Logs an amount, or 1, for a counting goal. Marks any other goal done.
    public func logGoal(id: String, amount: Double? = nil) async throws -> Goal {
        guard let item = try await loggableGoals().first(where: { $0.id == id }) else {
            throw SiriActionError.invalid("That goal is finished, or needs logging in Family Hub.")
        }
        guard (amount ?? 1) > 0 else { throw SiriActionError.invalid("Use an amount above zero.") }
        let request = GoalProgressRequest(periodID: item.periodID, amount: item.action == .addOne ? amount ?? 1 : nil)
        do {
            return try await write { try await self.client.logGoalProgress(goalID: id, request) }
        } catch SiriActionError.uncertain {
            let saved = try? await client.fetchGoals().first { $0.openPeriods.contains { $0.entries.contains { $0.id == request.id } } }
            guard let saved else { throw SiriActionError.uncertain }
            return saved
        }
    }

    /// Marks a job done today, at its usual cost.
    public func completeUpkeep(id: String) async throws -> UpkeepJob {
        let today = try await day(nil).key
        let book = try await client.fetchUpkeep()
        guard let job = book.jobs.first(where: { $0.id == id }) else { throw SiriActionError.invalid("That job is no longer in Home upkeep.") }
        // Asking twice would otherwise move the next one on by another year.
        guard !book.history.contains(where: { $0.jobID == id && $0.doneOn == today }) else {
            throw SiriActionError.invalid("\(job.name) is already marked done today.")
        }
        let completion = UpkeepCompletion(id: UUID().uuidString, doneOn: today, costPence: job.costPence)
        do {
            try await write { try await self.client.completeUpkeepJob(id: id, completion) }
        } catch SiriActionError.uncertain {
            guard try await client.fetchUpkeep().history.contains(where: { $0.id == completion.id }) else { throw SiriActionError.uncertain }
        }
        return job
    }
}
