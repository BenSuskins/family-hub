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
        guard let client = await WidgetEnvironment.client() else { return .result() }
        try await GoalsWidgetSync.log(goalID: goalID, periodID: periodID, amount: addsOne ? 1 : nil) {
            WidgetCenter.shared.reloadTimelines(ofKind: WidgetKind.goals)
        } send: { request in
            try await client.logGoalProgress(goalID: goalID, request)
        }
        return .result()
    }
}
