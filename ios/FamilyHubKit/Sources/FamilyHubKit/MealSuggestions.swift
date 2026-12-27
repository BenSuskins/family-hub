import Foundation

/// One meal on one day.
public nonisolated struct MealSlot: Hashable, Comparable, Identifiable, Sendable {
    public let date: String     // "YYYY-MM-DD"
    public let mealType: String // "breakfast" | "lunch" | "dinner"

    public init(date: String, mealType: String) {
        self.date = date
        self.mealType = mealType
    }

    public var id: String { "\(date)-\(mealType)" }

    public static let mealTypes = ["breakfast", "lunch", "dinner"]

    public static func < (left: MealSlot, right: MealSlot) -> Bool {
        if left.date != right.date { return left.date < right.date }
        return (mealTypes.firstIndex(of: left.mealType) ?? 0) < (mealTypes.firstIndex(of: right.mealType) ?? 0)
    }
}

/// Suggests recipes for the empty meals in a week, starting with the most planned.
public struct MealSuggester {
    /// The longest weeknight dinner, in minutes, counting preparation and cooking.
    public static let quickMinutes = 30

    public nonisolated struct Rules: Equatable, Sendable {
        /// Limits Monday to Thursday dinners to recipes known to be quick.
        public var isQuickOnWeeknights: Bool
        /// The fewest days between two uses of a recipe. A recipe is never suggested twice in one week.
        public var repeatDays: Int

        public init(isQuickOnWeeknights: Bool = true, repeatDays: Int = 14) {
            self.isQuickOnWeeknights = isQuickOnWeeknights
            self.repeatDays = repeatDays
        }
    }

    private let recipes: [Recipe]
    private let week: Set<String>
    private let rules: Rules
    private let calendar: Calendar
    private var plannedDates: [String: [String]] = [:]

    /// - Parameters:
    ///   - meals: Planned meals for the week, and for the days around it that `rules` looks at.
    ///   - week: The day keys of the week being filled.
    public init(recipes: [Recipe], meals: [MealPlan], week: [String], rules: Rules, calendar: Calendar = .current) {
        self.recipes = recipes.sorted { left, right in
            let leftCount = left.timesPlanned ?? 0
            let rightCount = right.timesPlanned ?? 0
            if leftCount != rightCount { return leftCount > rightCount }
            return left.title.localizedCaseInsensitiveCompare(right.title) == .orderedAscending
        }
        self.week = Set(week)
        self.rules = rules
        self.calendar = calendar
        let recipeIDsByTitle = Dictionary(recipes.map { ($0.title.lowercased(), $0.id) }, uniquingKeysWith: { first, _ in first })
        for meal in meals {
            // A meal typed by hand counts when it has the same name as a recipe.
            guard let recipeID = meal.recipeID ?? recipeIDsByTitle[meal.name.lowercased()] else { continue }
            plannedDates[recipeID, default: []].append(meal.date)
        }
    }

    /// The recipes that suit a meal, best first, leaving out those already picked for other meals.
    public func candidates(for slot: MealSlot, picks: [MealSlot: Recipe] = [:]) -> [Recipe] {
        let taken = Set(picks.filter { $0.key != slot }.map(\.value.id))
        return recipes.filter { recipe in
            recipe.mealType == slot.mealType && !taken.contains(recipe.id)
                && isQuickEnough(recipe, for: slot) && !isRepeat(recipe, on: slot.date)
        }
    }

    /// Fills the empty slots and keeps the picks already made. Slots with no suitable recipe stay empty.
    public func fill(_ slots: [MealSlot], keeping kept: [MealSlot: Recipe] = [:]) -> [MealSlot: Recipe] {
        var picks = kept
        // The hardest meals to fill choose first, so an easy one does not take their only recipe.
        var choiceCounts: [MealSlot: Int] = [:]
        for slot in slots where picks[slot] == nil { choiceCounts[slot] = candidates(for: slot).count }
        let empty = choiceCounts.sorted { left, right in
            if left.value != right.value { return left.value < right.value }
            return left.key < right.key
        }
        for (slot, _) in empty {
            picks[slot] = candidates(for: slot, picks: picks).first
        }
        return picks
    }

    /// The recipe after the current pick, going back to the best one at the end. Nil when there is no other.
    public func alternative(for slot: MealSlot, picks: [MealSlot: Recipe]) -> Recipe? {
        let choices = candidates(for: slot, picks: picks)
        guard let current = choices.firstIndex(where: { $0.id == picks[slot]?.id }) else { return choices.first }
        return choices.count > 1 ? choices[(current + 1) % choices.count] : nil
    }

    private func isQuickEnough(_ recipe: Recipe, for slot: MealSlot) -> Bool {
        guard rules.isQuickOnWeeknights, slot.mealType == "dinner", isWeeknight(slot.date) else { return true }
        guard let minutes = recipe.totalMinutes else { return false }
        return minutes <= Self.quickMinutes
    }

    private func isWeeknight(_ date: String) -> Bool {
        guard let day = APIDate.parse(date) else { return false }
        return (2...5).contains(calendar.component(.weekday, from: day))
    }

    private func isRepeat(_ recipe: Recipe, on date: String) -> Bool {
        (plannedDates[recipe.id] ?? []).contains { planned in
            if week.contains(planned) { return true }
            guard let left = APIDate.parse(planned), let right = APIDate.parse(date),
                  let days = calendar.dateComponents([.day], from: left, to: right).day else { return false }
            return abs(days) < rules.repeatDays
        }
    }
}

extension Recipe {
    /// Preparation plus cooking time. Nil when neither is set, or when one cannot be read.
    public nonisolated var totalMinutes: Int? {
        let times = [prepTime, cookTime].compactMap { $0 }.filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }
        let minutes = times.compactMap(Self.minutes)
        guard !minutes.isEmpty, minutes.count == times.count else { return nil }
        return minutes.reduce(0, +)
    }

    /// Reads times people type, such as "25 min", "1 hr 15 mins" or "45". A range counts as its longer time.
    nonisolated static func minutes(in text: String) -> Int? {
        let text = text.lowercased().trimmingCharacters(in: .whitespaces)
        if let minutes = Int(text) { return minutes }
        let pattern = #/(\d+(?:\.\d+)?)\s*(hours?|hrs?|h|minutes?|mins?|m)(?![a-z])/#
        let parts = text.matches(of: pattern).compactMap { match in
            Double(match.1).map { $0 * (match.2.hasPrefix("h") ? 60 : 1) }
        }
        return parts.isEmpty ? nil : Int(parts.reduce(0, +).rounded())
    }
}
