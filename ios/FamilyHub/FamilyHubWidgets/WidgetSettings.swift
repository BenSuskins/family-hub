import AppIntents
import WidgetKit
import FamilyHubKit

// The choices people see when they hold a widget and tap Edit Widget.

struct ChoresWidgetSettings: WidgetConfigurationIntent {
    nonisolated static var title: LocalizedStringResource { "Chores" }
    nonisolated static var description: IntentDescription { IntentDescription("Choose whose chores to show.") }

    /// Everyone's when empty.
    @Parameter(title: "Whose chores")
    var person: WidgetPerson?

    init() {}
}

struct GoalsWidgetSettings: WidgetConfigurationIntent {
    nonisolated static var title: LocalizedStringResource { "Goals" }
    nonisolated static var description: IntentDescription { IntentDescription("Choose which goal comes first.") }

    /// The goal that ends soonest when empty.
    @Parameter(title: "First goal")
    var goal: WidgetGoal?

    init() {}
}

struct TrainsWidgetSettings: WidgetConfigurationIntent {
    nonisolated static var title: LocalizedStringResource { "Trains" }
    nonisolated static var description: IntentDescription { IntentDescription("Choose which way to travel.") }

    @Parameter(title: "Direction", default: .commute)
    var direction: WidgetTrainDirection

    init() {}
}

nonisolated enum WidgetTrainDirection: String, AppEnum {
    case commute, toWork, toHome

    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Direction" }
    static var caseDisplayRepresentations: [WidgetTrainDirection: DisplayRepresentation] {
        [.commute: "Follow my commute", .toWork: "Always to work", .toHome: "Always to home"]
    }

    var chosen: CommuteDirection? {
        switch self {
        case .commute: nil
        case .toWork: .toWork
        case .toHome: .toHome
        }
    }
}

nonisolated struct WidgetPerson: AppEntity {
    let id: String
    let name: String

    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Person" }
    static var defaultQuery: WidgetPersonQuery { WidgetPersonQuery() }
    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(name)") }
}

nonisolated struct WidgetPersonQuery: EntityQuery {
    func entities(for identifiers: [String]) async throws -> [WidgetPerson] {
        let people = (try? await suggestedEntities()) ?? []
        // Keep the choice when the server is out of reach, or the widget would forget it.
        return identifiers.map { id in people.first { $0.id == id } ?? WidgetPerson(id: id, name: "Chosen person") }
    }

    func suggestedEntities() async throws -> [WidgetPerson] { try await WidgetEnvironment.people() }
}

nonisolated struct WidgetGoal: AppEntity {
    let id: String
    let title: String

    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Goal" }
    static var defaultQuery: WidgetGoalQuery { WidgetGoalQuery() }
    var displayRepresentation: DisplayRepresentation { DisplayRepresentation(title: "\(title)") }
}

nonisolated struct WidgetGoalQuery: EntityQuery {
    func entities(for identifiers: [String]) async throws -> [WidgetGoal] {
        let goals = (try? await suggestedEntities()) ?? []
        return identifiers.map { id in goals.first { $0.id == id } ?? WidgetGoal(id: id, title: "Chosen goal") }
    }

    func suggestedEntities() async throws -> [WidgetGoal] { await WidgetEnvironment.goalChoices() }
}
