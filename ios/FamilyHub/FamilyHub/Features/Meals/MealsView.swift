import SwiftUI
import FamilyHubKit

struct MealsView: View {
    @State private var viewModel: MealsViewModel
    @State private var recipesViewModel: RecipesViewModel
    @State private var editingMeal: EditingMeal?
    @State private var fillWeek: FillWeekViewModel?
    /// Kept until the sheet has closed, when `fillWeek` is already nil.
    @State private var filling: FillWeekViewModel?
    @State private var visibleMealID: String?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    private let apiClient: any APIClientProtocol
    private let isFoodHome: Bool
    private let navigation: AppNavigation?

    init(apiClient: any APIClientProtocol, isFoodHome: Bool = false, viewModel: MealsViewModel? = nil, navigation: AppNavigation? = nil) {
        self.apiClient = apiClient
        self.isFoodHome = isFoodHome
        self.navigation = navigation
        _viewModel = State(wrappedValue: viewModel ?? MealsViewModel(apiClient: apiClient))
        _recipesViewModel = State(wrappedValue: RecipesViewModel(apiClient: apiClient))
    }

    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        List {
            if isOverview {
                Section {
                    Text("Plan the week. Find a recipe.").foregroundStyle(AppTheme.secondary)
                        .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0))
                }.listRowBackground(Color.clear)
                Section {
                    NavigationLink(value: FoodDestination.mealPlan) {
                        FeatureEntryLabel(title: "Meal plan", subtitle: viewModel.mealWeekStart.rangeTitle, systemImage: "calendar")
                    }
                    .accessibilityLabel("Meal plan")
                    .accessibilityValue(viewModel.mealWeekStart.rangeTitle)
                    recipesEntry
                }.listRowBackground(AppTheme.surface)
            } else {
                Section {
                    weekControls
                    if isFoodHome {
                        dayPicker
                        NavigationLink("View week") {
                            MealsView(apiClient: apiClient, viewModel: viewModel)
                        }.frame(minHeight: 44)
                    }
                }.listRowBackground(Color.clear).listRowInsets(EdgeInsets())
                if !isFoodHome { fillSection }
            }
            switch viewModel.state {
            case .idle, .loading:
                ForEach(isFoodHome ? [viewModel.selectedDay] : viewModel.weekDays, id: \.self) { date in
                    Section(isOverview ? "Today’s meals" : date.formatted(.dateTime.weekday(.wide).day().month())) {
                        ForEach(["Breakfast", "Lunch", "Dinner"], id: \.self) { meal in
                            Label(meal, systemImage: "fork.knife")
                                .redacted(reason: .placeholder)
                                .frame(minHeight: 44)
                        }
                        .accessibilityHidden(true)
                    }
                    .listRowBackground(AppTheme.surface)
                    .textCase(nil)
                }
                Section { ProgressView("Loading meals") }.listRowBackground(AppTheme.surface)
            case .failed(let error):
                Section { ErrorStateView(error: error) { await viewModel.load() } }.listRowBackground(AppTheme.surface)
            case .loaded(let meals):
                ForEach(isFoodHome ? [viewModel.selectedDay] : viewModel.weekDays, id: \.self) { date in
                    Section(isOverview ? "Today’s meals" : date.formatted(.dateTime.weekday(.wide).day().month())) {
                        ForEach(["breakfast", "lunch", "dinner"], id: \.self) { mealType in
                            mealRow(mealType, on: date, meals: meals)
                        }
                    }.listRowBackground(AppTheme.surface)
                    .textCase(nil)
                }
            }
            if (viewModel.refreshError != nil || viewModel.snapshotMetadata?.isFresh == false), case .loaded = viewModel.state {
                Section {
                    HStack {
                        Label(refreshNoticeTitle, systemImage: "arrow.clockwise.circle")
                            .font(.footnote)
                            .foregroundStyle(AppTheme.secondary)
                        Spacer()
                        Button("Retry") { Task { await viewModel.load() } }
                            .font(.footnote.weight(.semibold))
                    }
                }.listRowBackground(AppTheme.surface)
            }
            if isFoodHome && !isOverview {
                Section { recipesEntry }.listRowBackground(AppTheme.surface)
            }
        }
        .scrollPosition(id: $visibleMealID)
        .onChange(of: viewModel.currentWeek) { _, _ in visibleMealID = nil }
        .listStyle(.insetGrouped)
        .appListStyle()
        .navigationTitle(isFoodHome ? "Food" : (viewModel.weekDays.contains(where: { Calendar.current.isDateInToday($0) }) ? "This week" : "Meal plan"))
        .toolbar {
            if !isFoodHome {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Today") { viewModel.goToCurrentWeek() }
                        .accessibilityLabel("Go to current meal week")
                }
            }
        }
        .refreshable {
            await viewModel.load(forceRefresh: true)
            if isFoodHome { await recipesViewModel.load(forceRefresh: true) }
        }
        .sheet(item: $editingMeal) { meal in
            MealEditSheet(meal: meal, viewModel: viewModel, apiClient: apiClient)
        }
        .sheet(item: $fillWeek, onDismiss: finishFilling) { FillWeekSheet(model: $0, apiClient: apiClient) }
        .errorAlert(editingMeal == nil && fillWeek == nil ? $viewModel.actionError : .constant(nil))
        .onAppear { openRequestedFill() }
        .onChange(of: navigation?.fillWeekID) { _, _ in openRequestedFill() }
        .task { await viewModel.load() }
        .onReceive(NotificationCenter.default.publisher(for: .familyHubIntentChanged)) { _ in Task { await viewModel.load() } }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await viewModel.load() } } }
        .task { if isFoodHome { await recipesViewModel.load() } }
    }

    private var isOverview: Bool { isFoodHome && UIDevice.current.userInterfaceIdiom == .phone }

    private var refreshNoticeTitle: String {
        guard let snapshot = viewModel.snapshotMetadata, !snapshot.isFresh else {
            return "Couldn’t refresh · Showing saved meals"
        }
        return "Saved meals · Last updated \(snapshot.savedAt.formatted(date: .abbreviated, time: .shortened))"
    }

    private var recipesEntry: some View {
        NavigationLink(value: FoodDestination.recipes) {
            HStack(spacing: 8) {
                FeatureEntryLabel(title: "Recipes", subtitle: "Your family cookbook", systemImage: "book")
                Spacer(minLength: 0)
                if !dynamicTypeSize.isAccessibilitySize {
                    ForEach(recipesViewModel.featuredRecipes.filter(\.hasImage).prefix(3)) { recipe in
                        RecipeThumbView(recipeID: recipe.id, apiClient: apiClient, size: 36, cornerRadius: 8)
                            .accessibilityHidden(true)
                    }
                }
            }
        }
        .accessibilityLabel("Recipes")
        .accessibilityHint("Browse your family cookbook")
    }

    @ViewBuilder
    private var fillSection: some View {
        if viewModel.hasEmptyMeals || !viewModel.filledMeals.isEmpty {
            Section {
                if viewModel.hasEmptyMeals {
                    Button { startFilling() } label: { Label("Fill my week", systemImage: "sparkles") }
                        .buttonStyle(AppSecondaryButtonStyle())
                        .accessibilityIdentifier("Fill my week")
                }
                if !viewModel.filledMeals.isEmpty {
                    HStack {
                        Text(viewModel.filledMeals.count == 1 ? "1 meal added" : "\(viewModel.filledMeals.count) meals added")
                            .foregroundStyle(AppTheme.secondary)
                        Spacer()
                        Button("Undo") { Task { await viewModel.undoFill() } }
                            .font(.body.weight(.semibold))
                            .buttonStyle(.borderless)
                            .frame(minHeight: 44)
                            .accessibilityLabel("Undo Fill my week")
                    }
                    .padding(.horizontal, 16)
                } else if let count = viewModel.dinnersToPlan, count > 0 {
                    Text(count == 1 ? "1 dinner still to plan" : "\(count) dinners still to plan")
                        .font(.subheadline)
                        .foregroundStyle(AppTheme.secondary)
                        .frame(maxWidth: .infinity)
                }
            }
            .listRowBackground(Color.clear)
            .listRowSeparator(.hidden)
            .listRowInsets(EdgeInsets())
        }
    }

    private func startFilling() {
        fillWeek = FillWeekViewModel(week: viewModel.currentWeek, apiClient: apiClient)
        filling = fillWeek
    }

    private func finishFilling() {
        let added = filling?.added ?? []
        filling = nil
        Task { await viewModel.finishFilling(added) }
    }

    /// Home can ask for the sheet. Wait for the household's own meal week before opening it.
    private func openRequestedFill() {
        guard !isFoodHome, let navigation, navigation.fillWeekID != nil else { return }
        navigation.fillWeekID = nil
        Task {
            if !viewModel.weekDays.contains(where: { Calendar.current.isDateInToday($0) }) { viewModel.goToCurrentWeek() }
            await viewModel.load()
            startFilling()
        }
    }

    private var weekControls: some View {
        HStack(spacing: 8) {
            Button("Previous week", systemImage: "chevron.left") { viewModel.previousWeek() }
                .labelStyle(.iconOnly)
                .frame(minWidth: 44, minHeight: 44)
            VStack(spacing: 4) {
                Text(viewModel.currentWeek.formatted(.dateTime.weekday(.wide).day()) + " – " +
                     (viewModel.weekDays.last ?? viewModel.currentWeek).formatted(.dateTime.weekday(.wide).day().month()))
                    .font(.subheadline.weight(.semibold))
                    .multilineTextAlignment(.center)
                    .accessibilityIdentifier("meal-week-range")
                if isFoodHome {
                    Button("Today") { viewModel.goToCurrentWeek() }
                        .frame(minHeight: 44)
                }
            }
            .frame(maxWidth: .infinity)
            Button("Next week", systemImage: "chevron.right") { viewModel.nextWeek() }
                .labelStyle(.iconOnly)
                .frame(minWidth: 44, minHeight: 44)
        }
        .buttonStyle(.borderless)
    }

    @ViewBuilder
    private var dayPicker: some View {
        if dynamicTypeSize.isAccessibilitySize {
            DatePicker("Meal date", selection: Binding(
                get: { viewModel.selectedDay },
                set: { date in Task { await viewModel.selectDay(date) } }
            ), displayedComponents: .date)
            .accessibilityIdentifier("meal-date-picker")
        } else {
            HStack(spacing: 0) {
                ForEach(viewModel.weekDays, id: \.self) { date in
                    let isSelected = Calendar.current.isDate(date, inSameDayAs: viewModel.selectedDay)
                    Button {
                        Task { await viewModel.selectDay(date) }
                    } label: {
                        VStack(spacing: 6) {
                            Text(date.formatted(.dateTime.weekday(.narrow)))
                                .font(.caption)
                            Text(date.formatted(.dateTime.day()))
                                .font(.body.weight(.semibold))
                        }
                        .foregroundStyle(isSelected ? AppTheme.surface : .primary)
                        .frame(maxWidth: .infinity, minHeight: 56)
                        .background(isSelected ? Color.accentColor : .clear, in: RoundedRectangle(cornerRadius: 12))
                    }
                    .buttonStyle(.borderless)
                    .accessibilityLabel(date.formatted(date: .complete, time: .omitted))
                    .accessibilityAddTraits(isSelected ? .isSelected : [])
                }
            }
            .listRowInsets(EdgeInsets(top: 8, leading: 8, bottom: 8, trailing: 8))
        }
    }

    private func mealRow(_ mealType: String, on date: Date, meals: [MealPlan]) -> some View {
        let dateKey = APIDate.dayString(date)
        let plan = meals.first { $0.date == dateKey && $0.mealType == mealType }
        return HStack(alignment: .center, spacing: 8) {
            if let plan, let recipeID = plan.recipeID {
                recipeLink(mealType, plan: plan, recipeID: recipeID)
                editButton(mealType, on: dateKey, plan: plan, recipeID: recipeID)
            } else {
                customMealButton(mealType, on: dateKey, plannedName: plan?.name ?? "")
            }
        }
        .id("\(dateKey)-\(mealType)")
        .navigationLinkIndicatorVisibility(.hidden)
    }

    private func recipeLink(_ mealType: String, plan: MealPlan, recipeID: String) -> some View {
        let recipe = recipesViewModel.filteredRecipes.first { $0.id == recipeID }
        return NavigationLink {
            RecipeDetailView(recipe: recipe ?? Recipe(id: recipeID, title: plan.name), apiClient: apiClient, viewModel: recipesViewModel)
        } label: {
            HStack(spacing: 8) {
                if !dynamicTypeSize.isAccessibilitySize {
                    RecipeThumbView(recipeID: recipeID, apiClient: apiClient, size: 42, placeholderSymbol: "book.closed")
                        .accessibilityHidden(true)
                }
                mealDescription(mealType, plannedName: plan.name, recipe: recipe)
                Spacer(minLength: 0)
            }
            .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("View recipe for \(plan.name)")
    }

    private func editButton(_ mealType: String, on dateKey: String, plan: MealPlan, recipeID: String) -> some View {
        Button {
            editingMeal = EditingMeal(date: dateKey, mealType: mealType, name: plan.name, recipeID: recipeID)
        } label: {
            Image(systemName: "pencil")
                .font(.body.weight(.semibold))
                .foregroundStyle(Color.accentColor)
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.borderless)
        .accessibilityLabel("Edit \(mealType): \(plan.name)")
        .accessibilityValue("Recipe linked")
    }

    /// A meal typed by hand, or an empty slot when `plannedName` is empty.
    private func customMealButton(_ mealType: String, on dateKey: String, plannedName: String) -> some View {
        Button {
            editingMeal = EditingMeal(date: dateKey, mealType: mealType, name: plannedName, recipeID: nil)
        } label: {
            HStack(spacing: 8) {
                mealDescription(mealType, plannedName: plannedName, recipe: nil)
                Spacer(minLength: 0)
                Image(systemName: plannedName.isEmpty ? "plus" : "pencil")
                    .foregroundStyle(AppTheme.secondary)
            }
            .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.borderless)
        .accessibilityLabel(plannedName.isEmpty ? "Add \(mealType)" : "Edit \(mealType): \(plannedName)")
    }

    private func mealDescription(_ mealType: String, plannedName: String, recipe: Recipe?) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(plannedName.isEmpty ? mealType.capitalized : plannedName)
                .font(.body.weight(.medium))
                .foregroundStyle(AppTheme.ink)
            if !plannedName.isEmpty {
                let cookingTime = recipe?.cookTime.map { " · " + $0 } ?? ""
                Text(mealType.capitalized + cookingTime)
                    .font(.subheadline)
                    .foregroundStyle(AppTheme.secondary)
            } else {
                Text("Not planned")
                    .font(.subheadline)
                    .foregroundStyle(AppTheme.secondary)
            }
        }

    }

}

struct EditingMeal: Identifiable {
    let date: String
    let mealType: String
    var name: String
    var recipeID: String?
    var id: String { "\(date)-\(mealType)" }
}

struct MealDraft {
    var name: String
    private(set) var recipeID: String?

    mutating func select(_ recipe: Recipe) {
        name = recipe.title
        recipeID = recipe.id
    }

    mutating func useNameOnly() { recipeID = nil }
}

enum MealRecipeSort: String, CaseIterable {
    case name
    case mostPlanned

    var title: String {
        switch self {
        case .name: "Name"
        case .mostPlanned: "Most planned"
        }
    }

    func areInOrder(_ left: Recipe, _ right: Recipe) -> Bool {
        if self == .mostPlanned {
            let leftCount = left.timesPlanned ?? 0
            let rightCount = right.timesPlanned ?? 0
            if leftCount != rightCount { return leftCount > rightCount }
        }
        return left.title.localizedCaseInsensitiveCompare(right.title) == .orderedAscending
    }
}

struct MealEditSheet: View {
    let meal: EditingMeal
    @Bindable var viewModel: MealsViewModel
    let apiClient: any APIClientProtocol
    @FocusState private var nameIsFocused: Bool
    @State private var draft: MealDraft
    @State private var recipes: [Recipe] = []
    @State private var selectedMealType: String?
    @AppStorage("mealRecipeSort") private var recipeSort = MealRecipeSort.name
    @State private var isSaving = false
    @State private var isLoadingRecipes = true
    @State private var recipeError: APIError?
    @State private var confirmRemoval = false
    @Environment(\.dismiss) private var dismiss

    init(meal: EditingMeal, viewModel: MealsViewModel, apiClient: any APIClientProtocol) {
        self.meal = meal
        self.viewModel = viewModel
        self.apiClient = apiClient
        _draft = State(initialValue: MealDraft(name: meal.name, recipeID: meal.recipeID))
    }

    private var filteredRecipes: [Recipe] {
        Self.matchingRecipes(recipes, name: draft.name, mealType: selectedMealType, sort: recipeSort)
    }

    static func matchingRecipes(_ allRecipes: [Recipe], name: String, mealType: String?, sort: MealRecipeSort) -> [Recipe] {
        let recipes = mealType.map { type in allRecipes.filter { $0.mealType == type } } ?? allRecipes
        let query = searchWords(name)
        guard !query.isEmpty else { return recipes.sorted(by: sort.areInOrder) }
        var scoredRecipes: [(recipe: Recipe, score: Int)] = []
        for recipe in recipes {
            guard let score = matchScore(query, against: recipe.title) else { continue }
            scoredRecipes.append((recipe: recipe, score: score))
        }
        scoredRecipes.sort { left, right in
            if left.score != right.score { return left.score < right.score }
            return sort.areInOrder(left.recipe, right.recipe)
        }
        return scoredRecipes.map(\.recipe)
    }

    private static func searchWords(_ text: String) -> [String] {
        text.lowercased().split { !$0.isLetter && !$0.isNumber }.map(String.init)
    }

    private static func matchScore(_ query: [String], against title: String) -> Int? {
        let normalizedTitle = title.localizedLowercase
        if normalizedTitle.contains(query.joined(separator: " ")) { return 0 }

        let titleWords = searchWords(title)
        var score = 0
        for queryWord in query {
            let bestDistance = titleWords.map { word in
                word.contains(queryWord) ? 0 : editDistance(queryWord, word)
            }.min() ?? Int.max
            let allowedDistance = queryWord.count >= 7 ? 2 : (queryWord.count >= 4 ? 1 : 0)
            guard bestDistance <= allowedDistance else { return nil }
            score += bestDistance
        }
        return score
    }

    private static func editDistance(_ left: String, _ right: String) -> Int {
        let rightCharacters = Array(right)
        var previousRow = Array(0...rightCharacters.count)
        for (leftIndex, leftCharacter) in left.enumerated() {
            var currentRow = [leftIndex + 1]
            for (rightIndex, rightCharacter) in rightCharacters.enumerated() {
                let substitutionCost = leftCharacter == rightCharacter ? 0 : 1
                currentRow.append(min(
                    currentRow[rightIndex] + 1,
                    previousRow[rightIndex + 1] + 1,
                    previousRow[rightIndex] + substitutionCost
                ))
            }
            previousRow = currentRow
        }
        return previousRow.last ?? left.count
    }

    private func recipeDetails(_ recipe: Recipe) -> String {
        let details = [recipe.mealType?.capitalized, recipe.cookTime, recipe.servings.map { "\($0) servings" }, plannedText(recipe)]
        return details.compactMap { $0 }.joined(separator: " · ")
    }

    private func plannedText(_ recipe: Recipe) -> String? {
        guard recipeSort == .mostPlanned, let count = recipe.timesPlanned, count > 0 else { return nil }
        return count == 1 ? "Planned once" : "Planned \(count) times"
    }

    private var canSave: Bool {
        !draft.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    HStack {
                        TextField("Meal name", text: $draft.name, prompt: Text("What is for \(meal.mealType)?"))
                            .accessibilityLabel("Meal name")
                            .accessibilityIdentifier("Meal name")
                            .focused($nameIsFocused)
                            .autocorrectionDisabled(false)
                            .submitLabel(.done)
                            .onSubmit { Task { await save() } }
                        if !draft.name.isEmpty {
                            Button {
                                draft.name = ""
                                draft.useNameOnly()
                                nameIsFocused = true
                            } label: {
                                Image(systemName: "xmark.circle.fill")
                                    .foregroundStyle(AppTheme.secondary)
                                    .frame(width: 44, height: 44)
                                    .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel("Clear meal name")
                        }
                    }
                } header: {
                    Text("Meal name")
                }.listRowBackground(AppTheme.surface)
                Section("Matching recipes") {
                    if !recipes.isEmpty {
                        Picker("Meal Type", selection: $selectedMealType) {
                            Text("All").tag(String?.none)
                            ForEach(RecipesViewModel.mealTypeOptions, id: \.self) { mealType in
                                Text(mealType.capitalized).tag(String?.some(mealType))
                            }
                        }
                        .accessibilityIdentifier("Recipe meal type")
                        Picker("Sort by", selection: $recipeSort) {
                            ForEach(MealRecipeSort.allCases, id: \.self) { sort in
                                Text(sort.title).tag(sort)
                            }
                        }
                        .accessibilityIdentifier("Recipe sort")
                    }
                    if isLoadingRecipes {
                        ProgressView("Loading recipes")
                    } else if let recipeError {
                        Text(recipeError.localizedDescription).foregroundStyle(AppTheme.secondary)
                        Text("You can still save a meal name.").foregroundStyle(AppTheme.secondary)
                        Button("Retry recipes") { Task { await loadRecipes() } }
                    } else if filteredRecipes.isEmpty {
                        Text(selectedMealType == nil
                             ? "No matching recipes. You can save the meal name."
                             : "No matching recipes. Try another meal type or save the meal name.")
                            .foregroundStyle(AppTheme.secondary)
                    }
                    ForEach(filteredRecipes) { recipe in
                        Button {
                            draft.select(recipe)
                            nameIsFocused = false
                        } label: {
                            HStack(spacing: 12) {
                                if recipe.hasImage {
                                    RecipeThumbView(recipeID: recipe.id, apiClient: apiClient, size: 44)
                                        .accessibilityHidden(true)
                                }
                                if !recipe.hasImage { WarmIcon(symbol: "fork.knife") }
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(recipe.title).foregroundStyle(AppTheme.ink)
                                    Text(recipeDetails(recipe)).font(.subheadline).foregroundStyle(AppTheme.secondary)
                                }.fixedSize(horizontal: false, vertical: true)
                                Spacer(minLength: 0)
                                Image(systemName: draft.recipeID == recipe.id ? "checkmark" : "chevron.right")
                                    .foregroundStyle(draft.recipeID == recipe.id ? AppTheme.accent : AppTheme.secondary)
                                    .accessibilityHidden(true)
                            }
                            .frame(minHeight: 44)
                        }
                        .accessibilityLabel(recipe.title)
                        .accessibilityAddTraits(draft.recipeID == recipe.id ? .isSelected : [])
                    }
                    if canSave {
                        Button { draft.useNameOnly(); nameIsFocused = false } label: {
                            HStack {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text("Use “\(draft.name)” only")
                                    Text("No recipe").font(.subheadline).foregroundStyle(AppTheme.secondary)
                                }
                                Spacer()
                                if draft.recipeID == nil { Image(systemName: "checkmark") }
                            }.frame(minHeight: 44)
                        }
                        .disabled(!canSave)
                        .accessibilityLabel("Use name only")
                        .accessibilityAddTraits(draft.recipeID == nil ? .isSelected : [])
                    }
                }.listRowBackground(AppTheme.surface)
                if !meal.name.isEmpty || meal.recipeID != nil {
                    Section {
                        Button("Remove Meal", role: .destructive) { confirmRemoval = true }
                    }.listRowBackground(AppTheme.surface)
                }
            }
            .disabled(isSaving)
            .appListStyle()
            .navigationTitle(meal.name.isEmpty ? "Add \(meal.mealType.capitalized)" : "Edit \(meal.mealType.capitalized)")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() }.disabled(isSaving) }
                ToolbarItem(placement: .confirmationAction) {
                    if isSaving { ProgressView() }
                    else {
                        Button("Save") { Task { await save() } }.buttonStyle(AppCommitButtonStyle()).disabled(!canSave)
                    }
                }
            }
            .errorAlert($viewModel.actionError)
            .confirmationDialog("Remove this meal?", isPresented: $confirmRemoval) {
                Button("Remove Meal", role: .destructive) {
                    Task {
                        isSaving = true
                        let removed = await viewModel.deleteMeal(date: meal.date, mealType: meal.mealType)
                        isSaving = false
                        if removed { dismiss() }
                    }
                }
            }
            .interactiveDismissDisabled(isSaving)
            .task {
                nameIsFocused = true
                await loadRecipes()
            }
        }
    }

    private func save() async {
        guard canSave, !isSaving else { return }
        isSaving = true
        let saved = await viewModel.saveMeal(date: meal.date, mealType: meal.mealType,
                                             name: draft.name.trimmingCharacters(in: .whitespacesAndNewlines),
                                             recipeID: draft.recipeID)
        isSaving = false
        if saved { dismiss() }
    }

    private func loadRecipes() async {
        isLoadingRecipes = true
        recipeError = nil
        do { recipes = try await apiClient.fetchRecipes() }
        catch { recipeError = .from(error) }
        isLoadingRecipes = false
    }
}
