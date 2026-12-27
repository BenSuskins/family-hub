/// Where each month sits in the scrolling month view. Every position comes from the
/// row height, so months cannot overlap while a pinch resizes them.
public struct CalendarMonthsLayout: Equatable, Sendable {
    public let weekCounts: [Int]
    public let titleHeight: Double
    public let rowHeight: Double
    public let spacing: Double

    public init(weekCounts: [Int], titleHeight: Double, rowHeight: Double, spacing: Double) {
        self.weekCounts = weekCounts
        self.titleHeight = titleHeight
        self.rowHeight = rowHeight
        self.spacing = spacing
    }

    public var totalHeight: Double { top(of: weekCounts.count) }

    public func height(of index: Int) -> Double {
        titleHeight + Double(weekCounts[index]) * rowHeight
    }

    public func top(of index: Int) -> Double {
        Double(weekCounts[..<index].reduce(0, +)) * rowHeight + Double(index) * (titleHeight + spacing)
    }

    /// The month at a height, counting the space below a month as part of it.
    public func index(at offset: Double) -> Int {
        var bottom = 0.0
        for index in weekCounts.indices {
            bottom += height(of: index) + spacing
            if offset < bottom { return index }
        }
        return max(0, weekCounts.count - 1)
    }

    /// Where the same point of the same week sits after the rows change to another height.
    public func offset(_ offset: Double, withRowHeight newRowHeight: Double) -> Double {
        guard !weekCounts.isEmpty else { return offset }
        let index = index(at: offset)
        let resized = CalendarMonthsLayout(weekCounts: weekCounts, titleHeight: titleHeight,
                                           rowHeight: newRowHeight, spacing: spacing)
        let insideRows = min(max(0, offset - top(of: index) - titleHeight), Double(weekCounts[index]) * rowHeight)
        let outsideRows = offset - top(of: index) - insideRows
        return resized.top(of: index) + outsideRows + insideRows * newRowHeight / rowHeight
    }
}
