import SwiftUI
import FamilyHubKit

/// The server address, with API tokens and backups for admins.
struct ServerSettingsView: View {
    let apiClient: any APIClientProtocol
    let isAdmin: Bool
    @Environment(AuthManager.self) private var authManager
    @Environment(ConfigStore.self) private var configStore

    var body: some View {
        List {
            Section { serverEntry }.listRowBackground(AppTheme.surface)
            if isAdmin { dataSection }
        }
        .listStyle(.insetGrouped)
        .appListStyle()
        .navigationTitle("Server and data")
        .navigationBarTitleDisplayMode(.large)
    }

    private var serverEntry: some View {
        NavigationLink {
            ConfigurationFormView(
                configStore: configStore,
                discoveryService: URLSessionOIDCDiscoveryService(),
                beforeSave: { try await ChoreNotificationManager.shared.disconnect() },
                onSave: { authManager.signOut() }
            )
            .navigationTitle("Server")
            .navigationBarTitleDisplayMode(.large)
        } label: {
            LabeledContent("Address") {
                Text(configStore.baseURL)
                    .foregroundStyle(AppTheme.secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }
        }
        .accessibilityIdentifier("Server configuration")
    }

    private var dataSection: some View {
        Section("Data and access") {
            NavigationLink {
                APITokensView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "API Tokens", subtitle: "Manage service access", systemImage: "key.horizontal")
            }
            .accessibilityIdentifier("API Tokens")

            NavigationLink {
                DatabaseBackupView(apiClient: apiClient)
            } label: {
                FeatureEntryLabel(title: "Database backup", subtitle: "Save or restore family data", systemImage: "externaldrive")
            }.accessibilityIdentifier("Database backup settings")
        }
        .listRowBackground(AppTheme.surface)
    }
}
