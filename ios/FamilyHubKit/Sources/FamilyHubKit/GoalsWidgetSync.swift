import Foundation

/// Loads goals and logs progress for the widget. The person can sign out while
/// a request is running, so nothing is saved unless the same session is active.
@MainActor
public enum GoalsWidgetSync {
    /// Returns nil when the goals could not be loaded, or the account changed.
    public static func refresh(defaults: UserDefaults? = SharedContainer.defaults,
                               fetch: @MainActor () async throws -> (goals: [Goal], userID: String)) async -> GoalsWidgetData? {
        guard let session = SharedContainer.session(in: defaults), let loaded = try? await fetch(),
              SharedContainer.session(in: defaults) == session else { return nil }
        GoalsWidgetCache.forgetRecorded(in: loaded.goals, defaults: defaults)
        let data = GoalsWidgetData.from(goals: loaded.goals, userID: loaded.userID)
        GoalsWidgetCache.save(data, to: defaults)
        return data
    }

    /// Calls `changed` when the widget should redraw. Does nothing while an
    /// earlier tap on the same goal is still saving.
    public static func log(goalID: String, periodID: String, amount: Double?, defaults: UserDefaults? = SharedContainer.defaults,
                           changed: @MainActor () -> Void, send: @MainActor (GoalProgressRequest) async throws -> Goal) async throws {
        guard let session = SharedContainer.session(in: defaults),
              let entryID = GoalsWidgetCache.begin(goalID: goalID, periodID: periodID, in: defaults) else { return }
        changed()
        defer { changed() }
        do {
            let goal = try await send(GoalProgressRequest(id: entryID, periodID: periodID, amount: amount))
            guard SharedContainer.session(in: defaults) == session else { return }
            GoalsWidgetCache.finish(goalID: goalID, in: defaults)
            if let cached = GoalsWidgetCache.load(from: defaults) { GoalsWidgetCache.save(cached.updating(with: goal), to: defaults) }
        } catch {
            guard SharedContainer.session(in: defaults) == session else { return }
            GoalsWidgetCache.fail(goalID: goalID, in: defaults)
            throw error
        }
    }
}
