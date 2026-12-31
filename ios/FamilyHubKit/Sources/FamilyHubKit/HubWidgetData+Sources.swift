import Foundation

// Builds each widget's snapshot from the server's answer. Titles of events and
// trips, and all money, are private. Household jobs and food are not.
extension HubWidgetData {
    public static func bins(_ stats: DashboardStats, now: Date = Date()) -> HubWidgetData {
        let day = HouseholdDay(stats: stats, now: now)
        let rows = stats.nextBinCollections.map { bin in
            let days = UpkeepDates.days(from: day.today, to: bin.date)
            return Row(id: bin.id, title: bin.name, detail: day.name(of: bin.date), isUrgent: days <= 1, look: Look(imageName: bin.imageName, days: days))
        }
        return HubWidgetData(rows: rows, emptyText: "No bin days coming up", capturedAt: now, validUntil: day.end)
    }

    public static func upkeep(_ book: UpkeepBook, now: Date = Date()) -> HubWidgetData {
        let today = APIDate.dayString(now)
        let rows = book.due(within: 30, of: today).map { job in
            Row(id: job.id, title: job.name, detail: UpkeepDates.dueText(job.dueDate, today: today), isUrgent: job.dueDate <= today,
                look: Look(days: UpkeepDates.days(from: today, to: job.dueDate)))
        }
        return HubWidgetData(rows: rows, emptyText: book.jobs.isEmpty ? "No jobs yet" : "Nothing due this month", needsSetup: book.jobs.isEmpty, capturedAt: now, validUntil: endOfDay(now))
    }

    public static func leaveBy(_ departures: HouseholdDepartures, now: Date = Date()) -> HubWidgetData {
        let rows = departures.upcoming(at: now).map { trip in
            Row(id: trip.departure.id, title: "Leave \(clock(trip.leaveAt))", detail: trip.departure.title, hides: .detail,
                urgentAfter: trip.leaveAt, hideAfter: trip.start, look: Look(note: "\(max(1, trip.departure.drivingSeconds / 60)) min drive"))
        }
        return HubWidgetData(rows: rows, emptyText: departures.status == "setup_required" ? "Set your home address in Settings" : "Nowhere to be today",
                             needsSetup: departures.status == "setup_required", capturedAt: now, validUntil: endOfDay(now))
    }

    /// Nil preferences mean the app has not saved any trains.
    public static func trains(_ board: CommuteBoard?, preferences: CommutePreferences?, now: Date = Date()) -> HubWidgetData {
        guard let preferences, preferences.hasValidStations, board != nil || preferences.nextChange(after: now) != nil else {
            return HubWidgetData(emptyText: "Set up trains in Settings", needsSetup: true, capturedAt: now, validUntil: now.addingTimeInterval(24 * 60 * 60))
        }
        guard let board else {
            return HubWidgetData(emptyText: "Trains show at commuting times", capturedAt: now, validUntil: preferences.nextChange(after: now) ?? endOfDay(now))
        }
        let rows = board.trains.compactMap { train -> Row? in
            guard let leaves = departureDate(of: train, timezone: board.timezone, now: now), leaves > now else { return nil }
            let detail = train.isCancelled ? "Cancelled" : [train.statusLabel, train.platform.map { "platform \($0)" }].compactMap { $0 }.joined(separator: ", ")
            return Row(id: train.id, title: train.departure.display, detail: detail, isUrgent: train.isCancelled || train.status == "delayed", hideAfter: leaves)
        }
        return HubWidgetData(headline: "\(board.origin.code) to \(board.destination.code)", rows: rows, emptyText: "No trains listed", capturedAt: now,
                             validUntil: now.addingTimeInterval(30 * 60))
    }

    public static func tomorrow(_ stats: DashboardStats, dinner: String?, now: Date = Date()) -> HubWidgetData {
        let day = HouseholdDay(stats: stats, now: now)
        let events = stats.tomorrowEvents.sorted { ($0.allDay ? 1 : 0, $0.startTime) < ($1.allDay ? 1 : 0, $1.startTime) }
        var rows = events.map { event in
            Row(id: "event-\(event.id)", title: event.title, detail: event.allDay ? "All day" : clock(event.startTime, in: day.timezone), hides: .title,
                look: Look(symbol: "calendar", colorHex: event.color.isEmpty ? nil : event.color))
        }
        if let dinner { rows.insert(Row(id: "dinner", title: dinner, detail: "Dinner", look: Look(symbol: "fork.knife")), at: min(1, rows.count)) }
        if !stats.binCollectionsTomorrow.isEmpty {
            rows.insert(Row(id: "bins", title: stats.binCollectionsTomorrow.names, detail: "Bins", look: Look(symbol: "trash")), at: min(2, rows.count))
        }
        return HubWidgetData(rows: rows, emptyText: "Nothing planned yet", capturedAt: now, validUntil: day.end)
    }

    /// `listed` holds the stock items that are on the shopping list.
    public static func lowStock(_ areas: [InventoryArea], listed: Set<String> = [], now: Date = Date()) -> HubWidgetData {
        let rows = areas.flatMap(\.lowItems).map { item in
            Row(id: item.id, title: item.name, detail: "\(item.statusLabel) left", look: Look(level: item.trackingMode == .level ? Double(item.level) / 100 : nil, isListed: listed.contains(item.id)))
        }
        return HubWidgetData(rows: rows, emptyText: "Nothing is running low", capturedAt: now, validUntil: now.addingTimeInterval(24 * 60 * 60))
    }

    /// Six days of dinners from today. A day with nothing planned has no title.
    public static func dinners(_ meals: [MealPlan], now: Date = Date()) -> HubWidgetData {
        let calendar = Calendar.current
        let dinners = Dictionary(meals.filter { $0.mealType == "dinner" }.map { ($0.date, $0.name) }, uniquingKeysWith: { first, _ in first })
        let rows = (0..<maxRows).compactMap { offset -> Row? in
            guard let date = calendar.date(byAdding: .day, value: offset, to: now) else { return nil }
            let day = APIDate.dayString(date)
            return Row(id: day, title: dinners[day]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "", look: Look(days: offset))
        }
        return HubWidgetData(rows: rows, emptyText: "No dinners planned", capturedAt: now, validUntil: endOfDay(now))
    }

    public static func shopping(_ items: [ShoppingItem], now: Date = Date()) -> HubWidgetData {
        let rows = items.filter { !$0.purchased }.map { Row(id: $0.id, title: $0.name, version: $0.version) }
        return HubWidgetData(rows: rows, emptyText: "Nothing to buy", capturedAt: now, validUntil: now.addingTimeInterval(24 * 60 * 60))
    }

    /// Keeps bill amounts only. Never add pay, because this is saved on the device and shown on shared screens.
    public static func bills(_ book: BillBook, now: Date = Date()) -> HubWidgetData {
        guard !book.bills.isEmpty else { return HubWidgetData(emptyText: "No bills yet", needsSetup: true, capturedAt: now, validUntil: endOfDay(now)) }
        let today = APIDate.dayString(now)
        let breakdown = BillBreakdown(BillBook(bills: book.bills), period: .monthly)
        let next = book.bills.compactMap { bill in bill.nextMonthlyDate(from: now).map { (bill: bill, date: $0) } }
            .sorted { ($0.date, $0.bill.name) < ($1.date, $1.bill.name) }
        let rows = next.map { bill, date in
            Row(id: bill.id, title: bill.name, detail: "\(Money.text(bill.amountPence)) on \(shortDay.string(from: date))", hides: .everything,
                look: Look(days: UpkeepDates.days(from: today, to: APIDate.dayString(date))))
        }
        return HubWidgetData(headline: Money.text(breakdown.total), headlineIsPrivate: true, parts: breakdown.groups.map(\.total), rows: rows, emptyText: "Add due dates to see what is next",
                             capturedAt: now, validUntil: endOfDay(now))
    }

    private static let shortDay: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Money.locale
        formatter.dateFormat = "d MMM"
        return formatter
    }()

    static func clock(_ date: Date, in timezone: TimeZone = .current) -> String {
        var style = Date.FormatStyle.dateTime.hour(.twoDigits(amPM: .omitted)).minute(.twoDigits).locale(Money.locale)
        style.timeZone = timezone
        return date.formatted(style)
    }

    private static func endOfDay(_ now: Date) -> Date {
        let calendar = Calendar.current
        return calendar.date(byAdding: .day, value: 1, to: calendar.startOfDay(for: now)) ?? now
    }

    /// Boards give a clock time only. A train just after midnight belongs to the next day.
    private static func departureDate(of train: CommuteTrain, timezone: String, now: Date) -> Date? {
        guard let minutes = CommuteSchedule.minutes(train.departure.display) else { return nil }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: timezone) ?? .gmt
        guard let date = calendar.date(bySettingHour: minutes / 60, minute: minutes % 60, second: 0, of: now) else { return nil }
        return now.timeIntervalSince(date) > 12 * 60 * 60 ? calendar.date(byAdding: .day, value: 1, to: date) : date
    }
}

/// Today in the household's time zone, which can differ from the phone's.
struct HouseholdDay {
    let today: String
    let timezone: TimeZone
    /// The household's next midnight.
    let end: Date

    init(stats: DashboardStats, now: Date) {
        timezone = stats.timezone.flatMap { TimeZone(identifier: $0) } ?? .current
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = timezone
        today = stats.householdDate ?? CalendarSchedule(calendar: calendar).dayKey(now)
        end = calendar.date(byAdding: .day, value: 1, to: calendar.startOfDay(for: now)) ?? now
    }

    /// "Today", "Tomorrow", "Friday" or "Fri 8 Jan"
    func name(of day: String) -> String {
        let days = UpkeepDates.days(from: today, to: day)
        guard days > 1, let date = APIDate.day.date(from: day) else { return days == 1 ? "Tomorrow" : "Today" }
        let formatter = DateFormatter()
        formatter.locale = Money.locale
        formatter.dateFormat = days < 7 ? "EEEE" : "EEE d MMM"
        return formatter.string(from: date)
    }
}

extension [BinCollection] {
    /// "Food caddy, Garden and Paper"
    var names: String {
        let names = map(\.name)
        guard let last = names.last, names.count > 1 else { return names.first ?? "" }
        return names.dropLast().joined(separator: ", ") + " and " + last
    }
}

extension HouseholdDepartures {
    /// Trips whose event has not started, earliest first.
    func upcoming(at now: Date) -> [(departure: Departure, leaveAt: Date, start: Date)] {
        items.compactMap { item in
            guard let start = APIDate.parse(item.startTime), let leaveAt = APIDate.parse(item.leaveAt), start > now else { return nil }
            return (item, leaveAt, start)
        }.sorted { $0.leaveAt < $1.leaveAt }
    }
}

extension Bill {
    /// The next day a monthly bill goes out. A bill on the 31st goes out on a short month's last day.
    func nextMonthlyDate(from now: Date, calendar: Calendar = .current) -> Date? {
        guard period == .monthly, (1...31).contains(due),
              let month = calendar.date(from: calendar.dateComponents([.year, .month], from: now)) else { return nil }
        let today = calendar.startOfDay(for: now)
        return (0...1).lazy.compactMap { offset -> Date? in
            guard let start = calendar.date(byAdding: .month, value: offset, to: month),
                  let days = calendar.range(of: .day, in: .month, for: start)?.count else { return nil }
            return calendar.date(byAdding: .day, value: min(due, days) - 1, to: start)
        }.first { $0 >= today }
    }
}

extension CommutePreferences {
    /// When commuting next starts or stops, or nil when no commute is turned on.
    public func nextChange(after date: Date) -> Date? {
        guard hasValidStations else { return nil }
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "Europe/London") ?? .gmt
        let schedules = [toWork, toHome].filter(\.enabled)
        let changes = schedules.flatMap { schedule in
            (0...8).flatMap { day in
                [schedule.start, schedule.end].compactMap { clock -> Date? in
                    guard let minutes = CommuteSchedule.minutes(clock), let base = calendar.date(byAdding: .day, value: day, to: date),
                          let change = calendar.date(bySettingHour: minutes / 60, minute: minutes % 60, second: 0, of: base), change > date,
                          schedule.contains(change) != schedule.contains(change.addingTimeInterval(-60)) else { return nil }
                    return change
                }
            }
        }
        return changes.min()
    }
}
