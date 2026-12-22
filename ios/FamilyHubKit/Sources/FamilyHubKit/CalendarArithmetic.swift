import Foundation

/// Foundation returns optionals here because a calendar can be asked for a
/// component it does not have. The apps only ask for days, weeks, months and
/// years, so each fallback exists to keep a view alive rather than to be seen.
nonisolated extension Calendar {
    public func interval(of component: Component, containing date: Date) -> DateInterval {
        dateInterval(of: component, for: date) ?? DateInterval(start: date, duration: 0)
    }

    public func adding(_ component: Component, value: Int, to date: Date) -> Date {
        self.date(byAdding: component, value: value, to: date) ?? date
    }

    public func numberOfDaysInMonth(containing date: Date) -> Int {
        range(of: .day, in: .month, for: date)?.count ?? 0
    }
}
