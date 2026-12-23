import SwiftUI
import FamilyHubKit

/// How the all-day area is drawn. Real all-day events come first, with meals and
/// chores in a slim area underneath.
struct CalendarAllDayStyle {
    let isWeek: Bool
    /// Whether a column fits names and events that open on a tap. An iPhone week is too
    /// narrow, so it shows numbers and opens the day's list instead.
    let isWide: Bool
    let lineHeight: Double

    static let capacity = 3
    static let padding = 4.0

    var summaryHeight: Double { isWide ? 44 : lineHeight }

    @MainActor
    func layout(for days: [Date], in viewModel: CalendarViewModel) -> CalendarWeekLayout {
        viewModel.schedule.allDayLayout(days: days, events: days.flatMap { viewModel.events(for: $0) }, capacity: Self.capacity)
    }

    func barsHeight(_ layout: CalendarWeekLayout) -> Double {
        let hidesEvents = layout.hiddenCounts.contains { $0 > 0 }
        let lines = hidesEvents ? Self.capacity : (layout.bars.map(\.line).max() ?? -1) + 1
        return Double(lines) * lineHeight
    }

    /// Zero when the days have no all-day items. Otherwise tall enough to tap.
    @MainActor
    func height(for days: [Date], in viewModel: CalendarViewModel) -> Double {
        let hasSummary = days.contains { !viewModel.meals(for: $0).isEmpty || !viewModel.chores(for: $0).isEmpty }
        let content = barsHeight(layout(for: days, in: viewModel)) + (hasSummary ? summaryHeight : 0)
        return content == 0 ? 0 : max(44, content + Self.padding * 2)
    }
}

/// The all-day items for one page of days.
struct CalendarAllDayPage: View {
    let viewModel: CalendarViewModel
    let state: CalendarTimelineState
    let days: [Date]
    let style: CalendarAllDayStyle

    var body: some View {
        let layout = style.layout(for: days, in: viewModel)
        if style.isWeek {
            VStack(spacing: 0) {
                bars(layout)
                HStack(spacing: 0) {
                    ForEach(days, id: \.self) { day in
                        summary(day).frame(maxWidth: .infinity, alignment: style.isWide ? .leading : .center)
                    }
                }
                .frame(height: style.summaryHeight)
                .allowsHitTesting(false)
                .accessibilityHidden(true)
            }
            .padding(.vertical, CalendarAllDayStyle.padding)
            .frame(maxHeight: .infinity, alignment: .top)
            .background {
                HStack(spacing: 0) {
                    ForEach(days, id: \.self) { dayButton($0) }
                }
            }
        } else {
            VStack(spacing: 0) {
                bars(layout)
                if let day = days.first, !viewModel.meals(for: day).isEmpty || !viewModel.chores(for: day).isEmpty {
                    Button { state.pinchGuard.tap { state.allDaySheetDate = day } } label: {
                        summary(day)
                            .frame(maxWidth: .infinity, minHeight: style.summaryHeight, alignment: .leading)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(summaryLabel(day))
                    .accessibilityHint("Show all-day items")
                    .accessibilityIdentifier("calendar-day-meals-chores")
                }
            }
            .padding(.vertical, CalendarAllDayStyle.padding)
        }
    }

    // MARK: Events

    private func bars(_ layout: CalendarWeekLayout) -> some View {
        GeometryReader { geometry in
            let columnWidth = geometry.size.width / CGFloat(max(1, days.count))
            ForEach(layout.bars) { bar in
                let columns = CGFloat(bar.lastColumn - bar.firstColumn + 1)
                Group {
                    if !style.isWide {
                        eventBar(bar).allowsHitTesting(false).accessibilityHidden(true)
                    } else {
                        Button {
                            state.pinchGuard.tap { viewModel.path.append(.event(bar.event)) }
                        } label: { eventBar(bar) }
                            .buttonStyle(.plain)
                            .accessibilityLabel("All day, \(bar.event.title)")
                            .accessibilityIdentifier("calendar-all-day-event-\(bar.event.id)")
                    }
                }
                .frame(width: max(1, columnWidth * columns - 2), height: style.lineHeight)
                .offset(x: columnWidth * CGFloat(bar.firstColumn) + 1, y: Double(bar.line) * style.lineHeight)
            }
            ForEach(Array(layout.hiddenCounts.enumerated()), id: \.offset) { column, count in
                if count > 0 {
                    hiddenCount(count, on: days[column])
                        .frame(width: columnWidth, height: style.lineHeight)
                        .offset(x: columnWidth * CGFloat(column), y: Double(CalendarAllDayStyle.capacity - 1) * style.lineHeight)
                }
            }
        }
        .frame(height: style.barsHeight(layout))
    }

    /// Square ends show that an event carries on past this page.
    private func eventBar(_ bar: CalendarWeekBar) -> some View {
        let color = CalendarPalette.color(bar.event.color)
        let radius: CGFloat = style.isWeek ? 4 : 8
        let leading = style.isWeek && bar.continuesBefore ? 0 : radius
        let trailing = style.isWeek && bar.continuesAfter ? 0 : radius
        let shape = UnevenRoundedRectangle(topLeadingRadius: leading, bottomLeadingRadius: leading,
                                           bottomTrailingRadius: trailing, topTrailingRadius: trailing)
        return HStack(spacing: style.isWeek ? 3 : 8) {
            Rectangle().fill(color).frame(width: style.isWeek ? 3 : 4)
            Text(bar.event.title)
                .font((style.isWide ? (style.isWeek ? Font.caption : .subheadline) : .caption2).weight(.semibold))
                .lineLimit(1)
            Spacer(minLength: 0)
        }
        .foregroundStyle(.primary)
        .frame(maxHeight: .infinity)
        .background(color.opacity(0.3))
        .clipShape(shape)
        .padding(.vertical, 1)
        .contentShape(Rectangle())
    }

    @ViewBuilder
    private func hiddenCount(_ count: Int, on day: Date) -> some View {
        if style.isWeek {
            Text("+\(count)").font(.caption2.weight(.semibold)).foregroundStyle(AppTheme.accent)
                .allowsHitTesting(false).accessibilityHidden(true)
        } else {
            Button { state.pinchGuard.tap { state.allDaySheetDate = day } } label: {
                Text("+\(count) more").font(.subheadline.weight(.semibold)).foregroundStyle(AppTheme.accent)
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("Show all-day items")
        }
    }

    // MARK: Meals and chores

    private func summaryLabel(_ day: Date) -> String {
        let meals = viewModel.meals(for: day).map(\.name).joined(separator: ", ")
        let chores = viewModel.chores(for: day).map(\.name).joined(separator: ", ")
        return [meals.isEmpty ? nil : "Meals: \(meals)", chores.isEmpty ? nil : "Chores: \(chores)"]
            .compactMap { $0 }.joined(separator: ". ")
    }

    @ViewBuilder
    private func summary(_ day: Date) -> some View {
        let meals = viewModel.meals(for: day).map(\.name)
        let chores = viewModel.chores(for: day).map(\.name)
        if style.isWide {
            VStack(alignment: .leading, spacing: 2) {
                names(meals, symbol: "fork.knife", color: AppTheme.accent)
                names(chores, symbol: "checkmark.circle", color: AppTheme.clay)
            }
        } else {
            HStack(spacing: 3) {
                count(meals.count, symbol: "fork.knife", color: AppTheme.accent)
                count(chores.count, symbol: "checkmark.circle", color: AppTheme.clay)
            }
        }
    }

    @ViewBuilder
    private func names(_ names: [String], symbol: String, color: Color) -> some View {
        if !names.isEmpty {
            HStack(spacing: 4) {
                Image(systemName: symbol).foregroundStyle(color).frame(width: 16)
                Text(names.joined(separator: " · ")).foregroundStyle(AppTheme.secondary).lineLimit(1)
            }
            .font(.caption)
        }
    }

    @ViewBuilder
    private func count(_ count: Int, symbol: String, color: Color) -> some View {
        if count > 0 {
            HStack(spacing: 1) {
                Image(systemName: symbol).imageScale(.small).foregroundStyle(color)
                Text(count.formatted()).foregroundStyle(AppTheme.secondary)
            }
            .font(.caption2)
            .lineLimit(1)
            .minimumScaleFactor(0.7)
        }
    }

    // MARK: Week taps

    /// Sits behind the week's items, so a tap anywhere but on an event opens the day's list.
    private func dayButton(_ day: Date) -> some View {
        let count = viewModel.items(for: day, untimedOnly: true).count
        return Button { state.pinchGuard.tap { state.allDaySheetDate = day } } label: {
            Color.clear.frame(maxWidth: .infinity, maxHeight: .infinity).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(count == 0)
        .accessibilityLabel("\(day.formatted(date: .complete, time: .omitted)), \(count) all-day items")
        .accessibilityHint(count == 0 ? "No all-day items" : "Show all-day items")
        .accessibilityIdentifier("calendar-all-day-count-\(viewModel.schedule.dayKey(day))")
    }
}

struct CalendarAllDaySheet: View {
    let viewModel: CalendarViewModel
    let day: Date
    let apiClient: any APIClientProtocol
    @Environment(\.dismiss) private var dismiss

    private var items: [CalendarDisplayItem] {
        viewModel.items(for: day, untimedOnly: true)
    }

    var body: some View {
        NavigationStack {
            List {
                if items.isEmpty {
                    Text("No all-day items")
                        .foregroundStyle(AppTheme.secondary)
                        .listRowBackground(AppTheme.surface)
                } else {
                    ForEach(items) { item in
                        CalendarItemRow(item: item, showsChevron: false)
                            .listRowBackground(AppTheme.surface)
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(AppTheme.background)
            .navigationTitle(day.formatted(.dateTime.weekday(.wide).day().month(.wide)))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("Done") { dismiss() }
                        .accessibilityIdentifier("calendar-all-day-done")
                }
            }
            .navigationDestination(for: CalendarRoute.self) { route in
                if case .event(let event) = route { EventDetailsView(event: event, apiClient: apiClient) }
            }
            .tint(AppTheme.accent)
        }
        .accessibilityIdentifier("calendar-all-day-sheet")
    }
}
