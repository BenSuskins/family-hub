import Foundation
import Observation
import FamilyHubKit

/// Suggests meals for the empty days of one week. Nothing is planned until `save()`.
@Observable
@MainActor
final class FillWeekViewModel: Identifiable {
    static let repeatOptions = [0, 14, 28]

    let weekDays: [Date]
    private(set) var state: ViewState<[MealSlot]> = .idle
    private(set) var picks: [MealSlot: Recipe] = [:]
    private(set) var skipped: Set<MealSlot> = []
    private(set) var isSaving = false
    var actionError: APIError?

    /// The meals to fill, remembered on this iPhone with the rules.
    private(set) var mealTypes: Set<String>
    private(set) var rules: MealSuggester.Rules

    private var recipes: [Recipe] = []
    private var meals: [MealPlan] = []
    private let apiClient: any APIClientProtocol
    private let defaults: UserDefaults
    private let today: String

    init(week: Date, apiClient: any APIClientProtocol, defaults: UserDefaults = .standard, today: Date = Date()) {
        weekDays = (0..<7).map { Calendar.current.adding(.day, value: $0, to: week) }
        self.apiClient = apiClient
        self.defaults = defaults
        self.today = APIDate.dayString(today)
        mealTypes = Set(defaults.stringArray(forKey: Key.mealTypes) ?? ["dinner"])
        rules = MealSuggester.Rules(
            isQuickOnWeeknights: defaults.object(forKey: Key.isQuick) as? Bool ?? true,
            repeatDays: defaults.object(forKey: Key.repeatDays) as? Int ?? 14
        )
    }

    private enum Key {
        static let mealTypes = "fillWeekMealTypes"
        static let isQuick = "fillWeekQuickOnWeeknights"
        static let repeatDays = "fillWeekRepeatDays"
    }

    /// Empty meals of the given types, leaving out days that have passed.
    static func emptySlots(days: [Date], meals: [MealPlan], mealTypes: Set<String>, today: String) -> [MealSlot] {
        let planned = Set(meals.map(\.id))
        return days.map(APIDate.dayString).filter { $0 >= today }.flatMap { day in
            MealSlot.mealTypes.filter(mealTypes.contains).map { MealSlot(date: day, mealType: $0) }
        }.filter { !planned.contains($0.id) }
    }

    var slots: [MealSlot] {
        guard case .loaded(let slots) = state else { return [] }
        return slots
    }

    func load() async {
        state = .loading
        do {
            async let recipes = apiClient.fetchRecipes()
            meals = try await fetchNearbyMeals()
            self.recipes = try await recipes
            refill(keepingPicks: false)
        } catch {
            guard !Task.isCancelled else { return }
            state = .failed(.from(error))
        }
    }

    /// The week itself and every week that the longest repeat rule can reach.
    private func fetchNearbyMeals() async throws -> [MealPlan] {
        let reach = ((Self.repeatOptions.max() ?? 0) + 6) / 7
        let start = weekDays[0]
        let client = apiClient
        return try await withThrowingTaskGroup(of: [MealPlan].self) { group in
            for offset in -reach...reach {
                let week = Calendar.current.adding(.day, value: offset * 7, to: start)
                group.addTask { try await client.fetchMeals(week: week, forceRefresh: offset == 0) }
            }
            return try await group.reduce(into: []) { $0 += $1 }
        }
    }

    // MARK: - Choices

    func toggle(mealType: String) {
        if mealTypes.remove(mealType) == nil { mealTypes.insert(mealType) }
        defaults.set(mealTypes.sorted(), forKey: Key.mealTypes)
        refill(keepingPicks: true)
    }

    func setQuickOnWeeknights(_ isQuick: Bool) {
        rules.isQuickOnWeeknights = isQuick
        defaults.set(isQuick, forKey: Key.isQuick)
        refill(keepingPicks: false)
    }

    func setRepeatDays(_ days: Int) {
        rules.repeatDays = days
        defaults.set(days, forKey: Key.repeatDays)
        refill(keepingPicks: false)
    }

    func swap(_ slot: MealSlot) {
        guard let recipe = suggester.alternative(for: slot, picks: picks) else { return }
        picks[slot] = recipe
    }

    func canSwap(_ slot: MealSlot) -> Bool { suggester.alternative(for: slot, picks: picks) != nil }

    func toggleSkip(_ slot: MealSlot) {
        if skipped.remove(slot) == nil { skipped.insert(slot) }
        refill(keepingPicks: true)
    }

    private var suggester: MealSuggester {
        MealSuggester(recipes: recipes, meals: meals, week: weekDays.map(APIDate.dayString), rules: rules)
    }

    private func refill(keepingPicks: Bool) {
        let slots = Self.emptySlots(days: weekDays, meals: meals, mealTypes: mealTypes, today: today)
        let open = slots.filter { !skipped.contains($0) }
        let kept = keepingPicks ? picks.filter { open.contains($0.key) } : [:]
        picks = suggester.fill(open, keeping: kept)
        state = .loaded(slots)
    }

    // MARK: - Saving

    /// Plans every pick and returns the meals it added. Returns nil if any could not be saved,
    /// and leaves only those still to save on screen.
    func save() async -> [MealPlan]? {
        guard !isSaving, !picks.isEmpty else { return nil }
        isSaving = true
        defer { isSaving = false }
        actionError = nil
        do {
            // Someone else may have planned a meal since this opened. Keep theirs.
            let current = try await apiClient.fetchMeals(week: weekDays[0], forceRefresh: true)
            let planned = Set(current.map(\.id))
            for (slot, recipe) in picks.sorted(by: { $0.key < $1.key }) where !planned.contains(slot.id) {
                let meal = try await apiClient.saveMeal(date: slot.date, mealType: slot.mealType, name: recipe.title, recipeID: recipe.id)
                added.append(meal)
                meals.append(meal)
                picks[slot] = nil
            }
            return added
        } catch {
            refill(keepingPicks: true)
            actionError = .from(error)
            return nil
        }
    }

    /// Everything saved while this was open, including before a failure.
    private(set) var added: [MealPlan] = []
}
