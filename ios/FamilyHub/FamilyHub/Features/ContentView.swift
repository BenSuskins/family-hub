import SwiftUI
import FamilyHubKit

enum AppTab: CaseIterable {
    case today, calendar, goals, food, household
}
enum FoodDestination: Hashable { case mealPlan, recipes }
enum GoalsDestination: Hashable { case detail(String), past, checkInSettings }
enum HouseholdDestination: Hashable { case shopping, inventory }

@Observable
final class AppNavigation {
    var selectedTab: AppTab = .today
    var choreRequestID: UUID?
    var dismissSettingsID = UUID()
    var foodPath: [FoodDestination] = []
    var goalsPath: [GoalsDestination] = []
    /// Set when a notification asks for the check-in, and cleared once it opens.
    var goalCheckInID: UUID?
    var householdPath: [HouseholdDestination] = []
    private(set) var rootRefreshIDs = Dictionary(uniqueKeysWithValues: AppTab.allCases.map { ($0, UUID()) })

    // Avoid the Swift 6 isolated deinit runtime crash in synchronous callers.
    nonisolated deinit {}

    func rootRefreshID(for tab: AppTab) -> UUID { rootRefreshIDs[tab]! }

    func select(_ tab: AppTab) {
        if selectedTab == tab {
            rootRefreshIDs[tab] = UUID()
            switch tab {
            case .food: foodPath = []
            case .goals: goalsPath = []
            case .household: householdPath = []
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

    func open(_ url: URL) {
        guard url.scheme == "familyhub" else { return }
        switch url.host {
        case "chores":
            selectedTab = .today
            choreRequestID = UUID()
        case "today":
            dismissSettingsID = UUID()
            rootRefreshIDs[.today] = UUID()
            selectedTab = .today
        case "calendar": selectedTab = .calendar
        case "goals":
            dismissSettingsID = UUID()
            selectedTab = .goals
            if url.path == "/check-in" {
                goalsPath = []
                goalCheckInID = UUID()
            } else if let id = NotificationLink.goalID(url) {
                goalsPath = [.detail(id)]
            }
        case "meals": openMealPlan()
        default: break
        }
    }
}
struct ContentView: View {
    let apiClient: any APIClientProtocol
    @State private var shoppingModel: ShoppingViewModel
    @State private var goalsModel: GoalsViewModel
    @State private var navigation = AppNavigation()
    @State private var notifications = ChoreNotificationManager.shared
    @Environment(\.scenePhase) private var scenePhase

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
        _shoppingModel = State(wrappedValue: ShoppingViewModel(apiClient: apiClient))
        _goalsModel = State(wrappedValue: GoalsViewModel(apiClient: apiClient))
    }

    var body: some View {
        TabView(selection: Binding(get: { navigation.selectedTab }, set: { navigation.select($0) })) {
            Tab("Today", systemImage: "house", value: AppTab.today) {
                HomeView(apiClient: apiClient, navigation: navigation, shopping: shoppingModel, goals: goalsModel)
            }
            Tab("Calendar", systemImage: "calendar", value: AppTab.calendar) {
                CalendarView(apiClient: apiClient)
            }
            Tab("Goals", systemImage: "target", value: AppTab.goals) {
                GoalsView(model: goalsModel, navigation: navigation)
            }
            Tab("Food", systemImage: "fork.knife", value: AppTab.food) {
                NavigationStack(path: $navigation.foodPath) {
                    MealsView(apiClient: apiClient, isFoodHome: true)
                    .navigationDestination(for: FoodDestination.self) { destination in
                        switch destination {
                        case .mealPlan: MealsView(apiClient: apiClient)
                        case .recipes: RecipesView(apiClient: apiClient)
                        }
                    }
                }
            }
            Tab("Household", systemImage: "cabinet", value: AppTab.household) {
                NavigationStack(path: $navigation.householdPath) {
                    ShoppingListView(apiClient: apiClient, isHouseholdHome: true, model: shoppingModel)
                    .navigationDestination(for: HouseholdDestination.self) { destination in
                        switch destination {
                        case .shopping: ShoppingListView(apiClient: apiClient, model: shoppingModel)
                        case .inventory: InventoryHomeView(apiClient: apiClient)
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
