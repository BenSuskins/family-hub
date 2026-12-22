import SwiftUI
import FamilyHubKit

struct CalendarMonthsView: View {
    let viewModel: CalendarViewModel
    let transition: Namespace.ID
    @State private var months: [Date] = []
    @State private var visibleMonth: Date?
    @State private var scrollPhase: ScrollPhase = .idle
    @GestureState private var magnification = 1.0
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(viewModel: CalendarViewModel, transition: Namespace.ID) {
        self.viewModel = viewModel
        self.transition = transition
        _months = State(initialValue: (-12...12).map {
            viewModel.schedule.adding(.month, value: $0, to: viewModel.currentMonth)
        })
        _visibleMonth = State(initialValue: viewModel.currentMonth)
    }

    @ScaledMetric(relativeTo: .body) private var baseRowHeight = 98.0

    // Gesture state resets itself, so a cancelled pinch cannot leave scrolling off.
    private var isZooming: Bool { magnification != 1 }
    private var rowHeight: Double { baseRowHeight * viewModel.monthScale * magnification }

    var body: some View {
        VStack(spacing: 0) {
            CalendarWeekdayHeader(calendar: viewModel.schedule.calendar)
            scrollingMonths
        }
        .navigationTitle((visibleMonth ?? viewModel.currentMonth).formatted(.dateTime.month(.wide).year()))
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("calendar-months")
    }

    private var scrollingMonths: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(months, id: \.self) { month in
                        CalendarMonthGrid(viewModel: viewModel, month: month,
                                          rowHeight: max(44, rowHeight), transition: transition)
                            .id(month)
                    }
                }.scrollTargetLayout()
            }
            .scrollPosition(id: $visibleMonth, anchor: .top)
            .scrollDisabled(isZooming)
            .onScrollPhaseChange { previousPhase, phase in
                scrollPhase = phase
                if phase == .idle, previousPhase == .interacting || previousPhase == .decelerating,
                   let month = visibleMonth {
                    viewModel.showMonth(month)
                }
            }
            .task(id: viewModel.monthScale) {
                await Task.yield()
                proxy.scrollTo(viewModel.currentMonth, anchor: .top)
            }
            .onChange(of: viewModel.navigationRevision) { _, _ in
                withAnimation(reduceMotion ? nil : .snappy) { proxy.scrollTo(viewModel.currentMonth, anchor: .top) }
            }
            .onChange(of: viewModel.currentMonth) { _, month in
                guard visibleMonth != month else { return }
                if !months.contains(month) {
                    months = (-12...12).map { viewModel.schedule.adding(.month, value: $0, to: month) }
                }
                withAnimation(reduceMotion ? nil : .snappy) { proxy.scrollTo(month, anchor: .top) }
            }
            .onChange(of: visibleMonth) { _, month in
                guard let month, !isZooming,
                      scrollPhase == .interacting || scrollPhase == .decelerating else { return }
                if let first = months.first, month <= months[min(2, months.count - 1)] {
                    months.insert(contentsOf: (-12 ... -1).map { viewModel.schedule.adding(.month, value: $0, to: first) }, at: 0)
                }
                if let last = months.last, month >= months[max(0, months.count - 3)] {
                    months += (1...12).map { viewModel.schedule.adding(.month, value: $0, to: last) }
                }
            }
            .simultaneousGesture(MagnifyGesture().updating($magnification) { value, state, _ in
                state = value.magnification
            }.onEnded { value in
                viewModel.setMonthScale(viewModel.monthScale * value.magnification)
            })
        }
    }
}

struct CalendarWeekdayHeader: View {
    let calendar: Calendar

    var body: some View {
        HStack(spacing: 0) {
            ForEach(0..<7, id: \.self) { index in
                let weekday = (calendar.firstWeekday - 1 + index) % 7
                Text(calendar.veryShortStandaloneWeekdaySymbols[weekday])
                    .font(.caption.weight(.medium)).foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity)
                    .accessibilityLabel(calendar.weekdaySymbols[weekday])
            }
        }.padding(.vertical, 8)
    }
}

private struct CalendarMonthGrid: View {
    let viewModel: CalendarViewModel
    let month: Date
    let rowHeight: Double
    let transition: Namespace.ID
    @ScaledMetric(relativeTo: .title2) private var titleHeight: CGFloat = 44

    var body: some View {
        let days = viewModel.schedule.monthDays(containing: month)
        let weeks = days.count / 7
        VStack(alignment: .leading, spacing: 0) {
            Text(month.formatted(.dateTime.month(.wide)))
                .font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.accent)
                .padding(.horizontal, 16).frame(height: titleHeight)
                .accessibilityAddTraits(.isHeader)
            ForEach(0..<weeks, id: \.self) { week in
                CalendarMonthWeek(viewModel: viewModel, days: Array(days[(week * 7)..<(week * 7 + 7)]),
                                  height: rowHeight, transition: transition)
            }
        }
        .frame(height: titleHeight + CGFloat(weeks) * CGFloat(rowHeight), alignment: .top)
    }
}

/// One week of the month grid. Multi-day events run across the days as single bars.
private struct CalendarMonthWeek: View {
    let viewModel: CalendarViewModel
    let days: [Date?]
    let height: Double
    let transition: Namespace.ID
    @ScaledMetric(relativeTo: .body) private var dayNumberSize: CGFloat = 30
    @ScaledMetric(relativeTo: .caption2) private var lineHeight: CGFloat = 18

    private var headerHeight: CGFloat { dayNumberSize + 4 }
    private var capacity: Int { max(1, Int((height - Double(headerHeight)) / Double(lineHeight))) }

    var body: some View {
        let schedule = viewModel.schedule
        let items = days.map { day in
            day.map { viewModel.items(for: $0).filter { !isMultiDay($0) } } ?? []
        }
        var seen: Set<String> = []
        let multiDayEvents = days.compactMap { $0 }.flatMap { viewModel.events(for: $0) }
            .filter { schedule.isMultiDay($0) && seen.insert($0.id).inserted }
        let layout = schedule.weekLayout(days: days, multiDayEvents: multiDayEvents,
                                         itemCounts: items.map(\.count), capacity: capacity)
        HStack(spacing: 0) {
            ForEach(Array(days.enumerated()), id: \.offset) { column, date in
                if let date {
                    dayButton(date, items: items[column], lines: layout.itemLines[column], hidden: layout.hiddenCounts[column],
                              multiDayCount: multiDayEvents.filter { schedule.contains($0, on: date) }.count)
                } else {
                    Color.clear.frame(maxWidth: .infinity)
                }
            }
        }
        .frame(height: height)
        .overlay(alignment: .topLeading) { bars(layout.bars) }
        .clipped()
    }

    private func isMultiDay(_ item: CalendarDisplayItem) -> Bool {
        if case .event(let event) = item.content { return viewModel.schedule.isMultiDay(event) }
        return false
    }

    private func lineOffset(_ line: Int) -> CGFloat { headerHeight + CGFloat(line) * lineHeight }

    private func dayButton(_ date: Date, items: [CalendarDisplayItem], lines: [Int], hidden: Int, multiDayCount: Int) -> some View {
        let calendar = viewModel.schedule.calendar
        let isToday = calendar.isDate(date, inSameDayAs: viewModel.today)
        let count = items.count + multiDayCount
        return Button {
            viewModel.openDay(date)
        } label: {
            ZStack(alignment: .topLeading) {
                Text(date.formatted(.dateTime.day()))
                    .font(.body.weight(isToday ? .semibold : .regular))
                    .foregroundStyle(isToday ? AppTheme.onAccent
                                     : calendar.isDateInWeekend(date) ? AppTheme.secondary : AppTheme.ink)
                    .frame(width: dayNumberSize, height: dayNumberSize)
                    .background(isToday ? AppTheme.accent : .clear, in: Circle())
                    .frame(maxWidth: .infinity)
                    .padding(.top, 2)
                ForEach(Array(zip(items, lines)), id: \.0.id) { item, line in
                    CalendarMonthItem(item: item)
                        .frame(height: lineHeight - 2)
                        .offset(y: lineOffset(line))
                }
                if hidden > 0 {
                    Text("+\(hidden)").font(.caption2).foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity).frame(height: lineHeight - 2)
                        .offset(y: lineOffset(capacity - 1))
                }
            }
            .padding(.horizontal, 2)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .contentShape(Rectangle())
            .overlay(alignment: .top) {
                Rectangle().fill(AppTheme.border).frame(height: 0.5)
            }
        }
        .buttonStyle(.plain)
        .matchedTransitionSource(id: date, in: transition)
        .accessibilityLabel(date.formatted(date: .complete, time: .omitted))
        .accessibilityValue("\(count) items" + (isToday ? ", Today" : ""))
        .accessibilityHint("Open day timeline")
        .accessibilityIdentifier("calendar-date-\(viewModel.schedule.dayKey(date))")
    }

    private func bars(_ bars: [CalendarWeekBar]) -> some View {
        GeometryReader { geometry in
            let columnWidth = geometry.size.width / 7
            ForEach(bars) { bar in
                let leading: CGFloat = bar.continuesBefore ? 0 : 2
                let trailing: CGFloat = bar.continuesAfter ? 0 : 2
                let width = columnWidth * CGFloat(bar.lastColumn - bar.firstColumn + 1) - leading - trailing
                Text(bar.event.title).font(.caption2.weight(.semibold)).lineLimit(1)
                    .padding(.horizontal, 4)
                    .frame(width: max(1, width), height: lineHeight - 2, alignment: .leading)
                    .background(CalendarPalette.color(bar.event.color).opacity(0.25), in: UnevenRoundedRectangle(
                        topLeadingRadius: bar.continuesBefore ? 0 : 4, bottomLeadingRadius: bar.continuesBefore ? 0 : 4,
                        bottomTrailingRadius: bar.continuesAfter ? 0 : 4, topTrailingRadius: bar.continuesAfter ? 0 : 4))
                    .offset(x: columnWidth * CGFloat(bar.firstColumn) + leading, y: lineOffset(bar.line))
            }
        }
        .allowsHitTesting(false)
        .accessibilityHidden(true)
    }
}

/// Events are filled. Meals and chores stay quieter, with only a coloured symbol.
private struct CalendarMonthItem: View {
    let item: CalendarDisplayItem

    var body: some View {
        HStack(spacing: 2) {
            if let symbol = item.symbol {
                Image(systemName: symbol).font(.system(size: 8)).foregroundStyle(item.color)
                title.foregroundStyle(AppTheme.secondary)
            } else {
                title.fontWeight(.medium).foregroundStyle(.primary)
            }
        }
        .padding(.horizontal, item.symbol == nil ? 4 : 1)
        .frame(maxHeight: .infinity)
        .background {
            if item.symbol == nil {
                RoundedRectangle(cornerRadius: 4).fill(item.color.opacity(0.2))
            }
        }
    }

    /// Clips long titles at the edge, which shows more letters than an ellipsis in a narrow column.
    private var title: some View {
        Text(item.title).font(.caption2).lineLimit(1).fixedSize()
            .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)
            .clipped()
    }
}

struct CalendarYearView: View {
    let viewModel: CalendarViewModel
    let transition: Namespace.ID
    @State private var years: [Int] = []
    @State private var visibleYear: Int?
    @State private var scrollPhase: ScrollPhase = .idle
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(viewModel: CalendarViewModel, transition: Namespace.ID) {
        self.viewModel = viewModel
        self.transition = transition
        let year = viewModel.schedule.calendar.component(.year, from: viewModel.selectedDate)
        _years = State(initialValue: Array((year - 3)...(year + 3)))
        _visibleYear = State(initialValue: year)
    }

    private var currentYear: Int { viewModel.schedule.calendar.component(.year, from: viewModel.selectedDate) }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 24) {
                    ForEach(years, id: \.self) { year in
                        VStack(alignment: .leading, spacing: 20) {
                            Text(String(year)).font(.system(.largeTitle, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.accent).accessibilityAddTraits(.isHeader)
                            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 16), count: dynamicTypeSize.isAccessibilitySize ? 1 : 3), spacing: 24) {
                                ForEach(1...12, id: \.self) { month in
                                    if let date = viewModel.schedule.calendar.date(from: DateComponents(year: year, month: month, day: 1)) {
                                        CalendarMiniMonth(viewModel: viewModel, month: date, transition: transition)
                                    }
                                }
                            }
                        }.id(year)
                    }
                }.padding().scrollTargetLayout()
            }
            .scrollPosition(id: $visibleYear, anchor: .top)
            .onScrollPhaseChange { previousPhase, phase in
                scrollPhase = phase
                if phase == .idle, previousPhase == .interacting || previousPhase == .decelerating,
                   let year = visibleYear, year != currentYear,
                   let date = viewModel.schedule.calendar.date(from: DateComponents(year: year, month: 1, day: 1)) {
                    viewModel.selectDate(date)
                }
            }
            .task {
                await Task.yield()
                proxy.scrollTo(currentYear, anchor: .top)
            }
            .onChange(of: viewModel.navigationRevision) { _, _ in
                withAnimation(reduceMotion ? nil : .snappy) { proxy.scrollTo(currentYear, anchor: .top) }
            }
            .onChange(of: currentYear) { _, year in
                guard visibleYear != year else { return }
                if !years.contains(year) { years = Array((year - 3)...(year + 3)) }
                proxy.scrollTo(year, anchor: .top)
            }
            .onChange(of: visibleYear) { _, year in
                guard let year, scrollPhase == .interacting || scrollPhase == .decelerating else { return }
                if year == years.first { years.insert(contentsOf: (year - 3)..<year, at: 0) }
                if year == years.last { years += Array((year + 1)...(year + 3)) }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("calendar-years")
    }
}

private struct CalendarMiniMonth: View {
    let viewModel: CalendarViewModel
    let month: Date
    let transition: Namespace.ID
    @ScaledMetric(relativeTo: .caption2) private var height: CGFloat = 132
    @ScaledMetric(relativeTo: .caption2) private var rowHeight: CGFloat = 17

    var body: some View {
        let calendar = viewModel.schedule.calendar
        let days = viewModel.schedule.monthDays(containing: month)
        let isCurrentMonth = calendar.isDate(month, equalTo: viewModel.today, toGranularity: .month)
        let todayNumber = isCurrentMonth ? calendar.component(.day, from: viewModel.today) : nil
        let offset = days.firstIndex { $0 != nil } ?? 0
        Button { viewModel.openMonth(month) } label: {
            VStack(alignment: .leading, spacing: 8) {
                Text(month.formatted(.dateTime.month(.wide))).font(.subheadline.bold())
                    .foregroundStyle(isCurrentMonth ? AppTheme.accent : AppTheme.ink)
                    .lineLimit(1).minimumScaleFactor(0.8)
                VStack(spacing: 0) {
                    ForEach(0..<(days.count / 7), id: \.self) { week in
                        HStack(spacing: 0) {
                            ForEach(0..<7, id: \.self) { column in
                                let index = week * 7 + column
                                dayNumber(days[index] == nil ? nil : index - offset + 1, today: todayNumber)
                            }
                        }
                    }
                }
            }.frame(height: height, alignment: .top).contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .matchedTransitionSource(id: month, in: transition)
        .accessibilityLabel(month.formatted(.dateTime.month(.wide).year()))
        .accessibilityHint("Open month")
    }

    private func dayNumber(_ number: Int?, today: Int?) -> some View {
        let isToday = number != nil && number == today
        return Text(number.map { $0.formatted() } ?? " ").font(.caption2.weight(isToday ? .bold : .regular))
            .lineLimit(1).minimumScaleFactor(0.7)
            .foregroundStyle(isToday ? AppTheme.onAccent : AppTheme.ink)
            .frame(maxWidth: .infinity).frame(height: rowHeight)
            .background { if isToday { Circle().fill(AppTheme.accent) } }
    }
}
