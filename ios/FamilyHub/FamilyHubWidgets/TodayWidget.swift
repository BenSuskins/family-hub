import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

/// The family's day on the Home Screen: the agenda, what still needs doing and what's for dinner.
struct TodayWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.today, url: { _, _ in WidgetLink.today }, face: TodayWidgetView.init) { _ in AppTheme.surface }
            .familyHubWidget("Today", "Your family's day: events, chores due and tonight's dinner.",
                             [.systemSmall, .systemMedium, .systemLarge, .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

/// Tonight's dinner when small, today's meals when medium, and the week's dinners when large.
struct MealPlanWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.mealPlan, url: { showsOnlyDinner($1) ? WidgetLink.dinner($0.data.dinner) : WidgetLink.meals }, face: MealsWidgetView.init) { MealsBackground(entry: $0) }
            .familyHubWidget("Meals", "See tonight's dinner, today's meals or the next six dinners.", [.systemSmall, .systemMedium, .systemLarge, .accessoryInline])
    }

    private func showsOnlyDinner(_ family: WidgetFamily) -> Bool { family == .systemSmall || family == .accessoryInline }
}

struct UpNextWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.upNext, url: { _, _ in WidgetLink.calendar }, face: UpNextFace.init) { UpNextBackground(entry: $0) }
            .familyHubWidget("Up next", "See the next event and where it is.", [.systemSmall, .accessoryRectangular])
    }
}

struct ChoresWidget: Widget {
    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: WidgetKind.chores, intent: ChoresWidgetSettings.self, provider: ChoresProvider()) { entry in
            DayWidgetView(url: { _ in WidgetLink.today }) { ChoresFace(entry: entry) } background: { ChoresBackground(entry: entry) }
        }
        .familyHubWidget("Chores", "See chores and tick them off.", [.systemSmall, .systemMedium, .accessoryCircular])
    }
}

private func dayConfiguration<Face: View, Background: View>(_ kind: String, url: @escaping (TodayEntry, WidgetFamily) -> URL, face: @escaping (TodayEntry) -> Face,
                                                            @ViewBuilder background: @escaping (TodayEntry) -> Background) -> some WidgetConfiguration {
    StaticConfiguration(kind: kind, provider: TodayProvider(kind: kind)) { entry in
        DayWidgetView(url: { url(entry, $0) }) { face(entry) } background: { background(entry) }
    }
}

private struct DayWidgetView<Face: View, Background: View>: View {
    @Environment(\.widgetFamily) private var family
    let url: (WidgetFamily) -> URL
    @ViewBuilder let face: Face
    @ViewBuilder let background: Background

    var body: some View {
        WidgetSurfaceReader {
            face
                .widgetURL(url(family))
                .containerBackground(for: .widget) { background }
        }
    }
}

/// Today also comes to the Lock Screen, where each shape shows one part of the day.
struct TodayWidgetView: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        switch surface.family {
        case .accessoryInline: LockScreenDinner(entry: entry)
        case .accessoryCircular: LockScreenChores(entry: entry)
        case .accessoryRectangular: LockScreenEvent(entry: entry)
        default: TodayFace(entry: entry)
        }
    }
}

struct MealsWidgetView: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        switch surface.family {
        case .accessoryInline: LockScreenDinner(entry: entry)
        case .systemMedium: MealPlanFace(entry: entry)
        case .systemLarge: WeekFace(entry: entry)
        default: TonightFace(entry: entry)
        }
    }
}

struct MealsBackground: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        switch surface.family {
        case .systemMedium where entry.hasData && entry.data.meals.isEmpty: AppTheme.departure
        case .systemMedium: MealPlanBackground(photo: entry.photo)
        case .systemLarge: WeekBackground(photo: entry.photo)
        default: TonightBackground(entry: entry)
        }
    }
}

struct TonightBackground: View {
    let entry: TodayEntry

    var body: some View {
        if entry.hasData, entry.data.dinner != nil { DinnerBackground(photo: entry.photo) } else { AppTheme.departure }
    }
}
