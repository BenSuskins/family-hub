import Foundation
import WidgetKit
import FamilyHubKit

// What the widget gallery shows. It must not need the network or a signed-in phone.

extension TodayEntry {
    static var preview: TodayEntry { sample() }

    static func sample(now: Date = Date(), photo: Data? = nil) -> TodayEntry {
        func event(_ id: String, _ title: String, _ place: String, _ color: String, in minutes: Double) -> TodayWidgetData.Item {
            let start = now.addingTimeInterval(minutes * 60)
            return .init(id: id, kind: .event, title: title, subtitle: place, colorHex: color, eventStart: start, eventEnd: start.addingTimeInterval(60 * 60), isAllDay: false)
        }
        func chore(_ id: String, _ title: String, _ who: String, _ initials: String, at time: String? = nil, overdueSince: String? = nil) -> TodayWidgetData.Item {
            .init(id: "chore-\(id)", kind: .chore, title: title, timeLabel: time, isOverdue: overdueSince != nil, choreID: id, assignee: who, overdueSince: overdueSince, initials: initials)
        }
        let events = [event("swim", "Swimming lesson", "Leisure centre", "3B82F6", in: 45), event("book", "Book club", "The Crown", "F97316", in: 225)]
        let chores = [chore("1", "Put the bins out", "Sam", "SJ", overdueSince: "Tuesday"), chore("2", "Hoover the lounge", "Alex", "AJ", at: "18:00"),
                      chore("3", "Load the dishwasher", "Alex", "AJ")]
        return TodayEntry(date: now, data: TodayWidgetData(items: events + chores, choreItems: chores, eventItems: events, totalItemCount: 6, overdueCount: 1,
                                                           dueTodayCount: 3, eventCount: 2,
                                                           meals: [.init(slot: .breakfast, name: "Porridge"), .init(slot: .lunch, name: "Tomato soup"),
                                                                   .init(slot: .dinner, name: "Chicken stir-fry", recipeID: "sample")],
                                                           capturedAt: now, validUntil: .distantFuture), status: .ok, photo: photo, week: HubEntry.sample(.dinners, now: now).data)
    }
}

extension HubEntry {
    static func preview(_ source: HubWidgetSource) -> HubEntry { sample(source) }

    static func sample(_ source: HubWidgetSource, now: Date = Date()) -> HubEntry {
        typealias Row = HubWidgetData.Row
        func later(_ minutes: Double) -> Date { now.addingTimeInterval(minutes * 60) }
        var headline: String?, parts: [Int]?, total: Int?
        let rows: [Row]
        switch source {
        case .bins:
            rows = [Row(id: "a", title: "Garden", detail: "Tomorrow", look: .init(imageName: "BinGarden", days: 1)),
                    Row(id: "b", title: "Food caddy", detail: "Tomorrow", look: .init(imageName: "BinFoodCaddy", days: 1))]
        case .upkeep:
            rows = [Row(id: "a", title: "Boiler service", look: .init(days: 5)), Row(id: "b", title: "Car MOT", look: .init(days: 12))]
        case .leaveBy:
            rows = [Row(id: "a", title: "Leave", detail: "Swimming lesson", hides: .detail, urgentAfter: later(32), hideAfter: later(60), look: .init(note: "25 min drive"))]
        case .trains:
            headline = "ECR to VIC"
            rows = [Row(id: "a", title: "17:42", detail: "On time, platform 2"), Row(id: "b", title: "17:58", detail: "On time"),
                    Row(id: "c", title: "18:19", detail: "Delayed", isUrgent: true)]
        case .tomorrow:
            rows = [Row(id: "a", title: "Dentist", detail: "10:00", hides: .title, look: .init(symbol: "calendar", colorHex: "3B82F6")),
                    Row(id: "dinner", title: "Tomato soup", detail: "Dinner", look: .init(symbol: "fork.knife")),
                    Row(id: "bins", title: "Garden", detail: "Bins", look: .init(symbol: "trash"))]
        case .lowStock:
            rows = [Row(id: "a", title: "Olive oil", detail: "10% left", look: .init(level: 0.1)), Row(id: "b", title: "Washing-up liquid", detail: "20% left", look: .init(level: 0.2)),
                    Row(id: "c", title: "Dishwasher tablets", detail: "3 left")]
        case .shopping:
            total = 7
            rows = ["Milk", "Bananas", "Coffee"].map { Row(id: $0, title: $0, version: 0) }
        case .dinners:
            rows = ["Chicken stir-fry", "Tomato soup", "Roast vegetables", "Roast chicken", "Pasta salad", ""].enumerated()
                .map { Row(id: "\($0.offset)", title: $0.element, look: .init(days: $0.offset)) }
        case .bills:
            headline = "£1,240"
            parts = [57_000, 27_000, 18_000, 12_000, 10_000]
            rows = [Row(id: "a", title: "Council tax", detail: "£180 on 1 Feb", hides: .everything)]
        }
        return HubEntry(date: now, source: source, data: HubWidgetData(headline: headline, headlineIsPrivate: source == .bills, parts: parts, rows: rows, total: total, emptyText: "",
                                                                      capturedAt: now, validUntil: .distantFuture), status: .ok)
    }
}

extension RightNowEntry {
    static var preview: RightNowEntry { sample() }

    static func sample(now: Date = Date(), photo: Data? = nil) -> RightNowEntry {
        let day = TodayEntry.sample(now: now, photo: photo)
        return RightNowEntry(date: now, now: RightNow(day: day.data, leaveBy: HubEntry.sample(.leaveBy, now: now).data, bins: HubEntry.sample(.bins, now: now).data), day: day)
    }
}

extension GoalsEntry {
    static var preview: GoalsEntry { sample() }

    static func sample(now: Date = Date()) -> GoalsEntry {
        let end = now.addingTimeInterval(3 * 86_400)
        return GoalsEntry(date: now, data: GoalsWidgetData(items: [
            .init(id: "run", periodID: "run", title: "Go for a run", progress: "2 of 3 runs", fraction: 0.67, action: .addOne, periodEnd: end, flower: "daisy"),
            .init(id: "read", periodID: "read", title: "Read more books", progress: "6 of 12 books", fraction: 0.5, action: .addOne, periodEnd: end, flower: "sunflower"),
            .init(id: "room", periodID: "room", title: "Redecorate the spare room", progress: "1 of 3 steps", fraction: 0.33, action: .open, periodEnd: end, flower: "lupin"),
        ], hasGoals: true, capturedAt: now), status: .ok)
    }
}
