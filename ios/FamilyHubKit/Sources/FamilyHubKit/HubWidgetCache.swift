import Foundation

/// Shares ``HubWidgetData`` between the app and the widgets. See ``TodayWidgetCache``.
@MainActor
public enum HubWidgetCache {
    public static func load(_ source: HubWidgetSource, from defaults: UserDefaults? = SharedContainer.defaults) -> HubWidgetData? {
        decode(key(source), from: defaults)
    }

    public static func save(_ data: HubWidgetData, for source: HubWidgetSource, to defaults: UserDefaults? = SharedContainer.defaults) {
        encode(data, key(source), to: defaults)
        defaults?.removeObject(forKey: staleKey(source))
    }

    /// Asks for new data at the next redraw, and keeps the old in case the server is out of reach.
    public static func invalidate(_ source: HubWidgetSource, in defaults: UserDefaults? = SharedContainer.defaults) {
        defaults?.set(true, forKey: staleKey(source))
    }

    public static func isFresh(_ data: HubWidgetData, for source: HubWidgetSource, now: Date = Date(), in defaults: UserDefaults? = SharedContainer.defaults) -> Bool {
        let age = now.timeIntervalSince(data.capturedAt)
        let limit: TimeInterval = source == .trains ? 5 * 60 : 15 * 60
        return age >= 0 && age < limit && now < data.validUntil && defaults?.bool(forKey: staleKey(source)) != true
    }

    /// On sign-out, so the next person sees nothing from this account.
    public static func clear(from defaults: UserDefaults? = SharedContainer.defaults) {
        for source in HubWidgetSource.allCases {
            defaults?.removeObject(forKey: key(source))
            defaults?.removeObject(forKey: staleKey(source))
        }
        defaults?.removeObject(forKey: SharedContainer.Key.shoppingWidgetTicks)
        defaults?.removeObject(forKey: SharedContainer.Key.commutePreferences)
    }

    public static func commutePreferences(from defaults: UserDefaults? = SharedContainer.defaults) -> CommutePreferences? {
        decode(SharedContainer.Key.commutePreferences, from: defaults)
    }

    /// Returns whether anything changed, so the caller only redraws the widget when it needs to.
    @discardableResult
    public static func save(_ preferences: CommutePreferences, to defaults: UserDefaults? = SharedContainer.defaults) -> Bool {
        guard commutePreferences(from: defaults) != preferences else { return false }
        encode(preferences, SharedContainer.Key.commutePreferences, to: defaults)
        invalidate(.trains, in: defaults)
        return true
    }

    private static func key(_ source: HubWidgetSource) -> String { SharedContainer.Key.hubSnapshotPrefix + source.rawValue }
    private static func staleKey(_ source: HubWidgetSource) -> String { key(source) + "_stale" }

    static func decode<Value: Decodable>(_ key: String, from defaults: UserDefaults?) -> Value? {
        defaults?.data(forKey: key).flatMap { try? JSONDecoder().decode(Value.self, from: $0) }
    }

    static func encode<Value: Encodable>(_ value: Value, _ key: String, to defaults: UserDefaults?) {
        guard let encoded = try? JSONEncoder().encode(value) else { return }
        defaults?.set(encoded, forKey: key)
    }
}

/// A shopping or stock item tapped in a widget that has not been saved yet.
public nonisolated struct ShoppingWidgetTick: Codable, Equatable, Sendable {
    public enum Status: Sendable { case saving, failed }

    let startedAt: Date
    var failed = false

    public func status(at date: Date) -> Status? {
        let age = date.timeIntervalSince(startedAt)
        guard age >= 0 else { return nil }
        if failed { return age < 60 * 60 ? .failed : nil }
        return age < 3 * 60 ? .saving : nil
    }
}

/// Loads snapshots and saves shopping ticks for the widgets. Nothing is saved
/// if the person signs out while a request is running.
@MainActor
public enum HubWidgetSync {
    public static func refresh(_ source: HubWidgetSource, defaults: UserDefaults? = SharedContainer.defaults,
                               fetch: @MainActor () async throws -> HubWidgetData) async -> HubWidgetData? {
        guard let session = SharedContainer.session(in: defaults), let data = try? await fetch(),
              SharedContainer.session(in: defaults) == session else { return nil }
        HubWidgetCache.save(data, for: source, to: defaults)
        return data
    }

    public static func ticks(from defaults: UserDefaults? = SharedContainer.defaults) -> [String: ShoppingWidgetTick] {
        HubWidgetCache.decode(SharedContainer.Key.shoppingWidgetTicks, from: defaults) ?? [:]
    }

    /// Calls `changed` when the widget should redraw. Does nothing while an earlier tap on the same item is saving.
    public static func buy(itemID: String, version: Int, now: Date = Date(), defaults: UserDefaults? = SharedContainer.defaults,
                           changed: @MainActor () -> Void, send: @MainActor (ShoppingChange) async throws -> ShoppingItem) async throws {
        try await tap(itemID, in: .shopping, now: now, defaults: defaults, changed: changed) {
            _ = try await send(ShoppingChange(purchased: true, version: version))
        } then: { $0.removing(rowID: itemID) }
    }

    /// Puts something that is running low on the shopping list. The server ignores it when it is there already.
    public static func addToList(itemID: String, now: Date = Date(), defaults: UserDefaults? = SharedContainer.defaults,
                                 changed: @MainActor () -> Void, send: @MainActor () async throws -> ShoppingItem) async throws {
        try await tap(itemID, in: .lowStock, now: now, defaults: defaults, changed: changed) {
            _ = try await send()
        } then: { $0.listing(rowID: itemID) }
        HubWidgetCache.invalidate(.shopping, in: defaults)
    }

    private static func tap(_ itemID: String, in source: HubWidgetSource, now: Date, defaults: UserDefaults?, changed: @MainActor () -> Void,
                            send: @MainActor () async throws -> Void, then update: (HubWidgetData) -> HubWidgetData) async throws {
        guard let session = SharedContainer.session(in: defaults), ticks(from: defaults)[itemID]?.status(at: now) != .saving else { return }
        setTick(ShoppingWidgetTick(startedAt: now), for: itemID, in: defaults)
        changed()
        defer { changed() }
        do {
            try await send()
            guard SharedContainer.session(in: defaults) == session else { return }
            setTick(nil, for: itemID, in: defaults)
            if let cached = HubWidgetCache.load(source, from: defaults) {
                HubWidgetCache.save(update(cached), for: source, to: defaults)
            }
        } catch {
            guard SharedContainer.session(in: defaults) == session else { return }
            setTick(ShoppingWidgetTick(startedAt: now, failed: true), for: itemID, in: defaults)
            // The save may have worked, or someone else changed the item. Ask the server which.
            HubWidgetCache.invalidate(source, in: defaults)
            throw error
        }
    }

    private static func setTick(_ tick: ShoppingWidgetTick?, for itemID: String, in defaults: UserDefaults?) {
        var ticks = Self.ticks(from: defaults).filter { $0.value.status(at: Date()) != nil }
        ticks[itemID] = tick
        HubWidgetCache.encode(ticks, SharedContainer.Key.shoppingWidgetTicks, to: defaults)
    }
}
