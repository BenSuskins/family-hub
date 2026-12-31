import Foundation

/// Progress sent from the widget. The entry identifier is saved before sending,
/// so tapping again after a lost reply cannot count twice.
public nonisolated struct GoalsWidgetLog: Codable, Equatable, Sendable {
    public enum Status: Sendable { case saving, failed }

    public let entryID: String
    public let periodID: String
    public let startedAt: Date
    public var failed: Bool

    /// What to show. Old attempts are hidden, but keep their identifier.
    public func status(at date: Date) -> Status? {
        let age = date.timeIntervalSince(startedAt)
        guard age >= 0 else { return nil }
        if failed { return age < 60 * 60 ? .failed : nil }
        return age < 3 * 60 ? .saving : nil
    }
}

/// Shares goals between the app and the widget. See ``TodayWidgetCache``.
public enum GoalsWidgetCache {
    public nonisolated static let freshFor = TodayWidgetCache.freshFor

    public nonisolated static func load(from defaults: UserDefaults? = SharedContainer.defaults) -> GoalsWidgetData? {
        decode(SharedContainer.Key.goalsSnapshot, from: defaults)
    }

    public nonisolated static func save(_ snapshot: GoalsWidgetData, to defaults: UserDefaults? = SharedContainer.defaults) {
        encode(snapshot, SharedContainer.Key.goalsSnapshot, to: defaults)
    }

    public nonisolated static func isFresh(_ snapshot: GoalsWidgetData, now: Date = Date()) -> Bool {
        let age = now.timeIntervalSince(snapshot.capturedAt)
        return age >= 0 && age < freshFor && !snapshot.isOutOfDate(at: now)
    }

    public nonisolated static func logs(from defaults: UserDefaults? = SharedContainer.defaults) -> [String: GoalsWidgetLog] {
        decode(SharedContainer.Key.goalsWidgetLogs, from: defaults) ?? [:]
    }

    /// Returns the entry identifier to send, or nil while an earlier tap is still saving.
    public nonisolated static func begin(goalID: String, periodID: String, now: Date = Date(), in defaults: UserDefaults? = SharedContainer.defaults) -> String? {
        var logs = Self.logs(from: defaults)
        let earlier = logs[goalID].flatMap { $0.periodID == periodID ? $0 : nil }
        if earlier?.status(at: now) == .saving { return nil }
        let log = GoalsWidgetLog(entryID: earlier?.entryID ?? UUID().uuidString, periodID: periodID, startedAt: now, failed: false)
        logs[goalID] = log
        encode(logs, SharedContainer.Key.goalsWidgetLogs, to: defaults)
        return log.entryID
    }

    public nonisolated static func finish(goalID: String, in defaults: UserDefaults? = SharedContainer.defaults) {
        var logs = Self.logs(from: defaults)
        logs[goalID] = nil
        encode(logs, SharedContainer.Key.goalsWidgetLogs, to: defaults)
    }

    public nonisolated static func fail(goalID: String, in defaults: UserDefaults? = SharedContainer.defaults) {
        var logs = Self.logs(from: defaults)
        logs[goalID]?.failed = true
        encode(logs, SharedContainer.Key.goalsWidgetLogs, to: defaults)
    }

    /// Forgets attempts that did reach the server, so the next tap counts as new.
    @MainActor
    public static func forgetRecorded(in goals: [Goal], defaults: UserDefaults? = SharedContainer.defaults) {
        let recorded = Set(goals.flatMap(\.openPeriods).flatMap(\.entries).map(\.id))
        let logs = Self.logs(from: defaults)
        let kept = logs.filter { !recorded.contains($0.value.entryID) }
        if kept.count != logs.count { encode(kept, SharedContainer.Key.goalsWidgetLogs, to: defaults) }
    }

    /// On sign-out, so the next person does not see these goals.
    public nonisolated static func clear(from defaults: UserDefaults? = SharedContainer.defaults) {
        defaults?.removeObject(forKey: SharedContainer.Key.goalsSnapshot)
        defaults?.removeObject(forKey: SharedContainer.Key.goalsWidgetLogs)
    }

    private nonisolated static func decode<Value: Decodable>(_ key: String, from defaults: UserDefaults?) -> Value? {
        defaults?.data(forKey: key).flatMap { try? JSONDecoder().decode(Value.self, from: $0) }
    }

    private nonisolated static func encode<Value: Encodable>(_ value: Value, _ key: String, to defaults: UserDefaults?) {
        guard let encoded = try? JSONEncoder().encode(value) else { return }
        defaults?.set(encoded, forKey: key)
    }
}
