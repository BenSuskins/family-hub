import Foundation

public struct BinCollection: Codable, Identifiable, Equatable {
    public let date: String
    public let type: String
    public let name: String

    public var id: String { "\(date)-\(type)" }

    public var imageName: String {
        switch type {
        case "food_caddy": "BinFoodCaddy"
        case "garden": "BinGarden"
        case "mixed_recycling": "BinMixedRecycling"
        case "paper_card": "BinPaperCard"
        default: "BinGrey"
        }
    }

    public init(date: String, type: String, name: String) {
        self.date = date
        self.type = type
        self.name = name
    }
}

public struct DashboardStats: Codable {
    public let householdDate: String?
    public let timezone: String?
    public let unavailable: [String]
    public let events: [CalendarEvent]
    public let tomorrowEvents: [CalendarEvent]
    public let weather: HouseholdWeather?
    public let departures: HouseholdDepartures?

    public var canPublishWidget: Bool {
        !unavailable.contains("chores") && !unavailable.contains("meals") && !unavailable.contains("calendar")
    }

    public var calendarDay: Date {
        householdDate.flatMap { APIDate.day.date(from: $0) } ?? Date()
    }

    public func householdHour(at instant: Date) -> Int {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timezone.flatMap { TimeZone(identifier: $0) } ?? .current
        return calendar.component(.hour, from: instant)
    }

    public func isCurrentDay(at instant: Date) -> Bool {
        guard let householdDate, let timezone, let zone = TimeZone(identifier: timezone) else { return true }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = zone
        return CalendarSchedule(calendar: calendar).dayKey(instant) == householdDate
    }

    public let choresDueToday: Int
    public let choresOverdue: Int
    public let choresDueTodayList: [Chore]
    public let choresOverdueList: [Chore]
    public let mealsThisWeek: Int
    public let todayMeals: [MealPlan]
    public let binCollectionsTomorrow: [BinCollection]
    /// Every bin due on the next collection day, which can be today. Older servers only send tomorrow's.
    public let nextBinCollections: [BinCollection]

    public init(
        choresDueToday: Int,
        choresOverdue: Int,
        choresDueTodayList: [Chore],
        choresOverdueList: [Chore],
        mealsThisWeek: Int,
        todayMeals: [MealPlan],
        binCollectionsTomorrow: [BinCollection] = [],
        nextBinCollections: [BinCollection]? = nil,
        events: [CalendarEvent] = [],
        tomorrowEvents: [CalendarEvent] = [],
        weather: HouseholdWeather? = nil,
        departures: HouseholdDepartures? = nil,
        unavailable: [String] = [],
        householdDate: String? = nil,
        timezone: String? = nil
    ) {
        self.householdDate = householdDate
        self.timezone = timezone
        self.unavailable = unavailable
        self.events = events
        self.tomorrowEvents = tomorrowEvents
        self.weather = weather
        self.departures = departures
        self.choresDueToday = choresDueToday
        self.choresOverdue = choresOverdue
        self.choresDueTodayList = choresDueTodayList
        self.choresOverdueList = choresOverdueList
        self.mealsThisWeek = mealsThisWeek
        self.todayMeals = todayMeals
        self.binCollectionsTomorrow = binCollectionsTomorrow
        self.nextBinCollections = nextBinCollections ?? binCollectionsTomorrow
    }

    enum CodingKeys: String, CodingKey {
        case householdDate = "household_date"
        case timezone, unavailable, events, weather, departures
        case tomorrowEvents = "tomorrow_events"
        case choresDueToday = "chores_due_today"
        case choresOverdue = "chores_overdue"
        case choresDueTodayList = "chores_due_today_list"
        case choresOverdueList = "chores_overdue_list"
        case mealsThisWeek = "meals_this_week"
        case todayMeals = "today_meals"
        case binCollectionsTomorrow = "bin_collections_tomorrow"
        case nextBinCollections = "next_bin_collections"
    }

    public init(from decoder: Decoder) throws {
        let values = try decoder.container(keyedBy: CodingKeys.self)
        householdDate = try values.decodeIfPresent(String.self, forKey: .householdDate)
        timezone = try values.decodeIfPresent(String.self, forKey: .timezone)
        unavailable = try values.decodeIfPresent([String].self, forKey: .unavailable) ?? []
        events = try values.decodeIfPresent([CalendarEvent].self, forKey: .events) ?? []
        tomorrowEvents = try values.decodeIfPresent([CalendarEvent].self, forKey: .tomorrowEvents) ?? []
        weather = try values.decodeIfPresent(HouseholdWeather.self, forKey: .weather)
        departures = try values.decodeIfPresent(HouseholdDepartures.self, forKey: .departures)
        choresDueToday = try values.decode(Int.self, forKey: .choresDueToday)
        choresOverdue = try values.decode(Int.self, forKey: .choresOverdue)
        choresDueTodayList = try values.decode([Chore].self, forKey: .choresDueTodayList)
        choresOverdueList = try values.decode([Chore].self, forKey: .choresOverdueList)
        mealsThisWeek = try values.decode(Int.self, forKey: .mealsThisWeek)
        todayMeals = try values.decode([MealPlan].self, forKey: .todayMeals)
        binCollectionsTomorrow = try values.decodeIfPresent([BinCollection].self, forKey: .binCollectionsTomorrow) ?? []
        nextBinCollections = try values.decodeIfPresent([BinCollection].self, forKey: .nextBinCollections) ?? binCollectionsTomorrow
    }
}
