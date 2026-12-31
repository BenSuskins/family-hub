import Foundation
import ImageIO
import UIKit
import WidgetKit
import FamilyHubKit

/// Everything the widget needs to reach the server, assembled from the app
/// group the main app writes to.
///
/// The widget can never sign anyone in — OIDC needs a browser sheet and there
/// is no UI here to present one — so an unconfigured extension is a normal
/// state to render, not an error to report.
enum WidgetEnvironment {

    /// `APIClient` holds its token provider **weakly**: it normally points at
    /// the app's `AuthManager`, where a strong reference would be a retain
    /// cycle. The widget's provider has no other owner, so it is held here for
    /// the life of the extension process. Without this the provider would be
    /// deallocated the moment ``client()`` returned and every request would
    /// fail unauthorized.
    private static let tokenProvider = StaticTokenProvider()

    /// One client per server URL, kept so its caches survive across the
    /// timeline reloads that happen within a single extension launch.
    private static var cached: (baseURL: URL, client: APIClient)?

    static func client() -> APIClient? {
        guard SharedContainer.isConfigured, let baseURL = SharedContainer.baseURL else {
            return nil
        }
        if let cached, cached.baseURL == baseURL {
            return cached.client
        }
        let client = APIClient(baseURL: baseURL, tokenProvider: tokenProvider)
        cached = (baseURL, client)
        return client
    }

    /// Fetch a fresh day, or `nil` when unconfigured or the server could not be
    /// reached. Callers fall back to the cached snapshot; a self-hosted hub is
    /// often unreachable away from home, so that is an ordinary outcome rather
    /// than a failure worth surfacing.
    ///
    /// Publish only when every section rendered by the widget is available.
    static func fetchSnapshot() async -> TodayWidgetData? {
        guard let client = client() else { return nil }

        async let statsTask = client.fetchWidgetDashboard()
        async let usersTask = client.fetchUsers()
        do {
            let stats = try await statsTask
            guard stats.canPublishWidget else { return nil }
            let users = (try? await usersTask) ?? []
            return TodayWidgetData.from(stats: stats, events: stats.events, users: users.keyedByID)
        } catch {
            return nil
        }
    }

    /// Loads and saves what one small widget shows, or `nil` when the server could not be reached.
    @MainActor
    static func refresh(_ source: HubWidgetSource) async -> HubWidgetData? {
        guard let client = client() else { return nil }
        return await HubWidgetSync.refresh(source) {
            try await HubWidgetLoader(client: client, preferences: HubWidgetCache.commutePreferences()).load(source)
        }
    }

    /// Loads and saves the signed-in person's goals, or `nil` when the server
    /// could not be reached.
    @MainActor
    static func refreshGoals() async -> GoalsWidgetData? {
        guard let client = client() else { return nil }
        return await GoalsWidgetSync.refresh {
            async let goals = client.fetchWidgetGoals()
            async let user = client.fetchMe()
            return try await (goals, user.id)
        }
    }

    @MainActor
    static func people() async throws -> [WidgetPerson] {
        guard let client = client() else { return [] }
        return try await client.fetchUsers().map { WidgetPerson(id: $0.id, name: $0.name) }.sorted { $0.name < $1.name }
    }

    @MainActor
    static func goalChoices() async -> [WidgetGoal] {
        let goals = await refreshGoals() ?? GoalsWidgetCache.load()
        return (goals?.items ?? []).map { WidgetGoal(id: $0.id, title: $0.title) }
    }

    /// Trains in one direction at any time. Not saved, because old times are of no use.
    @MainActor
    static func trains(_ direction: CommuteDirection) async -> HubWidgetData? {
        guard let client = client() else { return nil }
        return try? await HubWidgetLoader(client: client, preferences: HubWidgetCache.commutePreferences()).trains(direction)
    }

    /// A photo of tonight's dinner, from the phone when the server is out of reach.
    @MainActor
    static func recipePhoto(_ recipeID: String) async -> Data? {
        guard let client = client() else { return nil }
        return await RecipePhotoCache.load(recipeID: recipeID, fetch: { try await client.fetchRecipeImage(id: recipeID, variant: .thumbnail) }, prepare: shrink)
    }

    /// WidgetKit refuses to draw images much larger than the widget.
    static func shrink(_ photo: Data) -> Data? {
        let options = [kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceCreateThumbnailWithTransform: true,
                       kCGImageSourceThumbnailMaxPixelSize: 600] as CFDictionary
        guard let source = CGImageSourceCreateWithData(photo as CFData, nil), let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options) else { return nil }
        return UIImage(cgImage: image).jpegData(compressionQuality: 0.8)
    }
}

extension TimelineEntryRelevance {
    /// A score of zero keeps a widget from coming forward by itself.
    init(_ windows: [WidgetWindow], at date: Date) {
        guard let window = windows.active(at: date) else {
            self.init(score: 0)
            return
        }
        self.init(score: Float(window.importance.rawValue), duration: window.end.timeIntervalSince(date))
    }
}
