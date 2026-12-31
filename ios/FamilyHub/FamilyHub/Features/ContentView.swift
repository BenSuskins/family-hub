import SwiftUI
import FamilyHubKit

enum AppTab: CaseIterable {
    case today, calendar, food, goals, more
}
enum FoodDestination: Hashable { case mealPlan, recipes, recipe(String) }
enum GoalsDestination: Hashable { case detail(String), past }
enum MoreDestination: Hashable { case shopping, inventory, chores, upkeep, bills, familyMessage }

@Observable
final class AppNavigation {
    var selectedTab: AppTab = .today
    var dismissSettingsID = UUID()
    var foodPath: [FoodDestination] = []
    var goalsPath: [GoalsDestination] = []
    /// Set when a notification asks for the check-in, and cleared once it opens.
    var goalCheckInID: UUID?
    /// Set when Home asks for "Fill my week", and cleared once it opens.
    var fillWeekID: UUID?
    var morePath: [MoreDestination] = []
    private(set) var rootRefreshIDs: [AppTab: UUID] = [:]

    // Avoid the Swift 6 isolated deinit runtime crash in synchronous callers.
    nonisolated deinit {}

    /// Changes each time the tab should reload. Nil until the first reload.
    func rootRefreshID(for tab: AppTab) -> UUID? { rootRefreshIDs[tab] }

    func select(_ tab: AppTab) {
        if selectedTab == tab {
            rootRefreshIDs[tab] = UUID()
            switch tab {
            case .food: foodPath = []
            case .goals: goalsPath = []
            case .more: morePath = []
            default: break
            }
            return
        }
        selectedTab = tab
    }

    func openMealPlan() {
        foodPath = [.mealPlan]
        selectedTab = .food
    }

    private func openGoals(_ url: URL) {
        dismissSettingsID = UUID()
        selectedTab = .goals
        if url.path == "/check-in" {
            goalsPath = []
            goalCheckInID = UUID()
        } else if let id = NotificationLink.goalID(url) {
            goalsPath = [.detail(id)]
        }
    }

    private func openRecipe(_ id: String) {
        guard UUID(uuidString: id) != nil else { return }
        foodPath = [.recipe(id)]
        selectedTab = .food
    }

    func openFillWeek() {
        openMealPlan()
        fillWeekID = UUID()
    }

    func openUpkeep() {
        morePath = [.upkeep]
        selectedTab = .more
    }

    private static let moreLinks: [String: MoreDestination] = [
        "chores": .chores, "upkeep": .upkeep, "shopping": .shopping, "inventory": .inventory, "bills": .bills,
    ]

    private func openMore(_ destination: MoreDestination) {
        dismissSettingsID = UUID()
        morePath = [destination]
        selectedTab = .more
    }

    func open(_ url: URL) {
        guard url.scheme == "familyhub" else { return }
        if let host = url.host, let destination = Self.moreLinks[host] { return openMore(destination) }
        switch url.host {
        case "today":
            dismissSettingsID = UUID()
            rootRefreshIDs[.today] = UUID()
            selectedTab = .today
        case "calendar": selectedTab = .calendar
        case "goals": openGoals(url)
        case "meals": openMealPlan()
        case "recipes": openRecipe(url.lastPathComponent)
        default: break
        }
    }
}
struct ContentView: View {
    let apiClient: any APIClientProtocol
    @State private var shoppingModel: ShoppingViewModel
    @State private var goalsModel: GoalsViewModel
    @State private var billsModel: BillsViewModel
    @State private var upkeepModel: UpkeepViewModel
    @State private var navigation = AppNavigation()
    @State private var notifications = ChoreNotificationManager.shared
    @Environment(\.scenePhase) private var scenePhase

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
        _shoppingModel = State(wrappedValue: ShoppingViewModel(apiClient: apiClient))
        _goalsModel = State(wrappedValue: GoalsViewModel(apiClient: apiClient))
        _billsModel = State(wrappedValue: BillsViewModel(apiClient: apiClient))
        _upkeepModel = State(wrappedValue: UpkeepViewModel(apiClient: apiClient))
    }

    var body: some View {
        TabView(selection: Binding(get: { navigation.selectedTab }, set: { navigation.select($0) })) {
            Tab("Home", systemImage: "house", value: AppTab.today) {
                HomeView(apiClient: apiClient, navigation: navigation, goals: goalsModel, upkeep: upkeepModel)
            }
            Tab("Calendar", systemImage: "calendar", value: AppTab.calendar) {
                CalendarView(apiClient: apiClient, navigation: navigation)
            }
            Tab("Food", systemImage: "fork.knife", value: AppTab.food) {
                NavigationStack(path: $navigation.foodPath) {
                    MealsView(apiClient: apiClient, isFoodHome: true)
                    .navigationDestination(for: FoodDestination.self) { destination in
                        switch destination {
                        case .mealPlan: MealsView(apiClient: apiClient, navigation: navigation)
                        case .recipes: RecipesView(apiClient: apiClient)
                        case .recipe(let id): LinkedRecipeView(id: id, apiClient: apiClient).id(id)
                        }
                    }
                }
            }
            Tab("Goals", systemImage: "target", value: AppTab.goals) {
                GoalsView(model: goalsModel, navigation: navigation)
            }
            Tab("More", systemImage: "ellipsis.circle", value: AppTab.more) {
                NavigationStack(path: $navigation.morePath) {
                    MoreView(apiClient: apiClient, shopping: shoppingModel, bills: billsModel, upkeep: upkeepModel)
                    .navigationDestination(for: MoreDestination.self) { destination in
                        switch destination {
                        case .shopping: ShoppingListView(apiClient: apiClient, model: shoppingModel)
                        case .inventory: InventoryHomeView(apiClient: apiClient)
                        case .chores: ChoresListView(apiClient: apiClient)
                        case .upkeep: UpkeepView(model: upkeepModel)
                        case .bills: BillsView(apiClient: apiClient, model: billsModel)
                        case .familyMessage: FamilyBroadcastView(apiClient: apiClient)
                        }
                    }
                }
            }
        }
        .modifier(AdaptiveTabStyle())
        .goalCelebration(goalsModel)
        .onOpenURL { navigation.open($0) }
        .task {
            if apiClient.serverIdentifier != nil { try? await notifications.configure(apiClient: apiClient) }
            openNotification()
        }
        .onChange(of: notifications.pendingNotificationURL) { _, _ in openNotification() }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active && apiClient.serverIdentifier != nil {
                Task { try? await notifications.configure(apiClient: apiClient) }
            }
        }
    }
    private func openNotification() {
        guard let url = notifications.pendingNotificationURL else { return }
        notifications.pendingNotificationURL = nil
        navigation.open(url)
    }
}

/// A recipe opened from a widget, which knows only its identifier.
private struct LinkedRecipeView: View {
    let id: String
    let apiClient: any APIClientProtocol
    @State private var viewModel: RecipesViewModel

    init(id: String, apiClient: any APIClientProtocol) {
        self.id = id
        self.apiClient = apiClient
        _viewModel = State(wrappedValue: RecipesViewModel(apiClient: apiClient))
    }

    var body: some View {
        RecipeDetailView(recipe: Recipe(id: id, title: ""), apiClient: apiClient, viewModel: viewModel)
    }
}
