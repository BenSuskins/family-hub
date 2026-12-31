import Foundation

/// The app group shared by the iOS app, the share extension and the widget extension.
///
/// The app is the only process that can sign a user in, so it mirrors the server URL and the
/// long-lived API token here for the extensions to read.
///
/// `nonisolated` throughout, so a widget timeline provider can read it off the main actor.
public enum SharedContainer {
    public nonisolated static let appGroupID = "group.uk.co.suskins.familyhub"

    public enum Key {
        /// Long-lived API token from `POST /api/auth/exchange`.
        public nonisolated static let apiToken = "api_token"
        /// Family Hub server root, e.g. `https://hub.example.com`.
        public nonisolated static let baseURL = "baseURL"
        /// JSON-encoded ``TodayWidgetData`` last published by the app.
        public nonisolated static let todaySnapshot = "today_widget_snapshot"
        /// The last chore that a widget completion could not save.
        public nonisolated static let widgetChoreFailure = "today_widget_chore_failure"
        /// The chore currently waiting for the server to confirm completion.
        public nonisolated static let widgetChorePending = "today_widget_chore_pending"
        public nonisolated static let widgetChorePendingAt = "today_widget_chore_pending_at"
        /// JSON-encoded ``GoalsWidgetData`` last published by the app.
        public nonisolated static let goalsSnapshot = "goals_widget_snapshot"
        /// Progress the widget is sending or could not save, by goal.
        public nonisolated static let goalsWidgetLogs = "goals_widget_logs"
        /// JSON-encoded ``HubWidgetData`` by widget. Add the source's raw value.
        public nonisolated static let hubSnapshotPrefix = "hub_widget_snapshot_"
        /// Shopping ticks the widget is sending or could not save, by item.
        public nonisolated static let shoppingWidgetTicks = "shopping_widget_ticks"
        /// The signed-in person's train settings, copied from the app for the Trains widget.
        public nonisolated static let commutePreferences = "commute_widget_preferences"
        /// Names this phone when it asks the server to refresh its widgets.
        public nonisolated static let widgetDeviceID = "widget_device_id"
    }

    /// The shared defaults, or `nil` when the app group is unavailable — a
    /// missing entitlement, or a Linux CI run where suites aren't backed by a
    /// real container.
    public nonisolated static var defaults: UserDefaults? {
        UserDefaults(suiteName: appGroupID)
    }

    public nonisolated static var apiToken: String? {
        nonEmpty(defaults?.string(forKey: Key.apiToken))
    }

    public nonisolated static var baseURL: URL? {
        guard let raw = nonEmpty(defaults?.string(forKey: Key.baseURL)) else { return nil }
        return URL(string: raw)
    }

    /// Whether an extension has everything it needs to make an API call.
    /// Extensions check this to tell "not signed in yet" apart from "the
    /// request failed", which are very different things to put on a widget.
    public nonisolated static var isConfigured: Bool {
        baseURL != nil && apiToken != nil
    }

    /// Who is signed in, and where. Each sign-in gets a new token, so comparing
    /// this before and after a request shows whether the account changed.
    public nonisolated struct Session: Equatable, Sendable {
        let baseURL: String
        let token: String
    }

    public nonisolated static func session(in defaults: UserDefaults? = SharedContainer.defaults) -> Session? {
        guard let baseURL = nonEmpty(defaults?.string(forKey: Key.baseURL)), let token = nonEmpty(defaults?.string(forKey: Key.apiToken)) else { return nil }
        return Session(baseURL: baseURL, token: token)
    }

    private nonisolated static func nonEmpty(_ value: String?) -> String? {
        guard let value, !value.isEmpty else { return nil }
        return value
    }
}
