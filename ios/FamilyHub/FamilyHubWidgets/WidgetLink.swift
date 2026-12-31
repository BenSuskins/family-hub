import Foundation
import FamilyHubKit

/// Where a widget row sends you when it's tapped.
///
/// Non-optional on purpose: these are compile-time constants, and a widget that
/// silently drops its links is harder to notice than a build that won't produce
/// one. The app routes them in `ContentView.onOpenURL`.
enum WidgetLink {
    static let today = URL(string: "familyhub://today")!
    static let calendar = URL(string: "familyhub://calendar")!
    static let meals = URL(string: "familyhub://meals")!
    static let recipes = URL(string: "familyhub://recipes")!
    static let goals = URL(string: "familyhub://goals")!
    static func hub(_ source: HubWidgetSource) -> URL { URL(string: "familyhub://\(source.destination)") ?? today }
    /// The recipe itself when dinner comes from one, or the meal plan.
    static func dinner(_ meal: TodayWidgetData.Meal?) -> URL {
        meal?.recipeID.map { recipes.appending(path: $0) } ?? meals
    }
    static func goal(_ id: String) -> URL { goals.appending(path: id) }
}
