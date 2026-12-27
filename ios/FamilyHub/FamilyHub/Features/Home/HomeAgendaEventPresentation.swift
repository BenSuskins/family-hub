import Foundation
import FamilyHubKit

enum HomeAgendaEventPresentation {
    static func preview(_ events: [CalendarEvent], at now: Date) -> [CalendarEvent] {
        let ordered = events.sorted { $0.startTime < $1.startTime }
        let remaining = ordered.filter { !isPast(event: $0, at: now) }
        let timed = remaining.filter { !$0.allDay }
        let allDay = remaining.filter { $0.allDay }
        let recent = ordered.reversed().filter { isPast(event: $0, at: now) }
        return Array((timed + allDay + recent).prefix(3))
    }

    static func isPast(event: CalendarEvent, at date: Date) -> Bool {
        guard let endTime = event.endTime else { return false }
        return endTime <= date
    }
}

enum TodaySection: Hashable {
    case commute, agenda, chores, goals, meals, bins, tomorrow, upkeep

    static func order(hour: Int) -> [Self] {
        switch hour {
        case 5..<12: return [.commute, .agenda, .upkeep, .chores, .goals, .meals, .bins]
        case 12..<17: return [.agenda, .commute, .meals, .upkeep, .chores, .goals, .bins]
        default: return [.meals, .bins, .tomorrow, .upkeep, .chores, .goals, .agenda, .commute]
        }
    }
}

enum TodayFocus {
    case leave(Departure)
    case event(CalendarEvent)
    case dinner(MealPlan)
    case overdue(Chore)
    case tomorrow(CalendarEvent)

    static func next(in stats: DashboardStats, overdue: [Chore], at now: Date) -> Self? {
        let hour = stats.householdHour(at: now)
        let departure = stats.departures?.items.first { $0.countdown(at: now) != nil }
        let nextEvent = stats.events.first { !$0.allDay && $0.startTime > now }
        if let departure, let leave = APIDate.parse(departure.leaveAt),
           leave.timeIntervalSince(now) <= 3600, leave <= (nextEvent?.startTime ?? .distantFuture) {
            return .leave(departure)
        }
        if let nextEvent, nextEvent.startTime.timeIntervalSince(now) <= 3600 { return .event(nextEvent) }
        if (16..<20).contains(hour), let dinner = stats.todayMeals.first(where: { $0.mealType == "dinner" }) {
            return .dinner(dinner)
        }
        if let chore = overdue.first { return .overdue(chore) }
        if let departure { return .leave(departure) }
        if let nextEvent { return .event(nextEvent) }
        if hour >= 17, let event = stats.tomorrowEvents.first { return .tomorrow(event) }
        return nil
    }
}
