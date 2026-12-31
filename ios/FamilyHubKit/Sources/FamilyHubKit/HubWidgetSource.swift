import Foundation

/// The small widgets that each show one part of Family Hub.
public nonisolated enum HubWidgetSource: String, CaseIterable, Sendable {
    case bins, upkeep, leaveBy, trains, tomorrow, lowStock, shopping, bills, dinners

    /// What WidgetKit registers. Changing one removes that widget from people's screens.
    public var kind: String { self == .dinners ? WidgetKind.mealPlan : "FamilyHub.\(rawValue)" }

    public var title: String {
        switch self {
        case .bins: "Bins"
        case .upkeep: "Upkeep"
        case .leaveBy: "Leave by"
        case .trains: "Trains"
        case .tomorrow: "Tomorrow"
        case .lowStock: "Low stock"
        case .shopping: "Shopping"
        case .bills: "Bills"
        case .dinners: "Dinners"
        }
    }

    public var summary: String {
        switch self {
        case .bins: "See which bins go out next."
        case .upkeep: "See services, checks and renewals that are due."
        case .leaveBy: "See when to leave for today's events."
        case .trains: "See your next trains at commuting times."
        case .tomorrow: "See tomorrow's events, dinner and bins."
        case .lowStock: "See what is running low at home."
        case .shopping: "See the shopping list and tick things off."
        case .bills: "See what bills cost each month and which are next."
        case .dinners: "See what is for dinner this week."
        }
    }

    public var symbol: String {
        switch self {
        case .bins: "trash"
        case .upkeep: "wrench.and.screwdriver"
        case .leaveBy: "car"
        case .trains: "tram"
        case .tomorrow: "calendar"
        case .lowStock: "shippingbox"
        case .shopping: "cart"
        case .bills: "sterlingsign"
        case .dinners: "fork.knife"
        }
    }

    /// Whether the Right now widget draws on this too.
    public var feedsRightNow: Bool {
        switch self {
        case .bins, .leaveBy, .trains, .tomorrow: true
        case .upkeep, .lowStock, .shopping, .bills, .dinners: false
        }
    }

    /// Where a tap goes on iPhone, as the host of a `familyhub://` link.
    public var destination: String {
        switch self {
        case .bins, .leaveBy, .trains: "today"
        case .tomorrow: "calendar"
        case .upkeep: "upkeep"
        case .lowStock: "inventory"
        case .shopping: "shopping"
        case .bills: "bills"
        case .dinners: "meals"
        }
    }
}
