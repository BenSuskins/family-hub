import Foundation
import WidgetKit
import FamilyHubKit

/// Keeps the Today widget in step with the app.
///
/// WidgetKit budgets a widget to a few dozen timeline refreshes a day — nowhere
/// near enough to track a family's day as it happens. The app closes that gap.
/// It publishes a snapshot every time Home loads, which is also where it
/// already fetches the dashboard and today's calendar together, and tells
/// WidgetKit to redraw whenever a chore changes. So the widget is usually
/// rendering data the app fetched rather than spending its own budget.
enum WidgetPublisher {

    static func publish(stats: DashboardStats, events: [CalendarEvent], users: [String: User]) {
        TodayWidgetCache.save(TodayWidgetData.from(stats: stats, events: events, users: users))
        TodayWidgetCache.clearChoreFailure()
        reload()
    }

    /// A chore was completed in the app. Drop it from the snapshot so the
    /// widget matches what the user just saw, rather than waiting for the next
    /// Home load to correct it.
    static func completed(choreID: String) {
        TodayWidgetCache.clearPendingChore()
        TodayWidgetCache.clearChoreFailure()
        if let cached = TodayWidgetCache.load() {
            TodayWidgetCache.save(cached.removing(choreID: choreID))
        }
        reload()
    }

    /// A chore was added, edited or deleted. What's due today has changed in a
    /// way the app can't patch into the snapshot, so mark it stale and let the
    /// widget refetch.
    static func invalidate() {
        TodayWidgetCache.clearPendingChore()
        TodayWidgetCache.clearChoreFailure()
        TodayWidgetCache.invalidate()
        reload()
    }

    /// Goals loaded or changed in the app. Skipped once signed out, because a
    /// request can finish after the shared data was cleared.
    static func publish(goals: [Goal], userID: String?) {
        guard SharedContainer.isConfigured else { return }
        GoalsWidgetCache.forgetRecorded(in: goals)
        GoalsWidgetCache.save(GoalsWidgetData.from(goals: goals, userID: userID))
        WidgetCenter.shared.reloadTimelines(ofKind: WidgetKind.goals)
    }

    /// Sign-out. The widget must not carry on showing the family's day to
    /// whoever picks the phone up next.
    static func clear() {
        TodayWidgetCache.clear()
        GoalsWidgetCache.clear()
        reload()
    }

    private static func reload() {
        WidgetCenter.shared.reloadAllTimelines()
    }
}
