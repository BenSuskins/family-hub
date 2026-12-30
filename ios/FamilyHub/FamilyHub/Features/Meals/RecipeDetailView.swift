import SwiftUI
import UIKit
import FamilyHubKit

struct RecipeDetailView: View {
    let recipe: Recipe
    let apiClient: any APIClientProtocol
    @Bindable var viewModel: RecipesViewModel

    @State private var showCookMode = false
    @State private var watchLink = PhoneWatchLink.shared
    @State private var sentToWatch = false
    @State private var fullRecipe: Recipe?
    @State private var isLoading = true
    @State private var loadError: APIError?
    @State private var imageData: Data?
    /// A web copy of the recipe, for a nearby screen that cannot run the app.
    @State private var cookURL: URL?

    @State private var showEditForm = false
    @State private var showDeleteConfirm = false

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.dismiss) private var dismiss
    @Environment(ConfigStore.self) private var configStore

    private var displayRecipe: Recipe { fullRecipe ?? recipe }

    private var recipeURL: URL? {
        URL(string: configStore.baseURL)?
            .appendingPathComponent("recipes")
            .appendingPathComponent(recipe.id)
    }

    var body: some View {
        recipeContent(displayRecipe)
        .navigationTitle("")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .navigationBarTrailing) {
                Menu {
                    if let recipeURL {
                        ShareLink(
                            item: recipeURL,
                            subject: Text(recipe.title),
                            message: Text("Check out this recipe: \(recipe.title)")
                        ) {
                            Label("Share recipe", systemImage: "square.and.arrow.up")
                        }
                    }
                    if watchLink.canSendToWatch {
                        Button { sendToWatch() } label: {
                            Label("Cook on Watch", systemImage: "applewatch")
                        }
                        .disabled((displayRecipe.steps ?? []).isEmpty)
                    }
                    Button { showEditForm = true } label: {
                        Label("Edit", systemImage: "pencil")
                    }
                    .disabled(fullRecipe == nil)
                    Button(role: .destructive) { showDeleteConfirm = true } label: {
                        Label("Delete", systemImage: "trash")
                    }
                } label: {
                    Image(systemName: "ellipsis")
                }
                .accessibilityLabel("Recipe actions")
            }
        }
        .fullScreenCover(isPresented: $showCookMode) {
            CookModeView(recipe: displayRecipe)
        }
        .alert(watchLink.lastTransferError == nil ? "Sent to Apple Watch" : "Couldn’t send to Watch",
               isPresented: $sentToWatch) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(watchLink.lastTransferError ?? "Open Family Hub on your watch to start cooking.")
        }
        .sheet(isPresented: $showEditForm) {
            if let r = fullRecipe {
                RecipeFormView(mode: .edit(r), viewModel: viewModel, apiClient: apiClient) { updated in
                    fullRecipe = updated
                    viewModel.beginRecipeVisit()
                    if updated.hasImage {
                        Task { imageData = try? await apiClient.fetchRecipeImage(id: updated.id) }
                    } else {
                        imageData = nil
                    }
                }
            }
        }
        .confirmationDialog(
            "Delete \"\(recipe.title)\"?",
            isPresented: $showDeleteConfirm,
            titleVisibility: .visible
        ) {
            Button("Delete", role: .destructive) {
                Task {
                    let ok = await viewModel.deleteRecipe(id: recipe.id)
                    if ok { dismiss() }
                }
            }
        } message: {
            Text("This recipe will be permanently deleted.")
        }
        .errorAlert($viewModel.actionError)
        // Not listed in Info.plist, so the other device opens it in a browser.
        .userActivity("uk.co.suskins.familyhub.cook", isActive: cookURL != nil) { activity in
            activity.title = displayRecipe.title
            activity.webpageURL = cookURL
            activity.isEligibleForHandoff = true
        }
        .task {
            viewModel.beginRecipeVisit()
            await loadRecipe()
            // Servers before 1.5 have no cooking page. The recipe still works without it.
            cookURL = try? await apiClient.createCookLink(recipeID: recipe.id).url(server: configStore.baseURL)
        }
        .task(id: displayRecipe.hasImage) {
            guard displayRecipe.hasImage else { return }
            let image = try? await apiClient.fetchRecipeImage(id: recipe.id)
            guard !Task.isCancelled else { return }
            imageData = image
        }
    }

    private func loadRecipe() async {
        isLoading = true
        loadError = nil
        defer { isLoading = false }
        do {
            let loaded = try await apiClient.fetchRecipe(id: recipe.id)
            guard !Task.isCancelled else { return }
            fullRecipe = loaded
        } catch {
            guard !Task.isCancelled else { return }
            loadError = .from(error)
        }
    }

    // MARK: - Main content

    private func recipeContent(_ r: Recipe) -> some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                heroSection(r)
                recipeMetadata(r)
                    .pageMargin()
                    .padding(.top, 12)

                Button("Start cooking", systemImage: "flame") { showCookMode = true }
                    .buttonStyle(AppPrimaryButtonStyle())
                    .disabled((r.steps ?? []).isEmpty)
                    .pageMargin()
                    .padding(.top, 20)
                    .padding(.bottom, 4)

                if fullRecipe == nil {
                    if isLoading {
                        ProgressView("Loading recipe details")
                            .frame(maxWidth: .infinity, minHeight: 80)
                    } else if let loadError {
                        ErrorStateView(error: loadError) { await loadRecipe() }
                    }
                }

                if let ingredients = r.ingredients, !ingredients.isEmpty {
                    ingredientsSection(ingredients)
                }

                if let steps = r.steps, !steps.isEmpty {
                    stepsSection(steps)
                }

                if let sourceURL = r.sourceURL, !sourceURL.isEmpty, let url = URL(string: sourceURL) {
                    Link(destination: url) {
                        Text("Source · \(sourceURL)")
                            .font(.footnote)
                            .foregroundStyle(AppTheme.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                            .pageMargin()
                            .padding(.top, 20)
                    }
                }

                Spacer(minLength: 80)
            }
        }
        .groupedBackground()
    }

    // MARK: - Hero

    private func heroSection(_ recipe: Recipe) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            if let imageData, let image = UIImage(data: imageData) {
                Image(uiImage: image)
                    .resizable()
                    .scaledToFit()
                    .frame(maxWidth: .infinity)
                    .frame(height: 280)
                    .accessibilityHidden(true)
            } else if recipe.hasImage {
                Rectangle()
                    .fill(AppTheme.surface)
                    .frame(height: 280)
                    .accessibilityHidden(true)
            }
            VStack(alignment: .leading, spacing: 8) {
                if let mealType = recipe.mealType {
                    Text(mealType.capitalized).font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
                Text(recipe.title)
                    .font(.system(.largeTitle, design: .rounded, weight: .bold))
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityAddTraits(.isHeader)
            }
            .pageMargin()
        }
    }

    // MARK: - Recipe metadata

    private func recipeMetadata(_ recipe: Recipe) -> some View {
        let details = [
            recipe.prepTime.map { "Prep \($0)" },
            recipe.cookTime.map { "Cook \($0)" },
            recipe.servings.map { "\($0) servings" }
        ].compactMap { $0 }

        return Text(details.joined(separator: " · "))
            .font(.title3)
            .foregroundStyle(AppTheme.secondary)
            .fixedSize(horizontal: false, vertical: true)
    }

    // MARK: - Ingredients

    private func ingredientsSection(_ groups: [IngredientGroup]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("Ingredients")
                .sectionTitle()
                .pageMargin()
                .padding(.top, 24)
                .padding(.bottom, 12)

            ForEach(Array(groups.enumerated()), id: \.offset) { groupIndex, group in
                if !group.name.isEmpty && group.name != "Main" {
                    Text(group.name)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(AppTheme.secondary)
                        .pageMargin()
                        .padding(.top, 8)
                        .padding(.bottom, 4)
                }

                VStack(spacing: 0) {
                    ForEach(Array(group.items.enumerated()), id: \.offset) { itemIndex, item in
                        let index = IngredientIndex(group: groupIndex, item: itemIndex)
                        IngredientRow(item: item, showDivider: itemIndex > 0,
                                      shoppingState: viewModel.ingredientShoppingState(at: index)) {
                            Task { await viewModel.addIngredient(item, at: index) }
                        }
                    }
                }
                .groupedCard()
                .pageMargin()
                .padding(.bottom, 8)
            }
        }
    }

    // MARK: - Steps

    private func stepsSection(_ steps: [String]) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("Method")
                .sectionTitle()
                .pageMargin()
                .padding(.top, 24)
                .padding(.bottom, 12)

            VStack(spacing: 12) {
                ForEach(Array(steps.enumerated()), id: \.offset) { index, step in
                    HStack(alignment: .top, spacing: 12) {
                        ZStack {
                            Circle()
                                .fill(AppTheme.accent)
                                .frame(width: 24, height: 24)
                            Text("\(index + 1)")
                                .font(.footnote.weight(.bold))
                                .foregroundStyle(AppTheme.onAccent)
                        }
                        .padding(.top, 1)

                        Text(step)
                            .font(.body)
                            .lineSpacing(4)
                            .fixedSize(horizontal: false, vertical: true)

                        Spacer(minLength: 0)
                    }
                    .padding(AppMetrics.cardPadding)
                    .groupedCard()
                }
            }
            .pageMargin()
        }
    }

    // MARK: - Toolbar circle button

    /// Hand the recipe to the watch. Sends the fully-loaded recipe rather than
    /// the possibly-stub one the row passed in, so the steps and the server's
    /// step timings travel with it.
    private func sendToWatch() {
        // Always confirm, even on failure, so a refused send does not look like nothing happened.
        watchLink.send(recipe: displayRecipe)
        sentToWatch = true
    }

}

// MARK: - IngredientRow

private struct IngredientRow: View {
    private static let checkSize: CGFloat = 20
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    let item: String
    let showDivider: Bool
    let shoppingState: RecipesViewModel.IngredientShoppingState
    let addToShopping: () -> Void
    @State private var checked = false

    var body: some View {
        VStack(spacing: 0) {
            if showDivider {
                Divider().padding(.leading, AppMetrics.dividerInset(after: Self.checkSize))
            }
            HStack(spacing: 0) {
                Button {
                    withAnimation(reduceMotion ? nil : .spring(duration: 0.2)) { checked.toggle() }
                } label: {
                    HStack(spacing: 12) {
                        CheckCircleView(isSelected: checked, size: Self.checkSize)
                        Text(item)
                            .font(.body)
                            .foregroundStyle(checked ? .tertiary : .primary)
                            .strikethrough(checked, color: .secondary)
                            .fixedSize(horizontal: false, vertical: true)
                        Spacer(minLength: 0)
                    }
                    .padding(.leading, AppMetrics.cardPadding)
                    .padding(.vertical, 12)
                    .frame(minHeight: 44)
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(item)
                .accessibilityValue(checked ? "Checked" : "Not checked")
                .sensoryFeedback(.selection, trigger: checked)

                Button(action: addToShopping) {
                    Group {
                        if shoppingState == .adding {
                            ProgressView()
                        } else {
                            Image(systemName: shoppingState == .added ? "checkmark" : "cart.badge.plus")
                        }
                    }
                    .frame(width: 44, height: 44)
                }
                .buttonStyle(.borderless)
                .padding(.trailing, 4)
                .disabled(shoppingState != .ready)
                .accessibilityLabel(shoppingState == .added ? "Added \(item) to shopping list" : "Add \(item) to shopping list")
                .accessibilityValue(shoppingState == .adding ? "Adding" : "")
            }
        }
    }
}
