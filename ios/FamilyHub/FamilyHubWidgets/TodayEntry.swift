import Foundation
import WidgetKit
import FamilyHubKit

struct TodayEntry: TimelineEntry {
    enum Status: Equatable {
        /// Real data, either fresh from the server or recently published by
        /// the app.
        case ok
        /// Real data, but older than the refresh window: the server could not
        /// be reached this time.
        case cached
        /// No server URL or API token in the app group — the app has not been
        /// set up, or someone signed out.
        case signedOut
        /// The server is unreachable and there is nothing cached to fall back
        /// on. Distinct from `ok` with an empty day: "we don't know" must never
        /// be drawn as "nothing on".
        case unavailable
    }

    let date: Date
    let data: TodayWidgetData
    let status: Status
    let failedChoreID: String?
    let pendingChoreID: String?
    /// Tonight's dinner, for the widgets that show it.
    let photo: Data?
    /// The next few dinners, for the large Meals widget.
    let week: HubWidgetData?
    let relevance: TimelineEntryRelevance?

    init(date: Date, data: TodayWidgetData, status: Status, failedChoreID: String? = nil, pendingChoreID: String? = nil, photo: Data? = nil, week: HubWidgetData? = nil,
         relevance: TimelineEntryRelevance? = nil) {
        self.date = date
        self.data = data
        self.status = status
        self.failedChoreID = failedChoreID
        self.pendingChoreID = pendingChoreID
        self.photo = photo
        self.week = week
        self.relevance = relevance
    }

    func at(_ date: Date, kind: String) -> TodayEntry {
        TodayEntry(date: date, data: data, status: status, failedChoreID: failedChoreID, pendingChoreID: pendingChoreID, photo: photo, week: week,
                   relevance: hasData ? TimelineEntryRelevance(data.windows(for: kind, on: date), at: date) : nil)
    }

    /// Yesterday's plan must not pass for today's.
    func expired(at date: Date) -> TodayEntry {
        TodayEntry(date: date, data: .blank(at: date), status: .unavailable)
    }

    var hasData: Bool {
        switch status {
        case .ok, .cached:             return true
        case .signedOut, .unavailable: return false
        }
    }

    var nextEvent: TodayWidgetData.Item? {
        hasData ? data.nextTimedEvent(after: date) : nil
    }

    var chores: [TodayWidgetData.Item] {
        hasData ? data.chores : []
    }

    /// When to ask WidgetKit to come back.
    ///
    /// The budget is only a few dozen refreshes a day, so idle and broken
    /// states back off hard. What actually keeps the widget feeling live is the
    /// app reloading timelines directly whenever a chore changes; these
    /// intervals are the safety net for when the app isn't opened at all.
    var nextRefresh: Date {
        let minutes: Double
        switch status {
        case .ok where !data.isClear: minutes = 30
        case .ok:                     minutes = 120
        case .cached, .unavailable:   minutes = 60
        case .signedOut:              minutes = 240
        }
        return date.addingTimeInterval(minutes * 60)
    }
}
