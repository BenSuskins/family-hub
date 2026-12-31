import SwiftUI
import WidgetKit
import FamilyHubKit

/// The family's day on the Home Screen: the agenda, what still needs doing and what's for dinner.
struct TodayWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.today, url: { _ in WidgetLink.today }, face: TodayWidgetView.init) { _ in AppTheme.surface }
            .familyHubWidget("Today", "Your family's day: events, chores due and tonight's dinner.",
                             [.systemSmall, .systemMedium, .systemLarge, .accessoryCircular, .accessoryRectangular, .accessoryInline])
    }
}

struct TonightWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.tonight, url: { WidgetLink.dinner($0.data.dinner) }, face: TonightWidgetView.init) { TonightBackground(entry: $0) }
            .familyHubWidget("Tonight", "See what is for dinner.", [.systemSmall, .accessoryInline])
    }
}

/// Keeps the name it was registered with, so widgets that are already on a screen stay there.
struct MealPlanWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.mealPlan, url: { _ in WidgetLink.meals }, face: MealsWidgetView.init) { MealsBackground(photo: $0.photo) }
            .familyHubWidget("Meals", "See today's meals, or the next six dinners.", [.systemMedium, .systemLarge])
    }
}

struct UpNextWidget: Widget {
    var body: some WidgetConfiguration {
        dayConfiguration(WidgetKind.upNext, url: { _ in WidgetLink.calendar }, face: UpNextFace.init) { UpNextBackground(entry: $0) }
            .familyHubWidget("Up next", "See the next event and where it is.", [.systemSmall, .accessoryRectangular])
    }
}

struct ChoresWidget: Widget {
    var body: some WidgetConfiguration {
        AppIntentConfiguration(kind: WidgetKind.chores, intent: ChoresWidgetSettings.self, provider: ChoresProvider()) { entry in
            DayWidgetView(url: WidgetLink.today) { ChoresFace(entry: entry) } background: { AppTheme.surface }
        }
        .familyHubWidget("Chores", "See chores and tick them off.", [.systemSmall, .systemMedium, .accessoryCircular])
    }
}

private func dayConfiguration<Face: View, Background: View>(_ kind: String, url: @escaping (TodayEntry) -> URL, face: @escaping (TodayEntry) -> Face,
                                                            @ViewBuilder background: @escaping (TodayEntry) -> Background) -> some WidgetConfiguration {
    StaticConfiguration(kind: kind, provider: TodayProvider(kind: kind)) { entry in
        DayWidgetView(url: url(entry)) { face(entry) } background: { background(entry) }
    }
}

private struct DayWidgetView<Face: View, Background: View>: View {
    let url: URL
    @ViewBuilder let face: Face
    @ViewBuilder let background: Background

    var body: some View {
        WidgetSurfaceReader {
            face
                .widgetURL(url)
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

struct TonightWidgetView: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if surface.family == .accessoryInline { LockScreenDinner(entry: entry) } else { TonightFace(entry: entry) }
    }
}

struct MealsWidgetView: View {
    @Environment(\.widgetSurface) private var surface
    let entry: TodayEntry

    var body: some View {
        if surface.family == .systemLarge { WeekFace(entry: entry) } else { MealPlanFace(entry: entry) }
    }
}

struct MealsBackground: View {
    @Environment(\.widgetSurface) private var surface
    let photo: Data?

    var body: some View {
        if surface.family == .systemLarge { WeekBackground(photo: photo) } else { MealPlanBackground(photo: photo) }
    }
}

struct TonightBackground: View {
    let entry: TodayEntry

    var body: some View {
        if entry.hasData, entry.data.dinner != nil { DinnerBackground(photo: entry.photo) } else { AppTheme.departure }
    }
}
