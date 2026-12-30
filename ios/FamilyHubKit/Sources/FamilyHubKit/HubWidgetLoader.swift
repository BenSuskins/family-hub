import Foundation

/// Fetches what one widget shows.
@MainActor
public struct HubWidgetLoader {
    private let client: any APIClientProtocol
    private let preferences: CommutePreferences?
    private let now: Date

    public init(client: any APIClientProtocol, preferences: CommutePreferences?, now: Date = Date()) {
        self.client = client
        self.preferences = preferences
        self.now = now
    }

    public func load(_ source: HubWidgetSource) async throws -> HubWidgetData {
        switch source {
        case .bins: return .bins(try await dashboard(needing: "bins"), now: now)
        case .upkeep: return .upkeep(try await client.fetchUpkeep(), now: now)
        case .leaveBy: return .leaveBy(try await client.fetchDepartures(), now: now)
        case .trains: return try await trains()
        case .tomorrow: return try await tomorrow()
        case .lowStock: return .lowStock(try await client.fetchInventory(), now: now)
        case .shopping: return .shopping(try await client.fetchShopping(), now: now)
        case .bills: return .bills(try await client.fetchBills(), now: now)
        }
    }

    /// The server still answers when one part fails, and lists it as unavailable.
    private func dashboard(needing sections: String...) async throws -> DashboardStats {
        let stats = try await client.fetchWidgetDashboard()
        guard Set(sections).isDisjoint(with: stats.unavailable) else { throw APIError.offline }
        return stats
    }

    private func tomorrow() async throws -> HubWidgetData {
        let stats = try await dashboard(needing: "bins", "calendar")
        let day = try SiriDateRules(timezone: stats.timezone ?? TimeZone.current.identifier).day(after: now)
        let meals = try await client.fetchMeals(week: day.queryDate, forceRefresh: true)
        return .tomorrow(stats, dinner: meals.first { $0.date == day.key && $0.mealType == "dinner" }?.name, now: now)
    }

    private func trains() async throws -> HubWidgetData {
        guard let preferences, let direction = preferences.activeDirections(at: now).first else {
            return .trains(nil, preferences: preferences, now: now)
        }
        let stations = [preferences.homeStationCode, preferences.workStationCode]
        let (origin, destination) = direction == .toWork ? (stations[0], stations[1]) : (stations[1], stations[0])
        let board = try await client.fetchCommuteTrains(from: origin, to: destination, count: max(3, preferences.trainCount))
        return .trains(board, preferences: preferences, now: now)
    }
}
