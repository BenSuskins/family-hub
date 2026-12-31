import SwiftUI
import WidgetKit
import FamilyHubKit

/// The family's day on the Home Screen: the agenda, what still needs doing and what's for dinner.
struct TodayWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.today, url: WidgetLink.today, face: TodayWidgetView.init) { _ in AppTheme.surface }
            .familyHubWidget("Today", "Your family's day: events, chores due and tonight's dinner.",
                             [.systemSmall, .systemMedium, .systemLarge, .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

struct TonightWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.tonight, url: WidgetLink.meals, face: TonightWidgetView.init) { TonightBackground(entry: $0) }
            .familyHubWidget("Tonight", "See what is for dinner.", [.systemSmall, .accessoryInline])
    }
}

struct MealPlanWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.mealPlan, url: WidgetLink.meals, face: MealPlanFace.init) { MealPlanBackground(photo: $0.photo) }
            .familyHubWidget("Meal plan", "See today's breakfast, lunch and dinner.", [.systemMedium])
    }
}

struct UpNextWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.upNext, url: WidgetLink.calendar, face: UpNextFace.init) { UpNextBackground(entry: $0) }
            .familyHubWidget("Up next", "See the next event and where it is.", [.systemSmall, .accessoryRectangular])
    }
}

struct ChoresWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.chores, url: WidgetLink.today, face: ChoresFace.init) { _ in AppTheme.surface }
            .familyHubWidget("Chores", "See chores and tick them off.", [.systemSmall, .systemMedium, .accessoryCircular])
    }
}

private func dayConfiguration<Face: View, Background: View>(_ kind: String, url: URL, face: @escaping (TodayEntry) -> Face,
                                                            @ViewBuilder background: @escaping (TodayEntry) -> Background) -> some WidgetConfiguration {
    StaticConfiguration(kind: kind, provider: TodayProvider(kind: kind)) { entry in
        WidgetSurfaceReader {
            face(entry)
                .widgetURL(url)
                .containerBackground(for: .widget) { background(entry) }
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

struct TonightWidgetView: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if surface.family == .accessoryInline { LockScreenDinner(entry: entry) } else { TonightFace(entry: entry) }
    }
}

struct TonightBackground: View {
    let entry: TodayEntry

    var body: some View {
        if entry.hasData, entry.data.dinner != nil { DinnerBackground(photo: entry.photo) } else { AppTheme.departure }
    }
}
