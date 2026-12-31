import Foundation

/// WidgetKit kind identifiers, shared so the app can reload a widget by name
/// without duplicating the string the extension registers under. Getting these
/// out of step fails silently — the reload request simply matches nothing.
public enum WidgetKind {
    /// The combined day view: agenda, chores and the meal plan.
    public nonisolated static let today = "FamilyHubTodayWidget"
    public nonisolated static let tonight = "FamilyHubTonightWidget"
    public nonisolated static let mealPlan = "FamilyHubMealPlanWidget"
    public nonisolated static let upNext = "FamilyHubUpNextWidget"
    public nonisolated static let chores = "FamilyHubChoresWidget"
    /// Shows whatever matters most at the moment.
    public nonisolated static let rightNow = "FamilyHub.rightNow"
    public nonisolated static let goals = "FamilyHubGoalsWidget"
}
