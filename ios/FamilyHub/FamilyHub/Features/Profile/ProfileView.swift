import SwiftUI
import FamilyHubKit

struct ProfileView: View {
    let apiClient: any APIClientProtocol

    @Environment(\.dismiss) private var dismiss

    @State private var currentUser: User?
    @State private var avatarRefreshID = UUID()

    private var isAdmin: Bool { currentUser?.isAdmin ?? false }

    var body: some View {
        NavigationStack {
            List {
                accountSection
                appSection
                if isAdmin { adminSection }
                aboutSection
            }
            .listStyle(.insetGrouped)
            .appListStyle()
            .navigationTitle("Settings")
            .navigationBarTitleDisplayMode(.large)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Done") { dismiss() }
                }
            }
            .task {
                if let user = try? await apiClient.fetchMe() { currentUser = user }
            }
        }
    }

    private var accountSection: some View {
        Section {
            NavigationLink {
                AccountView(apiClient: apiClient, user: $currentUser, avatarRefreshID: $avatarRefreshID) { dismiss() }
            } label: {
                AccountSummary(user: currentUser, apiClient: apiClient)
                    .id(avatarRefreshID)
            }
            .accessibilityIdentifier("Your account")
        }
        .listRowBackground(AppTheme.surface)
    }

    private var appSection: some View {
        Section("You") {
            NavigationLink {
                ChoreRemindersView(apiClient: apiClient, isAdmin: isAdmin)
            } label: {
                FeatureEntryLabel(title: "Notifications", subtitle: "Reminders, goals and permissions", systemImage: "bell")
            }
            .accessibilityIdentifier("Chore Reminders")

            NavigationLink {
                CommuteSettingsView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Commute", subtitle: "Train times and display schedule", systemImage: "tram.fill")
            }
            .accessibilityIdentifier("Commute settings")
        }
        .listRowBackground(AppTheme.surface)
    }

    private var adminSection: some View {
        Section("Family") {
            NavigationLink {
                FamilyNameView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Family name", subtitle: "Name shown to everyone", systemImage: "house")
            }.accessibilityIdentifier("Family Name")

            NavigationLink {
                MealPlanningSettingsView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Meal planning", subtitle: "Choose the first day of the week", systemImage: "calendar")
            }.accessibilityIdentifier("Meal planning")

            NavigationLink {
                FamilyMembersView(apiClient: apiClient, currentUserID: currentUser?.id ?? "")
            } label: {
                FeatureEntryLabel(title: "Family members", subtitle: "People and admin roles", systemImage: "person.2")
            }.accessibilityIdentifier("Family Members")

            NavigationLink {
                HomeInfoView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Home location", subtitle: "Weather and departure times", systemImage: "mappin.and.ellipse")
            }.accessibilityLabel("Home location")

            NavigationLink {
                CalendarSubscriptionsView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Calendars", subtitle: "Manage external calendar feeds", systemImage: "calendar")
            }.accessibilityIdentifier("Calendar feeds settings")

            NavigationLink {
                DisplayManagementView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Wall displays", subtitle: "Pair or remove a shared screen", systemImage: "display")
            }.accessibilityIdentifier("Wall display management")

            NavigationLink {
                BinCollectionsView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Bin collections", subtitle: "Upload schedule and set reminders", systemImage: "trash")
            }.accessibilityIdentifier("Bin Collections")
        }
        .listRowBackground(AppTheme.surface)
    }

    private var aboutSection: some View {
        Section("App") {
            NavigationLink {
                ServerSettingsView(apiClient: apiClient, isAdmin: isAdmin)
            } label: {
                FeatureEntryLabel(title: "Server and data",
                                  subtitle: isAdmin ? "Address, API tokens and backup" : "Server address",
                                  systemImage: "server.rack")
            }
            .accessibilityIdentifier("Server and data")

            NavigationLink {
                AboutView()
            } label: {
                FeatureEntryLabel(title: "About", subtitle: "Version, privacy and terms", systemImage: "info.circle")
            }
            .accessibilityIdentifier("About")
        }
        .listRowBackground(AppTheme.surface)
    }
}
