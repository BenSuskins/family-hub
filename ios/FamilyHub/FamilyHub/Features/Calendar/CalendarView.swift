import SwiftUI
import FamilyHubKit

struct CalendarView: View {
    @State private var viewModel: CalendarViewModel
    @State private var wasInBackground = false
    private let apiClient: any APIClientProtocol
    @Namespace private var monthTransition
    @Namespace private var dayTransition
    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.calendar) private var calendar
    @Environment(\.timeZone) private var timeZone

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
        _viewModel = State(wrappedValue: CalendarViewModel(
            apiClient: apiClient,
            now: CalendarDemoData.isEnabled ? { CalendarDemoData.now } : Date.init,
            preferences: CalendarDemoData.isEnabled ? nil : .standard
        ))
    }

    var body: some View {
        @Bindable var viewModel = viewModel
        NavigationStack(path: $viewModel.path) {
            CalendarScreen(viewModel: viewModel) {
                CalendarYearView(viewModel: viewModel, transition: monthTransition)
            }
            .navigationTitle("Calendar")
            .navigationDestination(for: CalendarRoute.self) { route in
                switch route {
                case .month:
                    CalendarMonthScreen(viewModel: viewModel, monthTransition: monthTransition, dayTransition: dayTransition)
                case .timeline:
                    CalendarTimelineScreen(viewModel: viewModel, apiClient: apiClient, transition: dayTransition)
                case .event(let event):
                    EventDetailsView(event: event, apiClient: apiClient)
                }
            }
        }
        .sensoryFeedback(.selection, trigger: viewModel.navigationRevision)
        .onChange(of: scenePhase) { _, phase in
            if phase == .background { wasInBackground = true }
            guard phase == .active, wasInBackground else { return }
            wasInBackground = false
            Task { await viewModel.load(forceRefresh: true, showsProgress: false) }
        }
        .onChange(of: calendar) { _, _ in updateCalendar() }
        .onChange(of: timeZone) { _, _ in updateCalendar() }
        .task(id: viewModel.requestKey) { await viewModel.load() }
        .onDisappear { viewModel.cancelLoads() }
    }

    private func updateCalendar() {
        var calendar = calendar
        calendar.timeZone = timeZone
        viewModel.updateCalendar(calendar)
    }
}

private struct CalendarMonthScreen: View {
    let viewModel: CalendarViewModel
    let monthTransition: Namespace.ID
    let dayTransition: Namespace.ID
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOverEnabled
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        CalendarScreen(viewModel: viewModel) {
            if dynamicTypeSize.isAccessibilitySize || voiceOverEnabled {
                ScrollView {
                    VStack(alignment: .leading, spacing: 20) {
                        CalendarDatePicker(viewModel: viewModel)
                        CalendarAgendaView(viewModel: viewModel, day: viewModel.selectedDate)
                        Button("Open day") { viewModel.openDay(viewModel.selectedDate) }
                    }.padding()
                }
                .refreshable { await viewModel.load(forceRefresh: true) }
                .navigationTitle(viewModel.selectedDate.formatted(.dateTime.month(.wide).year()))
            } else {
                CalendarMonthsView(viewModel: viewModel, transition: dayTransition)
            }
        }
        .navigationTransition(.zoom(sourceID: viewModel.currentMonth, in: monthTransition))
    }
}

private struct CalendarTimelineScreen: View {
    let viewModel: CalendarViewModel
    let apiClient: any APIClientProtocol
    let transition: Namespace.ID
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.accessibilityVoiceOverEnabled) private var voiceOverEnabled
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var title: String {
        viewModel.timelineShowsWeek
            ? viewModel.selectedDate.formatted(.dateTime.month(.wide).year())
            : viewModel.selectedDate.formatted(.dateTime.month(.wide).day())
    }

    /// The timeline counts its pages from a fixed day, so it starts again when the mode or calendar changes.
    private var identity: String {
        let calendar = viewModel.schedule.calendar
        return "\(viewModel.timelineShowsWeek)-\(calendar.timeZone.identifier)-\(calendar.firstWeekday)"
    }

    var body: some View {
        CalendarScreen(viewModel: viewModel) {
            Group {
                if dynamicTypeSize.isAccessibilitySize || voiceOverEnabled {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 20) {
                            CalendarDatePicker(viewModel: viewModel)
                            ForEach(viewModel.timelineDays, id: \.self) { day in
                                CalendarAgendaView(viewModel: viewModel, day: day)
                            }
                        }.padding()
                    }.refreshable { await viewModel.load(forceRefresh: true) }
                } else {
                    CalendarTimelineView(viewModel: viewModel, apiClient: apiClient)
                }
            }
            .id(identity)
            .transition(.opacity)
        }
        .animation(reduceMotion ? nil : .easeOut(duration: 0.18), value: viewModel.timelineShowsWeek)
        .navigationTitle(title)
        .navigationTransition(.zoom(sourceID: viewModel.selectedDate, in: transition))
    }
}

/// The status banner, background and toolbar shared by every calendar screen.
private struct CalendarScreen<Content: View>: View {
    let viewModel: CalendarViewModel
    @ViewBuilder let content: Content

    var body: some View {
        VStack(spacing: 0) {
            status
            content
        }
        .background(AppTheme.background)
        .overlay(alignment: .top) {
            if viewModel.isLoading {
                ProgressView().controlSize(.small).padding(4)
                    .accessibilityLabel("Loading calendar")
            }
        }
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItemGroup(placement: .topBarTrailing) {
                Button("Today") { viewModel.goToToday() }
                    .accessibilityIdentifier("calendar-today")
                viewMenu
            }
        }
    }

    private var viewMenu: some View {
        Menu {
            ForEach(CalendarViewMode.allCases, id: \.self) { mode in
                Button { viewModel.setView(mode) } label: {
                    Label(mode.rawValue, systemImage: viewModel.viewMode == mode ? "checkmark" : icon(for: mode))
                }.accessibilityIdentifier("calendar-mode-\(mode.rawValue)")
            }
            Divider()
            Button("Refresh", systemImage: "arrow.clockwise") {
                Task { await viewModel.load(forceRefresh: true) }
            }.accessibilityIdentifier("calendar-refresh")
        } label: {
            Image(systemName: icon(for: viewModel.viewMode))
        }
        .accessibilityLabel("Calendar view")
        .accessibilityValue(viewModel.viewMode.rawValue)
        .accessibilityIdentifier("calendar-view-menu")
    }

    private func icon(for mode: CalendarViewMode) -> String {
        switch mode {
        case .year: "square.grid.3x3"
        case .month: "calendar"
        case .day: "calendar.day.timeline.left"
        case .week: "rectangle.split.3x1"
        }
    }

    @ViewBuilder
    private var status: some View {
        if let error = viewModel.loadError {
            HStack {
                Text(error.localizedDescription).font(.caption)
                Spacer()
                Button("Retry") { Task { await viewModel.load(forceRefresh: true) } }
            }
            .padding(12).background(AppTheme.surface)
            .accessibilityIdentifier("calendar-error")
        } else if let metadata = viewModel.currentMonthSnapshotMetadata, !metadata.isFresh {
            HStack {
                Text("Saved calendar · Last updated \(metadata.savedAt.formatted(date: .abbreviated, time: .shortened))")
                    .font(.caption)
                Spacer()
                Button("Retry") { Task { await viewModel.load(forceRefresh: true) } }
            }
            .padding(12).background(AppTheme.surface)
        }
    }
}

private struct CalendarDatePicker: View {
    let viewModel: CalendarViewModel

    private var dateSelection: Binding<Date> {
        Binding(get: { viewModel.selectedDate }, set: { viewModel.selectDate($0) })
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Date").font(.headline).accessibilityHidden(true)
            DatePicker("Date", selection: dateSelection, displayedComponents: .date)
                .labelsHidden()
                .frame(maxWidth: .infinity, alignment: .leading)
                .accessibilityIdentifier("calendar-date-picker")
        }
    }
}
