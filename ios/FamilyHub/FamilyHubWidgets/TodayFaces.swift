import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

// Each face draws one widget from a prepared entry.

extension TodayEntry {
    /// Shown in place of the widget when there is nothing true to show.
    var problem: String? {
        switch status {
        case .ok, .cached: nil
        case .signedOut: "Open Family Hub to sign in"
        case .unavailable: "Can't reach the hub"
        }
    }

    /// When the snapshot was taken, if the server could not be reached since.
    var savedAt: Date? { status == .cached ? data.capturedAt : nil }

    /// What is left of today: timed events in order, then those that last all day.
    var eventsLeft: [TodayWidgetData.Item] {
        guard hasData else { return [] }
        let timed = data.events.filter { $0.isAllDay != true && ($0.eventEnd ?? $0.eventStart ?? .distantPast) > date }
        return timed.sorted { ($0.eventStart ?? .distantFuture) < ($1.eventStart ?? .distantFuture) } + data.events.filter { $0.isAllDay == true }
    }

    /// Shares `limit` rows between events and chores, so neither hides the other.
    func plan(_ limit: Int) -> (events: [TodayWidgetData.Item], chores: [TodayWidgetData.Item]) {
        let events = eventsLeft.prefix(max((limit + 1) / 2, limit - chores.count))
        return (Array(events), Array(chores.prefix(limit - events.count)))
    }
}

extension TodayWidgetData.Item {
    var when: String {
        guard isAllDay != true, let eventStart else { return "All day" }
        return eventStart.formatted(date: .omitted, time: .shortened)
    }

    var whenAndWhere: String { [when, subtitle].compactMap { $0 }.joined(separator: ", ") }
}

struct ProblemFace: View {
    let label: WidgetLabel
    let text: String

    var body: some View { WidgetMessage(label: label, art: .symbol("exclamationmark.circle.fill", AppTheme.secondary), text: text) }
}

/// One chore with its tick.
struct ChoreTickRow: View {
    let item: TodayWidgetData.Item
    let entry: TodayEntry
    /// Wide widgets show who as initials, so the line has room for when.
    var showsInitials = false
    var showsDetail = true

    var body: some View {
        WidgetTickRow(title: item.title, detail: showsDetail ? detail : nil, isLate: item.isOverdue, initials: showsInitials ? item.initials : nil, state: state,
                      actionLabel: "Complete \(item.title)", intent: item.choreID.map { CompleteChoreIntent(choreID: $0) })
    }

    private var state: WidgetTickState {
        guard let choreID = item.choreID else { return .ready }
        return choreID == entry.pendingChoreID ? .saving : choreID == entry.failedChoreID ? .failed : .ready
    }

    private var detail: String? {
        if showsInitials { return item.isOverdue ? item.overdueSince.map { "Overdue since \($0)" } ?? "Overdue" : item.timeLabel ?? "Today" }
        guard let who = item.assignee else { return item.isOverdue ? "Overdue" : item.timeLabel ?? "Anyone" }
        return item.isOverdue ? "\(who), overdue" : [who, item.timeLabel].compactMap { $0 }.joined(separator: ", ")
    }
}

// MARK: - Today

struct TodayFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if let problem = entry.problem {
            ProblemFace(label: WidgetLabel(text: "Today", symbol: "calendar"), text: problem)
        } else {
            switch surface.family {
            case .systemLarge: large
            case .systemMedium: medium
            default: small
            }
        }
    }

    private func heading(_ date: Date.FormatStyle) -> WidgetDate {
        WidgetDate(title: entry.date.formatted(.dateTime.weekday(.wide)), date: entry.date.formatted(date), savedAt: entry.savedAt)
    }

    @ViewBuilder private var small: some View {
        if entry.eventsLeft.isEmpty && entry.data.choreCount == 0 && entry.data.dinner == nil {
            WidgetEmptyDay(heading: heading(.dateTime.day()), art: .sky(at: entry.date), text: "Nothing on")
        } else {
            ViewThatFits(in: .vertical) {
                small(showsDetail: true, showsDinner: true)
                small(showsDetail: false, showsDinner: true)
                small(showsDetail: false, showsDinner: false)
            }
        }
    }

    private func small(showsDetail: Bool, showsDinner: Bool) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            heading(.dateTime.day())
            Spacer(minLength: 0)
            if let event = entry.eventsLeft.first {
                WidgetEventRow(title: event.title, detail: showsDetail ? event.when : nil, colorHex: event.colorHex)
            } else if entry.data.choreCount > 0 {
                WidgetIconRow(symbol: "checklist", text: entry.data.choreCount == 1 ? "1 chore to do" : "\(entry.data.choreCount) chores to do")
            } else {
                WidgetIconRow(symbol: "checkmark", text: "Nothing on")
            }
            if showsDinner, let dinner = entry.data.dinner {
                WidgetIconRow(symbol: "fork.knife", text: dinner.name, tint: AppTheme.clay)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    private var medium: some View {
        HStack(alignment: .top, spacing: 16) {
            VStack(alignment: .leading, spacing: 0) {
                heading(.dateTime.day())
                Spacer(minLength: 0)
                if let dinner = entry.data.dinner {
                    Link(destination: WidgetLink.dinner(dinner)) {
                        VStack(alignment: .leading, spacing: 0) {
                            WidgetLabel(text: "Tonight", symbol: "fork.knife", tint: AppTheme.clay)
                            Text(dinner.name).font(WidgetText.row.weight(.semibold)).lineLimit(2).multilineTextAlignment(.leading)
                        }
                    }
                }
            }
            .frame(width: 100)
            if entry.eventsLeft.isEmpty && entry.chores.isEmpty {
                nothingOn.frame(maxHeight: .infinity)
            } else {
                ViewThatFits(in: .vertical) {
                    rows(3)
                    rows(3, showsDetail: false)
                    rows(2)
                    rows(2, showsDetail: false)
                    rows(1)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
    }

    private func rows(_ limit: Int, showsDetail: Bool = true) -> some View {
        let plan = entry.plan(limit)
        return VStack(alignment: .leading, spacing: showsDetail ? 12 : 4) {
            events(plan.events, showsDetail: showsDetail)
            chores(plan.chores, showsInitials: false, showsDetail: showsDetail)
        }
    }

    private func events(_ items: [TodayWidgetData.Item], showsDetail: Bool = true) -> some View {
        ForEach(items) { item in
            Link(destination: WidgetLink.calendar) { WidgetEventRow(title: item.title, detail: showsDetail ? item.whenAndWhere : nil, time: showsDetail ? nil : item.when, colorHex: item.colorHex) }
        }
    }

    private func chores(_ items: [TodayWidgetData.Item], showsInitials: Bool, showsDetail: Bool = true) -> some View {
        ForEach(items) { ChoreTickRow(item: $0, entry: entry, showsInitials: showsInitials, showsDetail: showsDetail) }
    }

    private var nothingOn: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Nothing on today").font(WidgetText.headline).frame(maxWidth: .infinity, alignment: .leading)
            sky(size: surface.family == .systemLarge ? 120 : 72).frame(maxHeight: .infinity, alignment: .bottom)
        }
    }

    private func sky(size: CGFloat) -> some View {
        WidgetArtwork(art: .sky(at: entry.date), size: size).frame(maxWidth: .infinity, alignment: .trailing)
    }

    private var large: some View {
        VStack(alignment: .leading, spacing: 12) {
            heading(.dateTime.day().month(.wide))
            if entry.eventsLeft.isEmpty && entry.chores.isEmpty {
                nothingOn.frame(maxHeight: .infinity)
            } else {
                ViewThatFits(in: .vertical) {
                    sections(5)
                    sections(4)
                    sections(3)
                    sections(2)
                }
                .frame(maxHeight: .infinity)
            }
            if let dinner = entry.data.dinner { DinnerTile(dinner: dinner, photo: entry.photo) }
        }
    }

    private func sections(_ limit: Int) -> some View {
        let plan = entry.plan(limit)
        return VStack(alignment: .leading, spacing: 12) {
            events(plan.events)
            if !plan.events.isEmpty && !plan.chores.isEmpty { Rectangle().fill(AppTheme.border).frame(height: 1) }
            chores(plan.chores, showsInitials: true)
        }
    }
}

private struct DinnerTile: View {
    @Environment(\.widgetSurface) private var surface
    let dinner: TodayWidgetData.Meal
    let photo: Data?

    var body: some View {
        Link(destination: WidgetLink.dinner(dinner)) {
            HStack(spacing: 0) {
                VStack(alignment: .leading, spacing: 0) {
                    WidgetLabel(text: "Tonight", symbol: "fork.knife", tint: AppTheme.clay)
                    Text(dinner.name).font(WidgetText.title).lineLimit(2).multilineTextAlignment(.leading)
                }
                .padding(12)
                if DinnerPicture.isShown(photo, on: surface) { DinnerPicture(photo: photo).frame(width: 104) }
            }
            .frame(height: 72)
            .background(AppTheme.departure.opacity(surface.isFullColor ? 1 : 0.15))
            .clipShape(RoundedRectangle(cornerRadius: AppRadius.control))
        }
    }
}

// MARK: - Meals

struct TonightFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if let problem = entry.problem {
            ProblemFace(label: label(AppTheme.clay), text: problem)
        } else if let dinner = entry.data.dinner {
            let isOnPhoto = DinnerPicture.isShown(entry.photo, on: surface)
            VStack(alignment: .leading, spacing: isOnPhoto ? 0 : 4) {
                if isOnPhoto { Spacer(minLength: 0) }
                label(isOnPhoto ? AppTheme.onPhoto : AppTheme.clay)
                if !isOnPhoto { Spacer(minLength: 0) }
                Text(dinner.name)
                    .font(isOnPhoto ? WidgetText.headline : .title2.weight(.bold))
                    .lineLimit(isOnPhoto ? 2 : 3)
                    .minimumScaleFactor(0.7)
                    .foregroundStyle(isOnPhoto ? AppTheme.onPhoto : AppTheme.ink)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        } else {
            WidgetMessage(label: label(AppTheme.clay), art: .plate, text: "No dinner planned")
        }
    }

    private func label(_ tint: Color) -> WidgetLabel {
        WidgetLabel(text: "Tonight", symbol: "fork.knife", tint: tint, savedAt: entry.savedAt)
    }
}

struct MealPlanFace: View {
    static let photoWidth: CGFloat = 132

    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if let problem = entry.problem {
            ProblemFace(label: label, text: problem)
        } else if entry.data.meals.isEmpty {
            WidgetMessage(label: label, art: .plate, text: "No meals planned today")
        } else if DinnerPicture.isShown(entry.photo, on: surface) {
            meals.padding(.leading, Self.photoWidth)
        } else {
            HStack(spacing: 16) {
                VStack(alignment: .leading, spacing: 0) {
                    WidgetBadge(symbol: "fork.knife", tint: AppTheme.clay)
                    Spacer(minLength: 0)
                    Text("Today's meals").font(WidgetText.title).lineLimit(2)
                }
                .frame(width: 80, alignment: .leading)
                meals
            }
        }
    }

    private var label: WidgetLabel { WidgetLabel(text: "Meals", symbol: "fork.knife", tint: AppTheme.clay, savedAt: entry.savedAt) }

    /// Dinner stays when there is no room for every meal.
    private var meals: some View {
        ViewThatFits(in: .vertical) {
            list(entry.data.meals, spacing: 8)
            list(entry.data.meals, spacing: 4)
            list(Array(entry.data.meals.suffix(2)), spacing: 8)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
    }

    private func list(_ meals: [TodayWidgetData.Meal], spacing: CGFloat) -> some View {
        VStack(alignment: .leading, spacing: spacing) {
            ForEach(meals) { meal in
                let isDinner = meal.slot == .dinner
                VStack(alignment: .leading, spacing: 0) {
                    HStack(spacing: 0) {
                        Text(isDinner ? "Tonight" : meal.slot.label)
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(isDinner ? AppTheme.clay : AppTheme.secondary)
                        Spacer(minLength: 0)
                        if let savedAt = entry.savedAt, meal.id == meals.first?.id { SavedAt(date: savedAt) }
                    }
                    Text(meal.name).font(isDinner ? WidgetText.headline : WidgetText.row).lineLimit(1).minimumScaleFactor(0.8)
                }
                .accessibilityElement(children: .combine)
            }
        }
    }
}

/// The photo fills the left edge, which only a background can reach.
struct MealPlanBackground: View {
    let photo: Data?

    var body: some View {
        AppTheme.surface.overlay(alignment: .leading) { DinnerPicture(photo: photo).frame(width: MealPlanFace.photoWidth) }
    }
}

/// The next six dinners, under a photo of tonight's.
struct WeekFace: View {
    static let photoHeight: CGFloat = 124

    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if let problem = entry.problem {
            ProblemFace(label: label, text: problem)
        } else if let week = entry.week {
            VStack(alignment: .leading, spacing: 8) {
                if DinnerPicture.isShown(entry.photo, on: surface) { Color.clear.frame(height: Self.photoHeight - AppMetrics.cardPadding) } else { label }
                WeekDinners(data: week)
            }
        } else {
            ProblemFace(label: label, text: "Can't reach the hub")
        }
    }

    private var label: WidgetLabel { WidgetLabel(text: "Dinners", symbol: "fork.knife", tint: AppTheme.clay, savedAt: entry.savedAt) }
}

struct WeekBackground: View {
    let photo: Data?

    var body: some View {
        AppTheme.surface.overlay(alignment: .top) { DinnerPicture(photo: photo).frame(height: WeekFace.photoHeight) }
    }
}

struct WeekDinners: View {
    let data: HubWidgetData

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(data.rows) { row in
                let offset = row.look?.days ?? 0
                let day = Calendar.current.date(byAdding: .day, value: offset, to: data.capturedAt) ?? data.capturedAt
                HStack(spacing: 8) {
                    Text(day, format: .dateTime.weekday(.abbreviated))
                        .font(WidgetText.label)
                        .foregroundStyle(offset == 0 ? AppTheme.clay : AppTheme.secondary)
                        .frame(width: 32, alignment: .leading)
                    Text(day, format: .dateTime.day())
                        .font(.system(.headline, design: .rounded, weight: .bold))
                        .frame(width: 24, alignment: .leading)
                    Text(row.title.isEmpty ? "Nothing planned" : row.title)
                        .font(offset == 0 ? WidgetText.headline : WidgetText.row)
                        .foregroundStyle(row.title.isEmpty ? AppTheme.secondary : AppTheme.ink)
                }
                .lineLimit(1)
                .minimumScaleFactor(0.8)
                .frame(maxHeight: .infinity)
                .accessibilityElement(children: .combine)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - Up next

struct UpNextFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if surface.family == .accessoryRectangular {
            LockScreenEvent(entry: entry)
        } else if let problem = entry.problem {
            ProblemFace(label: label("Up next", AppTheme.accent), text: problem)
        } else if let event = entry.nextEvent, let start = event.eventStart {
            let title = WidgetCountdown.minutes(to: start, at: entry.date).map { "In \($0) min" } ?? (start <= entry.date ? "Now" : "Up next")
            WidgetFactFace(label: label(title, UpNextBackground.tint(event)), fact: start.formatted(date: .omitted, time: .shortened),
                           title: event.title, detail: event.subtitle, hidesTitle: true, hidesDetail: true)
        } else {
            WidgetMessage(label: label("Up next", AppTheme.accent), art: .sky(at: entry.date), text: "Nothing else today")
        }
    }

    private func label(_ text: String, _ tint: Color) -> WidgetLabel {
        WidgetLabel(text: text, symbol: "calendar", tint: tint, savedAt: entry.savedAt)
    }
}

/// A light wash of the event's calendar colour.
struct UpNextBackground: View {
    let entry: TodayEntry

    static func tint(_ event: TodayWidgetData.Item) -> Color {
        // Calendar colours can be pale, so text moves halfway to the ink colour.
        event.colorHex.flatMap { Color(hex: $0) }?.mix(with: AppTheme.ink, by: 0.5) ?? AppTheme.accent
    }

    var body: some View {
        if entry.hasData && entry.nextEvent == nil {
            AppTheme.sage
        } else {
            AppTheme.surface.overlay(entry.nextEvent?.colorHex.flatMap { Color(hex: $0) }?.opacity(0.14) ?? .clear)
        }
    }
}

struct LockScreenEvent: View {
    let entry: TodayEntry

    var body: some View {
        if let problem = entry.problem {
            Text(problem).font(.caption)
        } else if let event = entry.nextEvent {
            LockScreenRow(title: event.title, detail: event.whenAndWhere)
        } else {
            Text("Nothing else today").font(.headline)
        }
    }
}

struct LockScreenRow: View {
    let title: String
    let detail: String

    var body: some View {
        HStack(spacing: 8) {
            Capsule().frame(width: 4).widgetAccentable().accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 0) {
                Text(title).font(.headline).lineLimit(1)
                Text(detail).font(.subheadline).lineLimit(1)
            }
            .privacySensitive()
            Spacer(minLength: 0)
        }
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityElement(children: .combine)
    }
}

// MARK: - Chores

struct ChoresBackground: View {
    let entry: TodayEntry

    var body: some View { entry.hasData && entry.chores.isEmpty ? AppTheme.sage : AppTheme.surface }
}

struct ChoresFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if surface.family == .accessoryCircular {
            LockScreenChores(entry: entry)
        } else if let problem = entry.problem {
            ProblemFace(label: label, text: problem)
        } else if entry.chores.isEmpty {
            WidgetMessage(label: label, art: .done, text: "No chores to do")
        } else if surface.family == .systemMedium {
            medium
        } else {
            VStack(alignment: .leading, spacing: 2) {
                WidgetListHeading(name: "Chores to do", symbol: "checklist", count: entry.data.choreCount, tint: AppTheme.clay, savedAt: entry.savedAt)
                FittedTickRows(rows: entry.chores) { ChoreTickRow(item: $0, entry: entry, showsDetail: $1) }
            }
        }
    }

    private var label: WidgetLabel { WidgetLabel(text: "Chores", symbol: "checklist", tint: AppTheme.clay, savedAt: entry.savedAt) }

    private var medium: some View {
        HStack(spacing: 16) {
            VStack(alignment: .leading, spacing: 0) {
                if let savedAt = entry.savedAt { SavedAt(date: savedAt) } else { WidgetBadge(symbol: "checklist", tint: AppTheme.clay) }
                Spacer(minLength: 0)
                WidgetFact(text: "\(entry.data.choreCount)")
                Text(entry.data.choreCount == 1 ? "chore to do" : "chores to do").font(WidgetText.detail).foregroundStyle(AppTheme.secondary)
                if entry.data.overdueCount > 0 {
                    Text("\(entry.data.overdueCount) overdue").font(WidgetText.label).foregroundStyle(AppTheme.clay)
                }
            }
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .frame(width: 80, alignment: .leading)
            .accessibilityElement(children: .combine)
            FittedTickRows(rows: entry.chores, spacing: 12) { ChoreTickRow(item: $0, entry: entry, showsInitials: true, showsDetail: $1) }
        }
    }
}

struct LockScreenChores: View {
    let entry: TodayEntry

    var body: some View {
        ZStack {
            AccessoryWidgetBackground()
            VStack(spacing: 0) {
                Image(systemName: "checklist").font(.caption)
                if entry.hasData {
                    Text(entry.data.choreCount, format: .number).font(.system(.title2, design: .rounded, weight: .bold)).widgetAccentable()
                } else {
                    Image(systemName: "exclamationmark")
                }
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(entry.problem ?? "\(entry.data.choreCount) chores to do")
    }
}

struct LockScreenDinner: View {
    let entry: TodayEntry

    var body: some View {
        Text(entry.problem ?? entry.data.dinner.map { "Dinner: \($0.name)" } ?? "No dinner planned")
    }
}
