import Foundation

/// One part of Family Hub, ready for a small widget to draw. See ``HubWidgetSource``.
public nonisolated struct HubWidgetData: Codable, Equatable, Sendable {
    /// What a shared screen hides until it recognises someone.
    public enum Private: String, Codable, Sendable { case nothing, title, detail, everything }

    /// Facts that a widget draws as a picture, bar or ring.
    public struct Look: Codable, Equatable, Sendable {
        /// An SF Symbol for rows that mix several features.
        public var symbol: String?
        /// The event's calendar colour, as `RRGGBB`.
        public var colorHex: String?
        /// The picture of a bin.
        public var imageName: String?
        /// How full something is, from 0 to 1.
        public var level: Double?
        /// Days until something is due. Negative when it is overdue.
        public var days: Int?
        /// A second detail, such as how long the drive takes.
        public var note: String?
        /// Already on the shopping list.
        public var isListed: Bool?

        public init(symbol: String? = nil, colorHex: String? = nil, imageName: String? = nil, level: Double? = nil, days: Int? = nil, note: String? = nil, isListed: Bool? = nil) {
            self.symbol = symbol
            self.colorHex = colorHex
            self.imageName = imageName
            self.level = level
            self.days = days
            self.note = note
            self.isListed = isListed
        }
    }

    public struct Row: Codable, Equatable, Identifiable, Sendable {
        public let id: String
        public let title: String
        public let detail: String?
        public let isUrgent: Bool
        public let hides: Private
        /// The row becomes urgent at this time, for example when it is time to leave.
        public let urgentAfter: Date?
        /// The row is no longer true after this time.
        public let hideAfter: Date?
        /// A shopping item's version, so an old tick cannot overwrite a newer change.
        public let version: Int?
        /// How to draw the row, beyond its words. Missing from snapshots saved by older versions of the app.
        public let look: Look?

        public init(id: String, title: String, detail: String? = nil, isUrgent: Bool = false, hides: Private = .nothing,
                    urgentAfter: Date? = nil, hideAfter: Date? = nil, version: Int? = nil, look: Look? = nil) {
            self.id = id
            self.title = title
            self.detail = detail
            self.isUrgent = isUrgent
            self.hides = hides
            self.urgentAfter = urgentAfter
            self.hideAfter = hideAfter
            self.version = version
            self.look = look
        }

        public var isTitlePrivate: Bool { hides == .title || hides == .everything }
        public var isDetailPrivate: Bool { hides == .detail || hides == .everything }

        public func isUrgent(at date: Date) -> Bool { isUrgent || urgentAfter.map { $0 <= date } ?? false }
    }

    /// A widget draws three rows at most. The rest are counted.
    static let maxRows = 6

    public let headline: String?
    public let headlineIsPrivate: Bool
    /// What the headline is made of, largest first, such as bills by category.
    public let parts: [Int]?
    public let rows: [Row]
    /// Includes rows that were left out.
    public let total: Int
    public let emptyText: String
    /// Empty because something has to be set up first. Missing from older snapshots.
    public let needsSetup: Bool?
    public let capturedAt: Date
    /// After this the snapshot is wrong, not just old, so it must not be shown.
    public let validUntil: Date

    public init(headline: String? = nil, headlineIsPrivate: Bool = false, parts: [Int]? = nil, rows: [Row] = [], total: Int? = nil, emptyText: String,
                needsSetup: Bool? = nil, capturedAt: Date, validUntil: Date) {
        self.headline = headline
        self.headlineIsPrivate = headlineIsPrivate
        self.parts = parts
        self.rows = Array(rows.prefix(Self.maxRows))
        self.total = total ?? rows.count
        self.emptyText = emptyText
        self.needsSetup = needsSetup
        self.capturedAt = capturedAt
        self.validUntil = validUntil
    }

    public func rows(at date: Date) -> [Row] {
        rows.filter { $0.hideAfter.map { $0 > date } ?? true }
    }

    public func hiddenCount(at date: Date, shown: Int) -> Int {
        max(0, total - (rows.count - rows(at: date).count) - shown)
    }

    /// Times when the widget must be drawn again without new data.
    public func changes(after date: Date) -> [Date] {
        Set(rows.flatMap { [$0.urgentAfter, $0.hideAfter] }.compactMap { $0 }.filter { $0 > date && $0 < validUntil }).sorted()
    }

    /// Whether the widget would look the same, whenever each was captured.
    public func looksLike(_ other: HubWidgetData) -> Bool {
        rows == other.rows && total == other.total && headline == other.headline && parts == other.parts && emptyText == other.emptyText && needsSetup == other.needsSetup
    }

    /// The low stock that is on the shopping list.
    public var listedIDs: Set<String> { Set(rows.filter { $0.look?.isListed == true }.map(\.id)) }

    public func listing(rowID: String) -> HubWidgetData {
        let rows = rows.map { row in
            guard row.id == rowID else { return row }
            var look = row.look ?? Look()
            look.isListed = true
            return Row(id: row.id, title: row.title, detail: row.detail, isUrgent: row.isUrgent, hides: row.hides, urgentAfter: row.urgentAfter,
                       hideAfter: row.hideAfter, version: row.version, look: look)
        }
        return HubWidgetData(headline: headline, headlineIsPrivate: headlineIsPrivate, parts: parts, rows: rows, total: total,
                             emptyText: emptyText, needsSetup: needsSetup, capturedAt: capturedAt, validUntil: validUntil)
    }

    public func removing(rowID: String) -> HubWidgetData {
        guard rows.contains(where: { $0.id == rowID }) else { return self }
        return HubWidgetData(headline: headline, headlineIsPrivate: headlineIsPrivate, parts: parts, rows: rows.filter { $0.id != rowID }, total: total - 1,
                             emptyText: emptyText, needsSetup: needsSetup, capturedAt: capturedAt, validUntil: validUntil)
    }
}
