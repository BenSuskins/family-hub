import AppIntents

/// Apple allows ten. The other actions can still be added in Shortcuts by hand.
struct FamilyHubShortcuts: AppShortcutsProvider {
    static var appShortcuts: [AppShortcut] {
        AppShortcut(intent: ReadMealIntent(), phrases: ["What's for \(\.$meal) in \(.applicationName)", "Read a meal in \(.applicationName)"], shortTitle: "What's for Dinner?", systemImageName: "fork.knife")
        AppShortcut(intent: PlanMealIntent(), phrases: ["Set \(\.$meal) in \(.applicationName)", "Plan a meal in \(.applicationName)"], shortTitle: "Plan a Meal", systemImageName: "fork.knife")
        AppShortcut(intent: AskFamilyHubIntent(), phrases: ["\(\.$question) in \(.applicationName)", "Ask \(.applicationName) \(\.$question)", "Ask a question in \(.applicationName)"], shortTitle: "Ask a Question", systemImageName: "questionmark.bubble")
        AppShortcut(intent: CompleteNamedChoreIntent(), phrases: ["Complete a chore in \(.applicationName)"], shortTitle: "Complete One Chore", systemImageName: "checkmark.circle")
        AppShortcut(intent: CompleteMyChoresIntent(), phrases: ["Complete my chores in \(.applicationName)"], shortTitle: "Complete My Chores", systemImageName: "checkmark.circle.fill")
        AppShortcut(intent: AddShoppingIntent(), phrases: ["Add to my shopping list in \(.applicationName)"], shortTitle: "Add Shopping", systemImageName: "cart.badge.plus")
        AppShortcut(intent: ReadInventoryIntent(), phrases: ["Read inventory in \(.applicationName)", "What's in \(\.$area) in \(.applicationName)"], shortTitle: "Read Inventory", systemImageName: "shippingbox")
        AppShortcut(intent: ChangeStockIntent(), phrases: ["Update stock in \(.applicationName)"], shortTitle: "Update Stock", systemImageName: "plusminus")
        AppShortcut(intent: LogGoalIntent(), phrases: ["Log \(\.$goal) in \(.applicationName)", "Log a goal in \(.applicationName)"], shortTitle: "Log a Goal", systemImageName: "leaf")
        AppShortcut(intent: CompleteUpkeepIntent(), phrases: ["Mark \(\.$job) done in \(.applicationName)", "Mark a job done in \(.applicationName)"], shortTitle: "Mark a Job Done", systemImageName: "wrench.and.screwdriver")
    }
}
