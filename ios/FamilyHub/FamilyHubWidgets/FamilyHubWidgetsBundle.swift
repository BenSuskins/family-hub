import SwiftUI
import WidgetKit

@main
struct FamilyHubWidgetsBundle: WidgetBundle {
    var body: some Widget {
        RightNowWidget()
        TodayWidget()
        TonightWidget()
        MealPlanWidget()
        UpNextWidget()
        ChoresWidget()
        GoalsWidget()
        HubWidgetsBundle().body
    }
}

/// Kept apart because one bundle takes ten widgets at most.
struct HubWidgetsBundle: WidgetBundle {
    var body: some Widget {
        TomorrowWidget()
        BinsWidget()
        LeaveByWidget()
        TrainsWidget()
        ShoppingWidget()
        LowStockWidget()
        UpkeepWidget()
        BillsWidget()
    }
}
