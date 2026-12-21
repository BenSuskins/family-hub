import Foundation
import AppIntents
import WidgetKit
import FamilyHubKit

/// Logs one step towards a goal from the widget. Hidden from Shortcuts because
/// it takes raw identifiers.
struct LogGoalProgressIntent: AppIntent {
    nonisolated static var title: LocalizedStringResource { "Log Goal Progress" }
    nonisolated static var description: IntentDescription {
        IntentDescription("Logs progress on a goal from the Goals widget.")
    }
    nonisolated static var isDiscoverable: Bool { false }

    @Parameter(title: "Goal")
    var goalID: String

    @Parameter(title: "Period")
    var periodID: String

    /// Counting goals add one. Others are marked as done.
    @Parameter(title: "Add One")
    var addsOne: Bool

    init() {}

    init(item: GoalsWidgetData.Item) {
        goalID = item.id
        periodID = item.periodID
        addsOne = item.action == .addOne
    }

    func perform() async throws -> some IntentResult {
        try await GoalsWidgetLogger.log(goalID: goalID, periodID: periodID, amount: addsOne ? 1 : nil)
        return .result()
    }
}

@MainActor
enum GoalsWidgetLogger {
    static func log(goalID: String, periodID: String, amount: Double?) async throws {
        guard let client = WidgetEnvironment.client(),
              let entryID = GoalsWidgetCache.begin(goalID: goalID, periodID: periodID) else { return }
        reload()
        defer { reload() }
        do {
            let goal = try await client.logGoalProgress(goalID: goalID, GoalProgressRequest(id: entryID, periodID: periodID, amount: amount))
            GoalsWidgetCache.finish(goalID: goalID)
            // Nothing is cached after signing out, so nothing is saved either.
            if let cached = GoalsWidgetCache.load() { GoalsWidgetCache.save(cached.updating(with: goal)) }
        } catch {
            GoalsWidgetCache.fail(goalID: goalID)
            throw error
        }
    }

    private static func reload() {
        WidgetCenter.shared.reloadTimelines(ofKind: WidgetKind.goals)
    }
}
