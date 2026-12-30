import AppIntents
import Foundation
import FamilyHubKit

/// One intent for every question, because Apple limits how many can have a ready-made phrase.
struct AskFamilyHubIntent: AppIntent {
    nonisolated static var title: LocalizedStringResource { "Ask a Question" }
    nonisolated static var description: IntentDescription {
        "Hear today's plan, which bins go out, when to leave, your chores or what is running low. Event names are not read out."
    }
    nonisolated static var authenticationPolicy: IntentAuthenticationPolicy { .alwaysAllowed }
    @Parameter(title: "Question", requestValueDialog: "What would you like to know?")
    var question: SiriQuestionType

    static var parameterSummary: some ParameterSummary { Summary("Ask \(\.$question)") }

    @MainActor
    func perform() async throws -> some IntentResult & ProvidesDialog & ReturnsValue<[String]> {
        guard let question = SiriQuestion(rawValue: question.rawValue) else { throw SiriActionError.invalid("Ask another question.") }
        let answer = try await SiriEnvironment.service().answer(question)
        return .result(value: answer.lines, dialog: "\(answer.spoken)")
    }
}

struct LogGoalIntent: AppIntent {
    nonisolated static var title: LocalizedStringResource { "Log a Goal" }
    nonisolated static var description: IntentDescription { "Add progress to one of your goals, or mark it done." }
    nonisolated static var authenticationPolicy: IntentAuthenticationPolicy { .alwaysAllowed }
    @Parameter(title: "Goal", requestValueDialog: "Which goal?") var goal: GoalEntity
    @Parameter(title: "Amount", description: "Leave empty to add 1.") var amount: Double?

    static var parameterSummary: some ParameterSummary { Summary("Log \(\.$goal)") { \.$amount } }

    @MainActor
    func perform() async throws -> some IntentResult & ProvidesDialog {
        let service = try SiriEnvironment.service()
        try await SiriEnvironment.validate(scope: goal.scope, service: service)
        let saved = try await service.logGoal(id: goal.rawID, amount: amount)
        if let cached = GoalsWidgetCache.load() { GoalsWidgetCache.save(cached.updating(with: saved)) }
        SiriEnvironment.changed()
        guard let period = saved.focusPeriod else { return .result(dialog: "Logged \(saved.title).") }
        return .result(dialog: period.isComplete ? "Logged. You have hit your goal: \(saved.title)." : "Logged \(saved.title). \(saved.progressText(period)).")
    }
}

struct CompleteUpkeepIntent: AppIntent {
    nonisolated static var title: LocalizedStringResource { "Mark a Job Done" }
    nonisolated static var description: IntentDescription { "Mark a home upkeep job done today, at its usual cost." }
    nonisolated static var authenticationPolicy: IntentAuthenticationPolicy { .alwaysAllowed }
    @Parameter(title: "Job", requestValueDialog: "Which job is done?") var job: UpkeepEntity

    static var parameterSummary: some ParameterSummary { Summary("Mark \(\.$job) done") }

    @MainActor
    func perform() async throws -> some IntentResult & ProvidesDialog {
        let service = try SiriEnvironment.service()
        try await SiriEnvironment.validate(scope: job.scope, service: service)
        let saved = try await service.completeUpkeep(id: job.rawID)
        SiriEnvironment.changed()
        return .result(dialog: "Marked \(saved.name) done today.")
    }
}
