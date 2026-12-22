import SwiftUI
import FamilyHubKit

/// The day and week timelines. The hour axis stays put while the days page past it.
struct CalendarTimelineView: View {
    let viewModel: CalendarViewModel
    let apiClient: any APIClientProtocol
    @State private var state: CalendarTimelineState
    @State private var anchor: Date
    @State private var verticalPosition: ScrollPosition
    @State private var pinchStart: (offset: Double, height: Double)?
    @State private var pinchedHourHeight: Double?
    @GestureState private var isPinching = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    private let isWeek: Bool
    private let axisWidth: CGFloat = 48

    init(viewModel: CalendarViewModel, apiClient: any APIClientProtocol) {
        self.viewModel = viewModel
        self.apiClient = apiClient
        isWeek = viewModel.timelineShowsWeek
        _state = State(initialValue: CalendarTimelineState())
        _anchor = State(initialValue: viewModel.timelineDays[0])
        _verticalPosition = State(initialValue: ScrollPosition(y: Self.initialOffset(viewModel)))
    }

    private var hourHeight: Double { pinchedHourHeight ?? viewModel.hourHeight }
    private var contentHeight: Double { hourHeight * 24 + 44 }
    private var daysPerPage: Int { isWeek ? 7 : 1 }
    private var pages: ClosedRange<Int> { isWeek ? -104...104 : -180...180 }
    private var currentPage: Int { page(containing: viewModel.timelineDays[0]) }

    private func page(containing day: Date) -> Int {
        (viewModel.schedule.calendar.dateComponents([.day], from: anchor, to: day).day ?? 0) / daysPerPage
    }

    private func days(on page: Int) -> [Date] {
        (0..<daysPerPage).map { viewModel.schedule.adding(.day, value: page * daysPerPage + $0, to: anchor) }
    }

    private func select(page: Int) {
        viewModel.selectDate(viewModel.schedule.adding(.day, value: (page - currentPage) * daysPerPage, to: viewModel.selectedDate))
    }

    var body: some View {
        GeometryReader { geometry in
            let pageWidth = max(1, geometry.size.width - axisWidth)
            VStack(spacing: 0) {
                if isWeek {
                    HStack(spacing: 0) {
                        Color.clear.frame(width: axisWidth, height: 1)
                        CalendarPagedHeader(state: state, width: pageWidth) { dayStrip(days(on: $0)) }
                    }
                } else {
                    weekStrip
                }
                allDaySection(width: pageWidth)
                Divider()
                timeline
            }
        }
        .onChange(of: viewModel.selectedDate) { _, _ in
            // Pages cover a fixed range either side of the anchor, so move it before they run out.
            if abs(currentPage) > pages.upperBound - 5 {
                anchor = viewModel.timelineDays[0]
                state.progress = 0
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("calendar-timeline")
        .sheet(isPresented: Binding(
            get: { state.allDaySheetDate != nil },
            set: { if !$0 { state.allDaySheetDate = nil } }
        )) {
            if let day = state.allDaySheetDate {
                AllDayItemsSheet(viewModel: viewModel, day: day, apiClient: apiClient)
                    .presentationDetents([.medium, .large])
                    .presentationDragIndicator(.visible)
            }
        }
    }

    // MARK: Dates

    /// Day view's week of dates. Swiping it moves a week and keeps the weekday.
    private var weekStrip: some View {
        let schedule = viewModel.schedule
        let start = schedule.weekStart(containing: anchor)
        let days = schedule.calendar.dateComponents([.day], from: start, to: viewModel.currentWeekStart).day ?? 0
        let selection = days / 7
        return CalendarPager(pages: -104...104, selection: selection, selectsWhileScrolling: false, onSelect: { week in
            viewModel.selectDate(schedule.adding(.day, value: (week - selection) * 7, to: viewModel.selectedDate))
        }, page: { week in
            dayStrip((0..<7).map { schedule.adding(.day, value: week * 7 + $0, to: start) })
        })
        .id(anchor)
        .frame(height: 62)
    }

    private func dayStrip(_ days: [Date]) -> some View {
        HStack(spacing: 0) {
            ForEach(days, id: \.self) { dateButton($0).frame(maxWidth: .infinity) }
        }.frame(height: 62)
    }

    private func dateButton(_ date: Date) -> some View {
        let calendar = viewModel.schedule.calendar
        let isSelected = !isWeek && date == viewModel.selectedDate
        let isToday = calendar.isDate(date, inSameDayAs: viewModel.today)
        let isFilled = isSelected || isWeek && isToday
        return Button {
            if isWeek { viewModel.openDay(date) } else { viewModel.selectDate(date) }
        } label: {
            VStack(spacing: 3) {
                Text(date.formatted(.dateTime.weekday(.narrow))).font(.caption2).foregroundStyle(.secondary)
                Text(date.formatted(.dateTime.day())).font(.title3.weight(isToday ? .semibold : .regular))
                    .frame(width: 34, height: 34)
                    .foregroundStyle(isFilled ? (isToday ? AppTheme.onAccent : AppTheme.background)
                                     : isToday ? AppTheme.accent
                                     : calendar.isDateInWeekend(date) ? AppTheme.secondary : AppTheme.ink)
                    .background(isFilled ? (isToday ? AppTheme.accent : AppTheme.ink) : .clear, in: Circle())
            }
            .frame(maxWidth: .infinity, minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(date.formatted(date: .complete, time: .omitted))
        .accessibilityHint(isWeek ? "Open day" : "")
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    // MARK: All day

    private var showsCompactAllDay: Bool { isWeek && horizontalSizeClass == .compact }

    private var allDayHeight: Double {
        if showsCompactAllDay { return 44 }
        let count = viewModel.timelineDays.map { viewModel.items(for: $0, untimedOnly: true).count }.max() ?? 0
        return count == 0 ? 0 : min(150, Double(count) * 48 + 8)
    }

    private func allDaySection(width: CGFloat) -> some View {
        HStack(alignment: .top, spacing: 0) {
            Text("All day")
                .font(.caption2)
                .foregroundStyle(AppTheme.secondary)
                .frame(width: axisWidth, height: 44)
            CalendarPagedHeader(state: state, width: width) { page in
                if showsCompactAllDay {
                    HStack(spacing: 1) {
                        ForEach(days(on: page), id: \.self) { day in
                            CompactAllDayButton(day: day, items: viewModel.items(for: day, untimedOnly: true),
                                                dayKey: viewModel.schedule.dayKey(day)) {
                                state.allDaySheetDate = day
                            }
                        }
                    }
                } else {
                    ExpandedAllDayItems(viewModel: viewModel, days: days(on: page))
                        .frame(height: allDayHeight)
                }
            }
        }
        .frame(height: allDayHeight, alignment: .top)
        .clipped()
        .background(AppTheme.sage.opacity(0.55))
        .animation(reduceMotion ? nil : .snappy, value: allDayHeight)
    }

    // MARK: Hours

    private var timeline: some View {
        ScrollView {
            HStack(alignment: .top, spacing: 0) {
                CalendarHourAxis(viewModel: viewModel, hourHeight: hourHeight)
                    .frame(width: axisWidth, height: contentHeight, alignment: .topLeading)
                CalendarPager(pages: pages, selection: currentPage, onScroll: { state.progress = $0 },
                              onSelect: { select(page: $0) }, page: { page in
                    CalendarTimelinePage(viewModel: viewModel, days: days(on: page), hourHeight: hourHeight)
                })
                .id(anchor)
                .frame(height: contentHeight)
            }
            .background(alignment: .topLeading) { hourLines }
        }
        .scrollPosition($verticalPosition)
        .scrollDisabled(isPinching)
        .onScrollGeometryChange(for: Double.self) { Double($0.contentOffset.y + $0.contentInsets.top) } action: { _, offset in
            state.verticalOffset = offset
        }
        .onChange(of: viewModel.navigationRevision) { _, _ in
            withAnimation(reduceMotion ? nil : .snappy) {
                verticalPosition.scrollTo(y: Self.initialOffset(viewModel))
            }
        }
        .simultaneousGesture(
            MagnifyGesture()
                .updating($isPinching) { _, isPinching, _ in isPinching = true }
                .onChanged { pinch($0) }
                .onEnded { _ in finishPinch() }
        )
        // A cancelled pinch never calls onEnded.
        .onChange(of: isPinching) { _, isPinching in if !isPinching { finishPinch() } }
    }

    /// Resizes the hours around the fingers instead of the top of the day.
    private func pinch(_ value: MagnifyGesture.Value) {
        let start = pinchStart ?? (state.verticalOffset, viewModel.hourHeight)
        pinchStart = start
        let height = min(120, max(44, start.height * Double(value.magnification)))
        pinchedHourHeight = height
        let focus = Double(value.startLocation.y)
        verticalPosition.scrollTo(y: max(0, (start.offset + focus) * height / start.height - focus))
    }

    private func finishPinch() {
        if let pinchedHourHeight { viewModel.setHourHeight(pinchedHourHeight) }
        pinchedHourHeight = nil
        pinchStart = nil
    }

    /// An hour before now for today, or the start of the morning.
    private static func initialOffset(_ viewModel: CalendarViewModel) -> Double {
        let calendar = viewModel.schedule.calendar
        let showsToday = viewModel.timelineDays.contains { calendar.isDate($0, inSameDayAs: viewModel.today) }
        let hour = showsToday ? max(0, calendar.component(.hour, from: viewModel.today) - 1) : 8
        return Double(hour) * viewModel.hourHeight
    }

    private var hourLines: some View {
        ZStack(alignment: .topLeading) {
            ForEach(0...24, id: \.self) { hour in
                Rectangle().fill(AppTheme.border).frame(height: 0.5)
                    .offset(y: Double(hour) * hourHeight + 8)
            }
        }
        .padding(.leading, axisWidth)
        .accessibilityHidden(true)
    }
}

/// Hour labels, with the current time in place of any label it would cover.
private struct CalendarHourAxis: View {
    let viewModel: CalendarViewModel
    let hourHeight: Double

    var body: some View {
        TimelineView(.everyMinute) { _ in
            let now = viewModel.today
            let calendar = viewModel.schedule.calendar
            let showsNow = viewModel.timelineDays.contains { calendar.isDate($0, inSameDayAs: now) }
            let nowOffset = viewModel.schedule.minuteOfDay(now) / 60 * hourHeight
            ZStack(alignment: .topLeading) {
                ForEach(0...24, id: \.self) { hour in
                    let offset = Double(hour) * hourHeight
                    Text(label(hour % 24)).font(.caption2).foregroundStyle(.secondary)
                        .lineLimit(1).minimumScaleFactor(0.7)
                        .frame(maxWidth: .infinity, alignment: .trailing).frame(height: 16)
                        .padding(.trailing, 5)
                        .offset(y: offset)
                        .opacity(showsNow && abs(offset - nowOffset) < 14 ? 0 : 1)
                        .accessibilityHidden(true)
                }
                if showsNow {
                    Text(now.formatted(date: .omitted, time: .shortened))
                        .font(.caption2.weight(.semibold)).monospacedDigit()
                        .lineLimit(1).minimumScaleFactor(0.7)
                        .foregroundStyle(.white)
                        .padding(.horizontal, 4).frame(height: 16)
                        .background(.red, in: Capsule())
                        .frame(maxWidth: .infinity, alignment: .trailing)
                        .padding(.trailing, 1)
                        .offset(y: nowOffset)
                        .accessibilityLabel("Current time, \(now.formatted(date: .omitted, time: .shortened))")
                }
            }
        }
    }

    private func label(_ hour: Int) -> String {
        let date = viewModel.schedule.calendar.date(from: DateComponents(year: 2026, month: 1, day: 1, hour: hour))
        return (date ?? viewModel.today).formatted(date: .omitted, time: .shortened)
    }
}

/// The timed events for one page of days.
private struct CalendarTimelinePage: View {
    let viewModel: CalendarViewModel
    let days: [Date]
    let hourHeight: Double

    var body: some View {
        HStack(alignment: .top, spacing: 0) {
            ForEach(days, id: \.self) { day in
                dayColumn(day)
                    .overlay(alignment: .leading) { Rectangle().fill(AppTheme.border.opacity(0.65)).frame(width: 0.5) }
                    .overlay(alignment: .topLeading) { currentTime(on: day) }
            }
        }
        .frame(height: hourHeight * 24 + 44, alignment: .top)
    }

    private func dayColumn(_ day: Date) -> some View {
        GeometryReader { geometry in
            let placements = viewModel.schedule.placements(for: viewModel.events(for: day), on: day, minimumMinutes: 44 / hourHeight * 60)
            ZStack(alignment: .topLeading) {
                if placements.isEmpty, days.count == 1 {
                    Text(viewModel.hasLoaded(day) ? "No timed events" : (viewModel.itemsUnavailable(for: day) ? "Items unavailable" : "Loading items…"))
                        .font(.subheadline).foregroundStyle(.secondary)
                        .padding(.leading, 16).offset(y: hourHeight * 8 + 18)
                }
                ForEach(placements) { placement in
                    let width = geometry.size.width / CGFloat(placement.columnCount)
                    NavigationLink(value: CalendarRoute.event(placement.event)) {
                        eventBlock(placement.event)
                            .frame(width: max(1, width - 3), height: max(44, (placement.endMinute - placement.startMinute) / 60 * hourHeight - 2), alignment: .topLeading)
                            .clipped()
                    }
                    .buttonStyle(.plain)
                    .offset(x: CGFloat(placement.column) * width + 1, y: placement.startMinute / 60 * hourHeight + 8)
                    .accessibilityLabel("\(placement.event.title), \(placement.event.startTime.formatted(date: .abbreviated, time: .shortened))")
                    .accessibilityIdentifier("calendar-event-\(placement.event.id)")
                }
            }
        }
    }

    private func eventBlock(_ event: CalendarEvent) -> some View {
        let color = CalendarPalette.color(event.color)
        let isNarrow = days.count > 2
        return HStack(alignment: .top, spacing: isNarrow ? 2 : 6) {
            Capsule().fill(color).frame(width: 3).padding(.vertical, 2).padding(.leading, 2)
            VStack(alignment: .leading, spacing: 2) {
                Text(event.title).font((isNarrow ? Font.caption2 : .caption).weight(.semibold))
                    .lineLimit(isNarrow ? nil : 2)
                    .multilineTextAlignment(.leading)
                if !isNarrow {
                    Text(event.startTime.formatted(date: .omitted, time: .shortened)).font(.caption2)
                    if !event.location.isEmpty { Text(event.location).font(.caption2) }
                }
            }.padding(.vertical, 3)
            Spacer(minLength: 0)
        }
        .foregroundStyle(.primary)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(color.opacity(0.18), in: RoundedRectangle(cornerRadius: 5))
        .contentShape(Rectangle())
    }

    @ViewBuilder
    private func currentTime(on day: Date) -> some View {
        if viewModel.schedule.calendar.isDate(day, inSameDayAs: viewModel.today) {
            TimelineView(.everyMinute) { _ in
                HStack(spacing: 0) {
                    Circle().fill(.red).frame(width: 6, height: 6)
                    Rectangle().fill(.red).frame(height: 1)
                }
                .offset(y: viewModel.schedule.minuteOfDay(viewModel.today) / 60 * hourHeight + 5)
            }
            .allowsHitTesting(false)
            .accessibilityHidden(true)
        }
    }
}

private struct ExpandedAllDayItems: View {
    let viewModel: CalendarViewModel
    let days: [Date]

    var body: some View {
        ScrollView(.vertical) {
            HStack(alignment: .top, spacing: 1) {
                ForEach(days, id: \.self) { day in
                    VStack(alignment: .leading, spacing: 4) {
                        ForEach(viewModel.items(for: day, untimedOnly: true)) { item in
                            if case .event(let event) = item.content {
                                NavigationLink(value: CalendarRoute.event(event)) { label(item) }.buttonStyle(.plain)
                            } else { label(item) }
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .topLeading)
                }
            }.padding(.vertical, 4).padding(.trailing, 4)
        }
        .scrollBounceBehavior(.basedOnSize)
    }

    private func label(_ item: CalendarDisplayItem) -> some View {
        HStack(spacing: 4) {
            if let symbol = item.symbol {
                Image(systemName: symbol).foregroundStyle(item.color).accessibilityHidden(true)
            }
            Text(item.title).lineLimit(2)
        }
        .font(.caption.weight(.medium))
        .padding(.horizontal, 8)
        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
        .foregroundStyle(.primary)
        .background(item.color.opacity(item.symbol == nil ? 0.18 : 0.08), in: RoundedRectangle(cornerRadius: 8))
        .contentShape(Rectangle())
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(item.kind), \(item.title)")
    }
}

private struct CompactAllDayButton: View {
    let day: Date
    let items: [CalendarDisplayItem]
    let dayKey: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 1) {
                if let first = items.first {
                    Text(first.title)
                        .font(.caption2.weight(.medium))
                        .lineLimit(1)
                        .truncationMode(.tail)
                    if items.count > 1 {
                        Text("+\(items.count - 1)")
                            .font(.caption2.weight(.semibold))
                            .foregroundStyle(AppTheme.accent)
                    }
                }
            }
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .padding(.horizontal, 2)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(items.isEmpty)
        .accessibilityLabel("\(day.formatted(date: .complete, time: .omitted)), \(items.count) all-day items")
        .accessibilityHint(items.isEmpty ? "No all-day items" : "Show all-day items")
        .accessibilityIdentifier("calendar-all-day-count-\(dayKey)")
    }
}

private struct AllDayItemsSheet: View {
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
                        CalendarItemRow(item: item)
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
