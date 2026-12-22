import Foundation
import Observation
import FamilyHubKit

/// A setting that saves each change as it is made and goes back to the last saved
/// value when a save fails.
@Observable
@MainActor
final class AutoSavedSetting<Value: Equatable> {
    private(set) var value: Value?
    private(set) var error: APIError?

    @ObservationIgnored private var saved: Value?
    @ObservationIgnored private var isLoading = false
    @ObservationIgnored private var isSaving = false
    @ObservationIgnored private var pendingSave: Task<Void, Never>?

    private let isValid: (Value) -> Bool
    private let fetch: () async throws -> Value
    private let store: (Value) async throws -> Value

    /// `store` returns the value as the server saved it. Values that fail `isValid`
    /// stay on screen and are not sent.
    init(isValid: @escaping (Value) -> Bool = { _ in true },
         fetch: @escaping () async throws -> Value,
         store: @escaping (Value) async throws -> Value) {
        self.isValid = isValid
        self.fetch = fetch
        self.store = store
    }

    func load() async {
        guard saved == nil, !isLoading else { return }
        isLoading = true
        defer { isLoading = false }
        error = nil
        do {
            let loaded = try await fetch()
            saved = loaded
            value = loaded
        } catch {
            if !Task.isCancelled { self.error = .from(error) }
        }
    }

    /// Pass a delay for controls that change many times in a row, such as a time wheel.
    func edit(savingAfter delay: Duration = .zero, _ change: (inout Value) -> Void) {
        guard var draft = value else { return }
        change(&draft)
        value = draft
        error = nil
        pendingSave?.cancel()
        pendingSave = Task {
            do { try await Task.sleep(for: delay) } catch { return }
            // A later edit must not cancel a request that has started.
            pendingSave = nil
            await save()
        }
    }

    /// Sends the current value, then any change made while it was being sent.
    func save() async {
        guard !isSaving else { return }
        isSaving = true
        defer { isSaving = false }
        while let draft = value, draft != saved, isValid(draft) {
            do {
                let stored = try await store(draft)
                saved = stored
                if value == draft { value = stored }
            } catch {
                value = saved
                self.error = .from(error)
                return
            }
        }
    }
}
