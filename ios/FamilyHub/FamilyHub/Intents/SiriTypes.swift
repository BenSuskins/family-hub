import AppIntents

nonisolated enum SiriMealType: String, AppEnum {
    case breakfast, lunch, dinner
    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Meal" }
    static var caseDisplayRepresentations: [Self: DisplayRepresentation] {
        [.breakfast: "Breakfast", .lunch: "Lunch", .dinner: "Dinner"]
    }
}

nonisolated enum SiriQuestionType: String, AppEnum {
    case today, bins, leave, chores, lowStock
    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Question" }
    /// Siri matches these words, so each says the whole question.
    static var caseDisplayRepresentations: [Self: DisplayRepresentation] {
        [
            .today: DisplayRepresentation(title: "What's the plan today", synonyms: ["What's on today", "What's happening today"]),
            .bins: DisplayRepresentation(title: "Which bins go out", synonyms: ["What bins go out", "When are the bins", "Which bin is it"]),
            .leave: DisplayRepresentation(title: "When do I need to leave", synonyms: ["When should I leave", "What time do I leave"]),
            .chores: DisplayRepresentation(title: "What are my chores", synonyms: ["Read my chores"]),
            .lowStock: DisplayRepresentation(title: "What's low in stock", synonyms: ["Read low stock", "What are we running low on"]),
        ]
    }
}

nonisolated enum SiriStockOperation: String, AppEnum {
    case setCount, addCount, subtractCount, setPercentage
    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Stock change" }
    static var caseDisplayRepresentations: [Self: DisplayRepresentation] {
        [.setCount: "Set count", .addCount: "Add count", .subtractCount: "Subtract count", .setPercentage: "Set percentage"]
    }
}

nonisolated enum SiriTrackingMode: String, AppEnum {
    case count, level
    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Stock measurement" }
    static var caseDisplayRepresentations: [Self: DisplayRepresentation] { [.count: "Whole-item count", .level: "Percentage"] }
}

nonisolated enum SiriInventoryRead: String, AppEnum {
    case item, area
    static var typeDisplayRepresentation: TypeDisplayRepresentation { "Inventory query" }
    static var caseDisplayRepresentations: [Self: DisplayRepresentation] { [.item: "One item", .area: "A storage area"] }
}
