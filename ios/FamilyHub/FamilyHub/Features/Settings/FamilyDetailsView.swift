import SwiftUI
import FamilyHubKit

struct FamilyDetailsView: View {
    let apiClient: any APIClientProtocol

    @State private var model: FamilyDetailsViewModel
    @Environment(\.dismiss) private var dismiss

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
        _model = State(initialValue: FamilyDetailsViewModel(apiClient: apiClient))
    }

    var body: some View {
        Form {
            Section {
                TextField("Family Name", text: $model.familyName)
                    .textInputAutocapitalization(.words)
                    .autocorrectionDisabled()
                    .disabled(!model.hasLoaded || model.isSaving)
            } header: { Text("Family name") } footer: {
                Text("Displayed in the app header for all family members.")
            }.listRowBackground(AppTheme.surface)

            Section {
                Picker("Meal week starts on", selection: $model.mealWeekStart) {
                    ForEach(MealWeekday.allCases, id: \.self) { day in
                        Text(day.title).tag(day)
                    }
                }
                .accessibilityIdentifier("Meal week starts on")
                .disabled(!model.hasLoaded || model.isSaving)
            } header: { Text("Meal planning") } footer: {
                Text("Applies to everyone in your family. Saved meals keep their dates.")
            }.listRowBackground(AppTheme.surface)

            Section {
                NavigationLink {
                    HomeInfoView(apiClient: apiClient)
                } label: {
                    FeatureEntryLabel(title: "Home location", subtitle: "Weather and departure times", systemImage: "mappin.and.ellipse")
                }.accessibilityLabel("Home location")
            }.listRowBackground(AppTheme.surface)
        }
        .appListStyle()
        .navigationTitle("Family details")
        .navigationBarTitleDisplayMode(.large)
        .toolbar {
            ToolbarItem(placement: .confirmationAction) {
                Button(model.isSaving ? "Saving…" : "Save") {
                    Task { if await model.save() { dismiss() } }
                }
                .buttonStyle(AppCommitButtonStyle())
                .accessibilityIdentifier("Save")
                .disabled(!model.canSave)
            }
        }
        .overlay {
            if model.isLoading {
                ProgressView()
            } else if !model.hasLoaded {
                ContentUnavailableView {
                    Label("Family Details Unavailable", systemImage: "house")
                } description: {
                    Text("The family details could not be loaded.")
                } actions: {
                    Button("Retry") { Task { await model.load() } }
                }
            }
        }
        .errorAlert($model.actionError)
        .task { await model.load() }
    }
}

@Observable
@MainActor
final class FamilyDetailsViewModel {
    var familyName = ""
    var mealWeekStart: MealWeekday = .friday
    var actionError: APIError?
    private(set) var isLoading = true
    private(set) var hasLoaded = false
    private(set) var isSaving = false

    private var savedFamilyName = ""
    private var savedMealWeekStart: MealWeekday = .friday
    private let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    var canSave: Bool {
        hasLoaded && !isSaving && !trimmedFamilyName.isEmpty
            && (trimmedFamilyName != savedFamilyName || mealWeekStart != savedMealWeekStart)
    }

    /// Loads once, so coming back from Home location keeps unsaved edits.
    func load() async {
        guard !hasLoaded else { return }
        isLoading = true
        actionError = nil
        defer { isLoading = false }
        do {
            let settings = try await apiClient.fetchSettings()
            familyName = settings.familyName
            savedFamilyName = settings.familyName
            mealWeekStart = settings.mealWeekStart
            savedMealWeekStart = settings.mealWeekStart
            hasLoaded = true
        } catch {
            actionError = .from(error)
        }
    }

    /// Sends only what changed. Returns whether everything was saved.
    func save() async -> Bool {
        isSaving = true
        defer { isSaving = false }
        do {
            let name = trimmedFamilyName
            if name != savedFamilyName {
                try await apiClient.updateFamilyName(name)
                savedFamilyName = name
            }
            let weekday = mealWeekStart
            if weekday != savedMealWeekStart {
                try await apiClient.updateMealWeekStart(weekday)
                savedMealWeekStart = weekday
            }
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    private var trimmedFamilyName: String {
        familyName.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
