import Foundation
import Observation
import FamilyHubKit

/// Loads and changes the one value that a screen shows.
@Observable
@MainActor
final class LoadedValue<Value> {
    private(set) var state: ViewState<Value> = .idle
    var actionError: APIError?
    /// Only the newest load may change the screen.
    private var latestLoad = 0

    /// Keeps a loaded value on screen until the new one arrives. Returns false when the new one is not used.
    @discardableResult
    func load(_ fetch: () async throws -> Value) async -> Bool {
        latestLoad += 1
        let load = latestLoad
        if case .loaded = state {} else { state = .loading }
        do {
            let value = try await fetch()
            guard load == latestLoad else { return false }
            state = .loaded(value)
            actionError = nil
            return true
        } catch {
            guard load == latestLoad else { return false }
            if Task.isCancelled {
                if case .loading = state { state = .idle }
            } else if case .loaded = state {
                actionError = .from(error)
            } else {
                state = .failed(.from(error))
            }
            return false
        }
    }

    /// Returns true once the server has saved the change, even if the reload after it fails.
    func change(_ operation: () async throws -> Void, reload: () async -> Void) async -> Bool {
        do {
            try await operation()
        } catch {
            actionError = .from(error)
            return false
        }
        await reload()
        return true
    }
}
