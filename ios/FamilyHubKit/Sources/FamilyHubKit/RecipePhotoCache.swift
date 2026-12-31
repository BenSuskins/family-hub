import Foundation

/// Keeps the photo of tonight's dinner beside the widgets' snapshots, so it survives when the server is out of reach.
@MainActor
public enum RecipePhotoCache {
    /// Tonight's dinner and a few before it. A photo is only fetched once a day.
    static let kept = 4
    static let freshFor: TimeInterval = 24 * 60 * 60

    public nonisolated static var directory: URL? {
        #if canImport(Darwin)
        FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: SharedContainer.appGroupID)?.appending(path: "WidgetPhotos")
        #else
        nil
        #endif
    }

    /// Returns nil when the recipe has no photo. `prepare` makes the photo small enough for a widget.
    public static func load(recipeID: String, in directory: URL? = directory, defaults: UserDefaults? = SharedContainer.defaults, now: Date = Date(),
                            fetch: @MainActor () async throws -> Data, prepare: (Data) -> Data?) async -> Data? {
        guard let directory, let session = SharedContainer.session(in: defaults) else { return nil }
        let file = directory.appending(path: name(recipeID))
        let saved = try? Data(contentsOf: file)
        if let saved, let age = age(of: file, now: now), age < freshFor { return saved }
        do {
            let photo = prepare(try await fetch())
            // Signing out during the request clears the photos, so do not bring one back.
            guard SharedContainer.session(in: defaults) == session else { return nil }
            guard let photo else { return saved }
            try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
            try? photo.write(to: file, options: .atomic)
            prune(directory)
            return photo
        } catch APIError.notFound {
            try? FileManager.default.removeItem(at: file)
            return nil
        } catch {
            return saved
        }
    }

    /// On sign-out, so the next person sees nothing from this account.
    public static func clear(in directory: URL? = directory) {
        guard let directory else { return }
        try? FileManager.default.removeItem(at: directory)
    }

    /// Server identifiers are not safe file names.
    private static func name(_ recipeID: String) -> String {
        Data(recipeID.utf8).base64EncodedString().replacingOccurrences(of: "/", with: "_") + ".jpg"
    }

    private static func age(of file: URL, now: Date) -> TimeInterval? {
        saved(at: file).map { now.timeIntervalSince($0) }
    }

    private static func saved(at file: URL) -> Date? {
        (try? FileManager.default.attributesOfItem(atPath: file.path))?[.modificationDate] as? Date
    }

    private static func prune(_ directory: URL) {
        let files = (try? FileManager.default.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil)) ?? []
        let newestFirst = files.sorted { (saved(at: $0) ?? .distantPast) > (saved(at: $1) ?? .distantPast) }
        for file in newestFirst.dropFirst(kept) { try? FileManager.default.removeItem(at: file) }
    }
}
