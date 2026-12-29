import SwiftUI
import FamilyHubKit

struct HomeView: View {
    @State private var viewModel: HomeViewModel
    @State private var mealsViewModel: MealsViewModel
    @State private var recipesViewModel: RecipesViewModel
    @State private var commuteViewModel: CommuteViewModel
    @State private var commuteRefreshID = 0
    @State private var avatarRefreshID = UUID()
    @State private var isVisible = false
    @Environment(\.scenePhase) private var scenePhase
    @State private var activeSheet: ActiveSheet?

    private enum ActiveSheet: Identifiable {
        case profile, meal(EditingMeal)
        var id: String {
            switch self {
            case .profile: return "profile"
            case .meal(let meal): return meal.id
            }
        }
    }
    @State private var selectedRecipe: Recipe?
    @Bindable var navigation: AppNavigation
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    private let apiClient: any APIClientProtocol

    private let goals: GoalsViewModel
    private let upkeep: UpkeepViewModel

    init(apiClient: any APIClientProtocol, navigation: AppNavigation, goals: GoalsViewModel, upkeep: UpkeepViewModel) {
        self.goals = goals
        self.upkeep = upkeep
        self.apiClient = apiClient
        self.navigation = navigation
        _viewModel = State(wrappedValue: HomeViewModel(apiClient: apiClient))
        _mealsViewModel = State(wrappedValue: MealsViewModel(apiClient: apiClient))
        _recipesViewModel = State(wrappedValue: RecipesViewModel(apiClient: apiClient))
        _commuteViewModel = State(wrappedValue: CommuteViewModel(apiClient: apiClient))
    }

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                ScrollView {
                    VStack(alignment: .leading, spacing: 0) {
                        if viewModel.dashboard?.unavailable.isEmpty == false || !viewModel.refreshErrors.isEmpty || viewModel.snapshotMetadata?.isFresh == false {
                            refreshNotice(refreshNoticeTitle) { await viewModel.load(forceRefresh: true) }
                                .pageMargin()
                                .padding(.top, 8)
                        }
                        homeHeader
                        StateContentView(state: viewModel.state, retry: { await viewModel.load(forceRefresh: true) }) { stats in
                            TimelineView(.periodic(from: .now, by: 30)) { context in
                                dayContent(stats, at: context.date)
                            }
                        }
                    }
                    .padding(.bottom, 24)
                }
                .refreshable {
                    async let dashboard: Void = viewModel.load(forceRefresh: true)
                    async let commute: Void = commuteViewModel.refresh(force: true)
                    async let goalsRefresh: Void = goals.load()
                    async let upkeepRefresh: Void = upkeep.load()
                    _ = await (dashboard, commute, goalsRefresh, upkeepRefresh)
                }
                .onAppear { isVisible = true }
                .onDisappear {
                    isVisible = false
                    commuteViewModel.stop()
                }
                .task(id: scenePhase == .active && isVisible && activeSheet == nil ? commuteRefreshID : nil) {
                    guard scenePhase == .active, isVisible, activeSheet == nil else { return }
                    await commuteViewModel.run()
                }
                .task(id: scenePhase == .active && isVisible) { [shouldRefresh = scenePhase == .active && isVisible] in
                    guard shouldRefresh else { return }
                    await viewModel.load()
                    var refreshed = Date()
                    while !Task.isCancelled {
                        do { try await Task.sleep(for: .seconds(30)) } catch { return }
                        if viewModel.dashboard?.isCurrentDay(at: Date()) == false || Date().timeIntervalSince(refreshed) >= 300 {
                            await viewModel.load(forceRefresh: true)
                            refreshed = Date()
                        }
                    }
                }
            }
            .groupedBackground()
            .navigationBarTitleDisplayMode(.large)
            .appListStyle()
            .navigationTitle("Today")
            .errorAlert($viewModel.actionError)
            .onReceive(NotificationCenter.default.publisher(for: .familyHubIntentChanged)) { _ in Task { await viewModel.load() } }
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button { activeSheet = .profile } label: {
                        UserAvatar(user: viewModel.currentUser, size: 32, apiClient: apiClient)
                            .id(avatarRefreshID)
                            .frame(width: 44, height: 44)
                            .contentShape(Rectangle())
                    }
                    .accessibilityLabel("Settings")
                    .accessibilityIdentifier("Open profile")
                }
            }
            .sheet(item: $activeSheet, onDismiss: {
                commuteRefreshID += 1
                avatarRefreshID = UUID()
                Task { await viewModel.load() }
                Task { await upkeep.load() }
            }) { sheet in
                switch sheet {
                case .profile: ProfileView(apiClient: apiClient)
                case .meal(let meal): MealEditSheet(meal: meal, viewModel: mealsViewModel, apiClient: apiClient)
                }
            }
            .navigationDestination(item: $selectedRecipe) { recipe in
                RecipeDetailView(recipe: recipe, apiClient: apiClient, viewModel: recipesViewModel)
            }
        }
        .onChange(of: navigation.dismissSettingsID) { _, _ in
            activeSheet = nil
        }
        .task(id: navigation.rootRefreshID(for: .today)) { await viewModel.load() }
        .task(id: navigation.rootRefreshID(for: .today)) { await goals.load() }
        .task(id: navigation.rootRefreshID(for: .today)) { await upkeep.load() }
        .task(id: navigation.rootRefreshID(for: .today)) { await mealsViewModel.load() }
        .onChange(of: navigation.selectedTab) { _, tab in
            if tab == .today {
                Task { await viewModel.load() }
                Task { await showCurrentMealWeek() }
            }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase != .active { commuteViewModel.stop() }
            if phase == .active && isVisible {
                Task { await viewModel.load() }
                Task { await goals.load() }
                Task { await upkeep.load() }
                Task { await showCurrentMealWeek() }
            }
        }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.significantTimeChangeNotification)) { _ in
            commuteViewModel.tick()
        }
    }

    /// Moves on when a new meal week has started since Home last loaded.
    private func showCurrentMealWeek() async {
        await mealsViewModel.selectDay(Date())
        await mealsViewModel.load()
    }

    private func refreshNotice(_ title: String, retry: @escaping () async -> Void) -> some View {
        HStack(spacing: 12) {
            Label(title, systemImage: "arrow.clockwise.circle")
                .font(.footnote)
                .foregroundStyle(AppTheme.secondary)
            Spacer()
            Button("Retry") { Task { await retry() } }
                .font(.footnote.weight(.semibold))
        }
        .padding(12)
        .background(AppTheme.surface, in: RoundedRectangle(cornerRadius: AppRadius.control))
        .accessibilityElement(children: .contain)
    }

    private var refreshNoticeTitle: String {
        if let missing = viewModel.dashboard?.unavailable, !missing.isEmpty {
            return "Unavailable · " + missing.map { $0.capitalized }.joined(separator: ", ")
        }
        guard let snapshot = viewModel.snapshotMetadata, !snapshot.isFresh else {
            return "Some Home details couldn’t refresh"
        }
        return "Saved copy · Last updated \(snapshot.savedAt.formatted(date: .abbreviated, time: .shortened))"
    }

    private var homeHeader: some View {
        Group {
            if dynamicTypeSize.isAccessibilitySize {
                stackedHeader
            } else {
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .firstTextBaseline, spacing: 12) {
                        homeDate.fixedSize()
                        Spacer(minLength: 0)
                        weatherLink.fixedSize()
                    }
                    stackedHeader
                }
            }
        }
        .font(.subheadline)
        .pageMargin()
    }

    private var stackedHeader: some View {
        VStack(alignment: .leading, spacing: 4) {
            homeDate
            weatherLink
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var homeDate: some View {
        Text((viewModel.dashboard?.calendarDay ?? Date()).formatted(.dateTime.weekday(.wide).day().month(.wide)))
            .foregroundStyle(AppTheme.secondary)
            .accessibilityIdentifier("home-date")
    }

    private var weatherLink: some View {
        NavigationLink {
            WeatherDetailView(apiClient: apiClient)
        } label: {
            Group {
                if let weather = viewModel.dashboard?.weather, weather.status == "ok" {
                    Label("\(weather.current.temperature, specifier: "%.0f")°C", systemImage: weather.current.symbol)
                        .accessibilityLabel("Weather at home: \(weather.current.temperature, specifier: "%.0f") degrees Celsius, \(weather.current.condition)")
                } else {
                    Label(viewModel.dashboard == nil ? "Loading weather…" : "Weather",
                          systemImage: "cloud.sun")
                }
            }
            .frame(minHeight: 44)
        }
        .buttonStyle(.borderless)
        .foregroundStyle(AppTheme.accent)
        .accessibilityIdentifier("home-weather")
    }

    private func openMeal(_ plan: MealPlan?, type mealType: String, date todayKey: String) {
        if let recipeID = plan?.recipeID {
            selectedRecipe = Recipe(
                id: recipeID,
                title: plan?.name ?? "",
                steps: nil, ingredients: nil, mealType: nil,
                servings: nil, prepTime: nil, cookTime: nil,
                sourceURL: nil, categoryID: nil, hasImage: true
            )
        } else {
            activeSheet = .meal(EditingMeal(
                date: todayKey,
                mealType: mealType,
                name: plan?.name ?? "",
                recipeID: plan?.recipeID
            ))
        }
    }

    private func dayContent(_ stats: DashboardStats, at now: Date) -> some View {
        let hour = stats.householdHour(at: now)
        let overdue = viewModel.myOverdueChores(stats.choresOverdueList)
        let focus = TodayFocus.next(in: stats, overdue: overdue, at: now)
        return VStack(alignment: .leading, spacing: 0) {
            if let focus {
                focusCard(focus, stats: stats, now: now)
                    .pageMargin()
                    .padding(.top, 16)
            }
            ForEach(TodaySection.order(hour: hour), id: \.self) { section in
                daySection(section, stats: stats, focus: focus, at: now)
            }
        }
    }

    @ViewBuilder
    private func daySection(_ section: TodaySection, stats: DashboardStats, focus: TodayFocus?, at now: Date) -> some View {
        switch section {
        case .commute: CommuteCardsView(model: commuteViewModel)
        case .agenda: agendaSection
        case .chores:
            if !stats.unavailable.contains("chores") { choresSection(stats, focus: focus) }
        case .meals:
            if !stats.unavailable.contains("meals") { mealsSection(stats, hour: stats.householdHour(at: now)) }
        case .goals: TodayGoalsCard(model: goals, navigation: navigation)
        case .upkeep: TodayUpkeepCard(model: upkeep, navigation: navigation)
        case .bins: binsSection(stats)
        case .tomorrow: tomorrowSection(stats, now: now)
        }
    }

    @ViewBuilder
    private func tomorrowSection(_ stats: DashboardStats, now: Date) -> some View {
        if !stats.tomorrowEvents.isEmpty {
            HomeSectionHeader(title: "Tomorrow") { EmptyView() }
            VStack(spacing: 0) {
                ForEach(stats.tomorrowEvents.prefix(3)) { event in
                    NavigationLink {
                        EventDetailsView(event: event, apiClient: apiClient)
                    } label: { EventRow(event: event, now: now) }
                    .buttonStyle(.plain)
                }
            }
            .groupedCard()
            .pageMargin()
        }
    }

    @ViewBuilder
    private func focusCard(_ focus: TodayFocus, stats: DashboardStats, now: Date) -> some View {
        switch focus {
        case .leave(let departure):
            DepartureLink(departure: departure, now: now,
                          event: stats.events.first { $0.id == departure.eventID }, apiClient: apiClient)
        case .event(let event):
            eventLink(event, heading: "Up next")
        case .tomorrow(let event):
            eventLink(event, heading: "Tomorrow")
        case .dinner(let meal):
            Button {
                openMeal(meal, type: "dinner", date: meal.date)
            } label: {
                focusLabel("Tonight’s dinner", meal.name, icon: "fork.knife")
            }.buttonStyle(.plain)
        case .overdue(let chore):
            VStack(alignment: .leading, spacing: 0) {
                Text("Overdue").font(.subheadline.weight(.semibold)).foregroundStyle(AppTheme.clay)
                    .padding(.horizontal, 16).padding(.top, 12)
                choreRow(chore)
            }
            .groupedCard()
        }
    }

    private func eventLink(_ event: CalendarEvent, heading: String) -> some View {
        NavigationLink {
            EventDetailsView(event: event, apiClient: apiClient)
        } label: {
            let time = event.allDay ? "All day" : event.startTime.formatted(date: .omitted, time: .shortened)
            focusLabel(heading + " · " + time, event.title, icon: "calendar")
        }.buttonStyle(.plain)
    }

    private func focusLabel(_ heading: String, _ title: String, icon: String) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(heading, systemImage: icon).font(.subheadline.weight(.semibold)).foregroundStyle(AppTheme.accent)
            Text(title).font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(AppMetrics.cardPadding)
        .groupedCard(fill: AppTheme.sage)
    }

    // MARK: - Agenda

    @ViewBuilder
    private var agendaSection: some View {
        if !viewModel.todayEvents.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                HomeSectionHeader(title: "Agenda") {
                    Button {
                        navigation.selectedTab = .calendar
                    } label: {
                        Text("Calendar")
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(AppTheme.accent)
                    }
                    .buttonStyle(.plain)
                }
                TimelineView(.periodic(from: .now, by: 60)) { context in
                    VStack(spacing: 0) {
                        ForEach(Array(HomeAgendaEventPresentation.preview(viewModel.todayEvents, at: context.date).enumerated()), id: \.element.id) { index, event in
                            if index > 0 {
                                Divider().padding(.leading, AppMetrics.cardPadding)
                            }
                            NavigationLink {
                                EventDetailsView(event: event, apiClient: apiClient)
                            } label: {
                                EventRow(event: event, now: context.date)
                            }
                            .buttonStyle(.plain)
                            .accessibilityIdentifier("home-event-\(event.id)")
                            .accessibilityValue(HomeAgendaEventPresentation.isPast(event: event, at: context.date) ? "Past event" : "")
                        }
                    }
                    .groupedCard()
                }
                .pageMargin()
            }
        } else {
            VStack(alignment: .leading) {
                HomeSectionHeader(title: "Agenda") { EmptyView() }
                if viewModel.dashboard?.unavailable.contains("calendar") == false {
                    Text("No events today").foregroundStyle(AppTheme.secondary)
                        .pageMargin()
                } else {
                    Text("Agenda unavailable").foregroundStyle(AppTheme.secondary)
                        .pageMargin()
                }
            }
        }
    }

    // MARK: - Today's Meals

    private func mealsSection(_ stats: DashboardStats, hour: Int) -> some View {
        let todayKey = stats.householdDate ?? APIDate.dayString(Date())
        let focus = hour < 11 ? "breakfast" : hour < 15 ? "lunch" : "dinner"
        return VStack(alignment: .leading, spacing: 0) {
            HomeSectionHeader(title: "Meal plan") {
                Button {
                    navigation.openMealPlan()
                } label: {
                    Text("View week")
                        .font(.subheadline.weight(.medium))
                        .foregroundStyle(AppTheme.accent)
                }
                .buttonStyle(.plain)
            }
            let layout = UIDevice.current.userInterfaceIdiom == .pad && !dynamicTypeSize.isAccessibilitySize
                ? AnyLayout(HStackLayout(spacing: 12))
                : AnyLayout(VStackLayout(spacing: 0))
            VStack(spacing: 0) {
                layout {
                    ForEach(["breakfast", "lunch", "dinner"], id: \.self) { mealType in
                        if mealType != "breakfast" && UIDevice.current.userInterfaceIdiom == .phone {
                            Divider().padding(.leading, AppMetrics.dividerInset(after: AppMetrics.iconTile))
                        }
                        let plan = stats.todayMeals.first(where: { $0.mealType == mealType })
                        TodayMealCard(mealType: mealType, isCurrent: mealType == focus, mealPlan: plan, apiClient: apiClient) {
                            openMeal(plan, type: mealType, date: todayKey)
                        }
                    }
                }
                fillWeekRow
            }
            .groupedCard()
            .pageMargin()
        }
    }

    @ViewBuilder
    private var fillWeekRow: some View {
        if let count = mealsViewModel.dinnersToPlan, count > 0 {
            Divider().padding(.leading, AppMetrics.cardPadding)
            Button { navigation.openFillWeek() } label: {
                HStack {
                    Label(count == 1 ? "1 dinner still to plan" : "\(count) dinners still to plan", systemImage: "sparkles")
                    Spacer(minLength: 8)
                    Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).accessibilityHidden(true)
                }
                .font(.subheadline.weight(.medium))
                .foregroundStyle(AppTheme.accent)
                .padding(.horizontal, 16)
                .frame(minHeight: 52)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens Fill my week")
            .accessibilityIdentifier("home-fill-week")
        }
    }

    // MARK: - Today's Chores

    private func choresSection(_ stats: DashboardStats, focus: TodayFocus?) -> some View {
        let outstanding = viewModel.outstanding(stats.choresOverdueList + stats.choresDueTodayList)
        let rows = outstanding.filter { chore in
            if case .overdue(let featured) = focus { return featured.id != chore.id }
            return true
        }
        return VStack(alignment: .leading, spacing: 0) {
            if !rows.isEmpty {
                choreGroup("Chores", chores: rows)
            } else if outstanding.isEmpty {
                HomeSectionHeader(title: "Chores") { EmptyView() }
                Label("No chores due", systemImage: "checkmark.circle.fill")
                    .foregroundStyle(AppTheme.secondary)
                    .pageMargin()
            }
        }
        .animation(reduceMotion ? nil : .snappy, value: rows.map(\.id))
    }

    @ViewBuilder
    private func binsSection(_ stats: DashboardStats) -> some View {
        if !stats.binCollectionsTomorrow.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                HomeSectionHeader(title: "Bins due tomorrow") { EmptyView() }
                VStack(spacing: 0) {
                    ForEach(Array(stats.binCollectionsTomorrow.enumerated()), id: \.element.id) { index, collection in
                        if index > 0 { Divider().padding(.leading, AppMetrics.dividerInset(after: AppMetrics.iconTile)) }
                        HStack(spacing: 12) {
                            Image(collection.imageName)
                                .resizable()
                                .scaledToFit()
                                .frame(width: AppMetrics.iconTile, height: 48)
                                .accessibilityHidden(true)
                            Text(collection.name)
                                .font(.body.weight(.medium))
                                .foregroundStyle(AppTheme.ink)
                            Spacer(minLength: 0)
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 12)
                    }
                }
                .groupedCard()
                .pageMargin()
            }
        }
    }

    private func choreRow(_ chore: Chore) -> some View {
        ChoreRowView(
            chore: chore,
            user: viewModel.users[chore.assignedToUserID ?? ""],
            apiClient: apiClient,
            onComplete: { Task { await viewModel.completeChore(id: chore.id) } },
            onSkip: { Task { await viewModel.skipChore(id: chore.id) } },
            isPending: viewModel.pendingChoreIDs.contains(chore.id),
            isConfirmed: viewModel.confirmingChoreIDs.contains(chore.id)
        )
    }

    private func choreGroup(_ title: String, chores: [Chore]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            HomeSectionHeader(title: title) { EmptyView() }
            VStack(spacing: 0) {
                ForEach(Array(chores.enumerated()), id: \.element.id) { index, chore in
                    if index > 0 { Divider().padding(.leading, AppMetrics.dividerInset(after: AppMetrics.avatar)) }
                    choreRow(chore)
                }
            }
            .groupedCard()
            .pageMargin()
        }
    }

}

// MARK: - HomeSectionHeader

struct HomeSectionHeader<Action: View>: View {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    let title: String
    @ViewBuilder var action: () -> Action

    var body: some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
            : AnyLayout(HStackLayout(alignment: .firstTextBaseline))
        layout {
            Text(title)
                .font(.system(.title2, design: .rounded, weight: .bold))
                .foregroundStyle(AppTheme.ink)
            if !dynamicTypeSize.isAccessibilitySize { Spacer() }
            action().frame(minHeight: 44)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .pageMargin()
        .padding(.top, 24)
        .padding(.bottom, 12)
    }
}

// MARK: - TodayMealCard

private struct TodayMealCard: View {
    let mealType: String
    let isCurrent: Bool
    let mealPlan: MealPlan?
    let apiClient: any APIClientProtocol
    var onTap: () -> Void


    private var plannedName: String? { mealPlan.map(\.name).flatMap { $0.isEmpty ? nil : $0 } }
    private var hasContent: Bool { plannedName != nil }

    private var mealIcon: String {
        switch mealType {
        case "breakfast": return "sun.horizon.fill"
        case "lunch":     return "sun.max.fill"
        default:          return "moon.stars.fill"
        }
    }

    var body: some View {
        Button(action: onTap) {
            let layout = UIDevice.current.userInterfaceIdiom == .pad
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 12))
                : AnyLayout(HStackLayout(spacing: 12))
            layout {
                if hasContent {
                    RecipeThumbView(recipeID: mealPlan?.recipeID, apiClient: apiClient, size: AppMetrics.iconTile, placeholderSymbol: mealIcon)
                        .accessibilityHidden(true)
                } else { WarmIcon(symbol: "fork.knife") }
                VStack(alignment: .leading, spacing: 4) {
                    Text(plannedName ?? mealType.capitalized)
                        .font(.body.weight(.medium)).foregroundStyle(AppTheme.ink)
                    Text(hasContent ? mealType.capitalized : "Not planned")
                        .font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
                .fixedSize(horizontal: false, vertical: true)
                Spacer(minLength: 8)
                Image(systemName: hasContent ? "chevron.right" : "plus")
                    .foregroundStyle(AppTheme.secondary).accessibilityHidden(true)
            }
            .padding(16)
            .frame(maxWidth: .infinity, minHeight: 76, alignment: .leading)
            .background(isCurrent ? AppTheme.accent.opacity(0.08) : Color.clear)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("today-meal-\(mealType)")
    }
}

// MARK: - EventRow

private struct EventRow: View {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    let event: CalendarEvent
    let now: Date

    private var isPast: Bool {
        HomeAgendaEventPresentation.isPast(event: event, at: now)
    }

    private var dotColor: Color {
        let eventColor = CalendarSubscriptionColor(rawValue: event.color.lowercased())?.hex ?? event.color
        return Color(hex: eventColor) ?? .accentColor
    }

    var body: some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(alignment: .center, spacing: 12))
        layout {
            VStack(alignment: .trailing, spacing: 1) {
                if event.allDay {
                    Text("All day")
                        .font(.footnote.weight(.semibold))
                        .foregroundStyle(AppTheme.secondary)
                } else {
                    Text(event.startTime, style: .time)
                        .font(.subheadline.weight(.bold).monospacedDigit())
                    if let end = event.endTime {
                        Text(end, style: .time)
                            .font(.caption.monospacedDigit())
                            .foregroundStyle(AppTheme.secondary)
                    }
                }
            }
            .foregroundStyle(isPast ? AppTheme.secondary : AppTheme.ink)
            .frame(minWidth: 62, alignment: .trailing)

            if !dynamicTypeSize.isAccessibilitySize {
                Circle().fill(dotColor.opacity(isPast ? 0.45 : 1)).frame(width: 8, height: 8)
                    .accessibilityHidden(true)
            }

            VStack(alignment: .leading, spacing: 2) {
                Text(event.title)
                    .font(.body.weight(.semibold))
                    .foregroundStyle(isPast ? AppTheme.secondary : AppTheme.ink)
                    .fixedSize(horizontal: false, vertical: true)
                if !event.description.isEmpty {
                    Text(event.description)
                        .font(.footnote)
                        .foregroundStyle(AppTheme.secondary)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("home-event-description-\(event.id)")
                }
            }

            if !dynamicTypeSize.isAccessibilitySize { Spacer(minLength: 0) }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.horizontal, AppMetrics.cardPadding)
        .padding(.vertical, 12)
    }
}
