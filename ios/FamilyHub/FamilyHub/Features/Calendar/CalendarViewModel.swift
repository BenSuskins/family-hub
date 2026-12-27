import Foundation
import Observation
import FamilyHubKit

enum CalendarViewMode: String, CaseIterable {
    case year = "Year"
    case month = "Month"
    case day = "Day"
    case week = "Week"
}

/// The screens above the year view, which is the root of the calendar's navigation.
enum CalendarRoute: Hashable {
    case month
    case timeline
    case event(CalendarEvent)
}

/// Everything on one day, in display order.
struct CalendarDay {
    var events: [CalendarEvent] = []
    var chores: [Chore] = []
    var meals: [MealPlan] = []
}

@Observable
@MainActor
final class CalendarViewModel {
    private(set) var state: ViewState<CalendarResponse> = .idle
    private(set) var isLoading = false
    private(set) var loadError: APIError?
    private(set) var selectedDate: Date
    private(set) var viewMode: CalendarViewMode
    /// Kept while the timeline closes, so a week does not turn into a day on its way out.
    private(set) var timelineShowsWeek: Bool
    private(set) var monthScale: Double
    private(set) var hourHeight: Double
    private(set) var navigationRevision = 0
    private(set) var users: [String: User] = [:]
    private(set) var snapshotMetadata: [String: SnapshotMetadata] = [:]
    private(set) var schedule: CalendarSchedule
    private(set) var openEvent: CalendarEvent?
    private var itemsByDay: [Date: CalendarDay] = [:]

    private let apiClient: any APIClientProtocol
    private let now: () -> Date
    private let preferences: UserDefaults?
    private var responses: [String: CalendarResponse] = [:]
    private var responseVersions: [String: Int] = [:]
    private var responseVersion = 0
    private var requests: [String: Task<CalendarResponse, Error>] = [:]
    private var loadIdentifier = UUID()
    private var failedMonths: Set<String> = []
    private var hasUsers = false
    @ObservationIgnored private var tabTappedAt = Date.distantPast
    @ObservationIgnored private var closedByTabTap: (mode: CalendarViewMode, date: Date)?

    init(apiClient: any APIClientProtocol, calendar: Calendar = .current,
         now: @escaping () -> Date = Date.init, preferences: UserDefaults? = .standard) {
        self.apiClient = apiClient
        self.schedule = CalendarSchedule(calendar: calendar)
        self.now = now
        self.preferences = preferences
        selectedDate = calendar.startOfDay(for: now())
        let savedMode = preferences?.string(forKey: "calendar.view").flatMap(CalendarViewMode.init(rawValue:)) ?? .month
        viewMode = savedMode
        timelineShowsWeek = savedMode == .week
        monthScale = min(2, max(0.6, preferences?.object(forKey: "calendar.monthScale") as? Double ?? 1))
        hourHeight = min(120, max(44, preferences?.object(forKey: "calendar.hourHeight") as? Double ?? 64))
    }

    // Avoid the Swift 6 isolated deinit runtime crash in synchronous callers.
    nonisolated deinit {}

    var currentMonth: Date { schedule.monthStart(containing: selectedDate) }
    var currentMonthSnapshotMetadata: SnapshotMetadata? { snapshotMetadata[schedule.monthKey(currentMonth)] }
    var currentWeekStart: Date { schedule.weekStart(containing: selectedDate) }
    var today: Date { now() }
    var requestKey: String { "\(viewMode.rawValue)-\(schedule.dayKey(selectedDate))-\(schedule.calendar.timeZone.identifier)-\(schedule.calendar.firstWeekday)" }

    var timelineDays: [Date] {
        let start = timelineShowsWeek ? currentWeekStart : selectedDate
        let count = timelineShowsWeek ? 7 : 1
        return (0..<count).map { schedule.adding(.day, value: $0, to: start) }
    }

    func updateCalendar(_ calendar: Calendar) {
        guard calendar != schedule.calendar else { return }
        let date = schedule.calendar.dateComponents([.year, .month, .day], from: selectedDate)
        cancelLoads()
        schedule = CalendarSchedule(calendar: calendar)
        selectedDate = calendar.date(from: date) ?? selectedDate
        responses = [:]
        failedMonths.removeAll()
        snapshotMetadata = [:]
        responseVersions = [:]
        itemsByDay = [:]
        state = .idle
    }

    func setView(_ mode: CalendarViewMode) {
        openEvent = nil
        guard mode != viewMode else { return }
        viewMode = mode
        if mode == .day || mode == .week { timelineShowsWeek = mode == .week }
        preferences?.set(mode.rawValue, forKey: "calendar.view")
    }

    func setMonthScale(_ scale: Double) {
        monthScale = min(2, max(0.6, scale))
        preferences?.set(monthScale, forKey: "calendar.monthScale")
    }

    func setHourHeight(_ height: Double) {
        hourHeight = min(120, max(44, height))
        preferences?.set(hourHeight, forKey: "calendar.hourHeight")
    }

    func selectDate(_ date: Date) {
        let day = schedule.calendar.startOfDay(for: date)
        if day != selectedDate { selectedDate = day }
    }

    func openDay(_ date: Date) {
        selectDate(date)
        setView(.day)
    }

    func openMonth(_ date: Date) {
        selectDate(date)
        setView(.month)
    }

    /// The navigation stack. The view mode decides which screens are open, so the
    /// saved mode, the view menu and the system back gesture always agree.
    var path: [CalendarRoute] {
        get {
            let screens: [CalendarRoute] = switch viewMode {
            case .year: []
            case .month: [.month]
            case .day, .week: [.month, .timeline]
            }
            return screens + (openEvent.map { [.event($0)] } ?? [])
        }
        set {
            if newValue.isEmpty, viewMode != .year {
                closedByTabTap = (viewMode, Date())
                // The system can close the screens after it reports the tap.
                if isRecent(tabTappedAt) { Task { await finishTabTap() } }
            }
            if newValue.contains(.timeline) {
                setView(viewMode == .week ? .week : .day)
            } else {
                setView(newValue.contains(.month) ? .month : .year)
            }
            if case .event(let event) = newValue.last { openEvent = event }
        }
    }

    /// Follows the month grid without losing the selected day when it is already in view.
    func showMonth(_ month: Date) {
        guard schedule.monthStart(containing: month) != currentMonth else { return }
        let isThisMonth = schedule.monthStart(containing: today) == schedule.monthStart(containing: month)
        selectDate(isThisMonth ? today : schedule.monthStart(containing: month))
    }

    func goToToday() {
        selectDate(now())
        navigationRevision += 1
    }

    /// Tapping the calendar tab again goes to today and keeps the current view.
    func returnToToday() async {
        tabTappedAt = Date()
        await finishTabTap()
    }

    /// The system answers the same tap by closing back to Year, so this waits a moment and
    /// reopens the view that was showing.
    private func finishTabTap() async {
        try? await Task.sleep(for: .milliseconds(50))
        goToToday()
        guard let closedByTabTap, isRecent(closedByTabTap.date) else { return }
        self.closedByTabTap = nil
        setView(closedByTabTap.mode)
    }

    private func isRecent(_ date: Date) -> Bool { Date().timeIntervalSince(date) < 1 }

    func hasLoaded(_ month: Date) -> Bool { responses[schedule.monthKey(month)] != nil }

    func itemsUnavailable(for day: Date) -> Bool {
        failedMonths.contains(schedule.monthKey(day))
    }

    func load(forceRefresh: Bool = false, showsProgress: Bool = true) async {
        let identifier = UUID()
        loadIdentifier = identifier
        loadError = nil
        failedMonths.removeAll()
        guard viewMode != .year else {
            requests.values.forEach { $0.cancel() }
            requests = [:]
            isLoading = false
            return
        }
        let required = requiredMonths()
        let months = required + adjacentMonths(to: required)
        cancelRequests(keeping: forceRefresh ? [] : months)
        isLoading = forceRefresh && showsProgress || !required.allSatisfy { hasLoaded($0) }
        if responses.isEmpty { state = .loading }
        defer { if loadIdentifier == identifier { isLoading = false } }

        await loadMonths(months, required: required, forceRefresh: forceRefresh, identifier: identifier)
        guard isCurrentLoad(identifier) else { return }
        if !hasUsers || forceRefresh { await loadUsers(identifier: identifier) }
        guard isCurrentLoad(identifier) else { return }
        if responses.isEmpty, let loadError { state = .failed(loadError) }
    }

    /// False once a newer load has started or this one was cancelled.
    private func isCurrentLoad(_ identifier: UUID) -> Bool {
        !Task.isCancelled && loadIdentifier == identifier
    }

    /// The months on screen, earliest first.
    private func requiredMonths() -> [Date] {
        let visibleMonths = viewMode == .month ? [] : timelineDays.map { schedule.monthStart(containing: $0) }
        return Array(Set(visibleMonths + [currentMonth])).sorted()
    }

    /// The months to fetch ahead, nearest first.
    private func adjacentMonths(to required: [Date]) -> [Date] {
        guard let first = required.first, let last = required.last else { return [] }
        let prefetchRadius = viewMode == .month ? 3 : 1
        return (1...prefetchRadius).flatMap { distance in
            [
                schedule.adding(.month, value: -distance, to: first),
                schedule.adding(.month, value: distance, to: last),
            ]
        }.filter { !required.contains($0) }
    }

    private func cancelRequests(keeping months: [Date]) {
        let keys = Set(months.map { schedule.monthKey($0) })
        for key in Array(requests.keys) where !keys.contains(key) {
            requests.removeValue(forKey: key)?.cancel()
        }
    }

    private func loadMonths(_ months: [Date], required: [Date], forceRefresh: Bool, identifier: UUID) async {
        for month in months {
            guard isCurrentLoad(identifier) else { return }
            if !required.contains(month) { isLoading = false }
            do {
                try await loadMonth(month, forceRefresh: forceRefresh, identifier: identifier)
            } catch {
                guard isCurrentLoad(identifier) else { return }
                recordFailure(error, for: month, isRequired: required.contains(month))
            }
        }
    }

    private func loadMonth(_ month: Date, forceRefresh: Bool, identifier: UUID) async throws {
        let key = schedule.monthKey(month)
        if !forceRefresh, responses[key] != nil, await isFresh(key) { return }
        let request = requests[key] ?? Task { try await apiClient.fetchCalendar(view: "month", date: month, forceRefresh: forceRefresh) }
        requests[key] = request
        let response = try await request.value
        guard isCurrentLoad(identifier) else { return }
        let metadata = await apiClient.snapshotMetadata(for: "calendar-\(key)")
        guard isCurrentLoad(identifier) else { return }
        requests[key] = nil
        responses[key] = response
        snapshotMetadata[key] = metadata
        responseVersion += 1
        responseVersions[key] = responseVersion
        publish()
    }

    /// A month without metadata counts as fresh, because there is nothing to expire.
    private func isFresh(_ key: String) async -> Bool {
        if snapshotMetadata[key] == nil {
            snapshotMetadata[key] = await apiClient.snapshotMetadata(for: "calendar-\(key)")
        }
        return snapshotMetadata[key]?.isFresh ?? true
    }

    private func recordFailure(_ error: Error, for month: Date, isRequired: Bool) {
        let key = schedule.monthKey(month)
        requests[key] = nil
        guard isRequired else { return }
        failedMonths.insert(key)
        loadError = .from(error)
    }

    private func loadUsers(identifier: UUID) async {
        // Names do not prevent access to the calendar, so a failure is not shown.
        guard let userList = try? await apiClient.fetchUsers(), isCurrentLoad(identifier) else { return }
        users = userList.keyedByID
        hasUsers = true
    }

    func cancelLoads() {
        loadIdentifier = UUID()
        requests.values.forEach { $0.cancel() }
        requests = [:]
        isLoading = false
    }

    func day(_ date: Date) -> CalendarDay {
        itemsByDay[schedule.calendar.startOfDay(for: date)] ?? CalendarDay()
    }

    func events(for day: Date) -> [CalendarEvent] { self.day(day).events }
    func chores(for day: Date) -> [Chore] { self.day(day).chores }
    func meals(for day: Date) -> [MealPlan] { self.day(day).meals }

    func hasItems(for day: Date) -> Bool {
        let day = self.day(day)
        return !day.events.isEmpty || !day.chores.isEmpty || !day.meals.isEmpty
    }

    private func combined() -> CalendarResponse {
        let values = responses.keys.sorted { (responseVersions[$0] ?? 0) > (responseVersions[$1] ?? 0) }
            .compactMap { responses[$0] }
        return CalendarResponse(
            chores: unique(values.flatMap(\.chores), id: { $0.id }),
            events: unique(values.flatMap(\.events), id: { $0.id }),
            meals: unique(values.flatMap(\.meals), id: { $0.id })
        )
    }

    private func unique<Item>(_ items: [Item], id: (Item) -> String) -> [Item] {
        var identifiers: Set<String> = []
        return items.filter { identifiers.insert(id($0)).inserted }
    }

    private func publish() {
        let response = combined()
        itemsByDay = index(response)
        state = .loaded(response)
    }

    /// Sorts the items into days once per load, so scrolling only looks them up.
    private func index(_ response: CalendarResponse) -> [Date: CalendarDay] {
        let months = responses.keys.sorted().compactMap { schedule.date(forDayKey: $0 + "-01") }
        guard let first = months.first, let last = months.last else { return [:] }
        let interval = DateInterval(start: first, end: schedule.adding(.month, value: 1, to: last))
        var result: [Date: CalendarDay] = [:]
        let events = response.events.sorted {
            if $0.allDay != $1.allDay { return $0.allDay }
            return $0.startTime == $1.startTime ? $0.id < $1.id : $0.startTime < $1.startTime
        }
        for event in events {
            for day in schedule.days(occupiedBy: event, in: interval) {
                result[day, default: CalendarDay()].events.append(event)
            }
        }
        for chore in response.chores.sorted(by: { $0.name < $1.name }) {
            guard let day = chore.dueDate.flatMap({ schedule.date(forDayKey: $0) }) else { continue }
            result[day, default: CalendarDay()].chores.append(chore)
        }
        let order = ["breakfast", "lunch", "dinner"]
        let meals = response.meals.sorted {
            (order.firstIndex(of: $0.mealType) ?? 3) < (order.firstIndex(of: $1.mealType) ?? 3)
        }
        for meal in meals {
            guard let day = schedule.date(forDayKey: meal.date) else { continue }
            result[day, default: CalendarDay()].meals.append(meal)
        }
        return result
    }
}
