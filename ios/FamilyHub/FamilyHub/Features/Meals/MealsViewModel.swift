import Foundation
import Observation
import FamilyHubKit

@Observable
@MainActor
final class MealsViewModel {
    var actionError: APIError?
    var state: ViewState<[MealPlan]> = .idle
    private(set) var refreshError: APIError?
    private(set) var snapshotMetadata: SnapshotMetadata?
    private(set) var mealWeekStart: MealWeekday = .friday
    var currentWeek: Date = MealWeekday.friday.weekStart(containing: Date())
    private(set) var selectedDay: Date = Date()

    var weekDays: [Date] {
        (0..<7).compactMap { Calendar.current.date(byAdding: .day, value: $0, to: currentWeek) }
    }

    private var loadedWeeks: [Date: (meals: [MealPlan], metadata: SnapshotMetadata?)] = [:]
    private var loadIdentifier = UUID()
    private let apiClient: any APIClientProtocol

    init(apiClient: any APIClientProtocol) {
        self.apiClient = apiClient
    }

    func load(forceRefresh: Bool = false) async {
        let identifier = UUID()
        loadIdentifier = identifier
        do {
            let settings = try await apiClient.fetchSettings()
            guard !Task.isCancelled, loadIdentifier == identifier else { return }
            if settings.mealWeekStart != mealWeekStart {
                mealWeekStart = settings.mealWeekStart
                loadedWeeks.removeAll()
                displayWeek(mealWeekStart.weekStart(containing: selectedDay), invalidatingLoad: false)
            }
        } catch {
            guard !Task.isCancelled, loadIdentifier == identifier else { return }
        }
        let week = currentWeek
        if case .loaded = state {} else { state = .loading }
        refreshError = nil
        do {
            let meals = try await apiClient.fetchMeals(week: week, forceRefresh: forceRefresh)
            guard !Task.isCancelled, loadIdentifier == identifier, week == currentWeek else { return }
            let metadata = await apiClient.snapshotMetadata(for: "meals-\(APIDate.dayString(week))")
            guard !Task.isCancelled, loadIdentifier == identifier, week == currentWeek else { return }
            loadedWeeks[week] = (meals, metadata)
            snapshotMetadata = metadata
            state = .loaded(meals)
        }
        catch {
            guard !Task.isCancelled, loadIdentifier == identifier, week == currentWeek else { return }
            let apiError = APIError.from(error)
            refreshError = apiError
            if case .loading = state { state = .failed(apiError) }
        }
    }

    func selectDay(_ date: Date) async {
        selectedDay = date
        let week = mealWeekStart.weekStart(containing: date)
        guard !Calendar.current.isDate(week, inSameDayAs: currentWeek) else { return }
        displayWeek(week)
        await load()
    }

    func nextWeek() {
        displayWeek(Calendar.current.adding(.day, value: 7, to: currentWeek))
        selectedDay = currentWeek
        Task { await load() }
    }

    func previousWeek() {
        displayWeek(Calendar.current.adding(.day, value: -7, to: currentWeek))
        selectedDay = weekDays.last ?? currentWeek
        Task { await load() }
    }

    func goToCurrentWeek() {
        let week = mealWeekStart.weekStart(containing: Date())
        if week != currentWeek { displayWeek(week) }
        selectedDay = Date()
        Task { await load() }
    }

    private func displayWeek(_ week: Date, invalidatingLoad: Bool = true) {
        if week != currentWeek { filledMeals = [] }
        currentWeek = week
        if invalidatingLoad { loadIdentifier = UUID() }
        refreshError = nil
        snapshotMetadata = loadedWeeks[week]?.metadata
        if let cached = loadedWeeks[week] {
            state = .loaded(cached.meals)
        } else {
            state = .loading
        }
    }

    func saveMeal(date: String, mealType: String, name: String, recipeID: String? = nil) async -> Bool {
        actionError = nil
        do {
            _ = try await apiClient.saveMeal(date: date, mealType: mealType, name: name, recipeID: recipeID)
            WidgetPublisher.mealsChanged()
            await load()
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

    /// Meals from the last "Fill my week", so they can be undone together.
    private(set) var filledMeals: [MealPlan] = []

    /// Dinners in the shown week that are still to plan. Nil until the week has loaded.
    var dinnersToPlan: Int? { emptyMeals(["dinner"])?.count }

    var hasEmptyMeals: Bool { emptyMeals(Set(MealSlot.mealTypes))?.isEmpty == false }

    private func emptyMeals(_ mealTypes: Set<String>) -> [MealSlot]? {
        guard case .loaded(let meals) = state else { return nil }
        return FillWeekViewModel.emptySlots(days: weekDays, meals: meals, mealTypes: mealTypes, today: APIDate.dayString(Date()))
    }

    func finishFilling(_ meals: [MealPlan]) async {
        guard !meals.isEmpty else { return }
        filledMeals = meals
        WidgetPublisher.mealsChanged()
        await load()
    }

    /// Removes the filled meals, except any that have been changed since.
    func undoFill() async {
        actionError = nil
        do {
            let current = try await apiClient.fetchMeals(week: currentWeek, forceRefresh: true)
            for meal in filledMeals {
                if current.contains(where: { $0.id == meal.id && $0.recipeID == meal.recipeID }) {
                    try await apiClient.deleteMeal(date: meal.date, mealType: meal.mealType)
                }
                filledMeals.removeAll { $0.id == meal.id }
            }
        } catch {
            actionError = .from(error)
        }
        WidgetPublisher.mealsChanged()
        await load()
    }

    func deleteMeal(date: String, mealType: String) async -> Bool {
        actionError = nil
        do {
            try await apiClient.deleteMeal(date: date, mealType: mealType)
            WidgetPublisher.mealsChanged()
            await load()
            return true
        } catch {
            actionError = .from(error)
            return false
        }
    }

}
