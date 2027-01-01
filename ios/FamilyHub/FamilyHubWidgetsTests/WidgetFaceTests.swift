import FamilyHubKit
import SwiftUI
import WidgetKit
import XCTest

/// Draws every widget at the sizes iPhones use and checks that nothing spills out of it.
///
/// Set `TEST_RUNNER_WIDGET_PICTURES` to a folder when running `xcodebuild test` to save the pictures.
final class WidgetFaceTests: XCTestCase {
    private struct Face {
        let name: String
        let family: WidgetFamily
        let background: AnyView
        let view: AnyView

        init(_ name: String, _ family: WidgetFamily = .systemSmall, background: some View, face: some View) {
            self.name = name
            self.family = family
            self.background = AnyView(background)
            self.view = AnyView(face)
        }

        init(_ name: String, _ family: WidgetFamily = .systemSmall, face: some View) {
            self.init(name, family, background: AppTheme.surface, face: face)
        }
    }

    private enum Phone: CaseIterable {
        /// The smallest is an iPhone SE with larger display zoom.
        case smallest, middle, largest

        func size(_ family: WidgetFamily) -> CGSize {
            if family == .accessoryCircular { return CGSize(width: 72, height: 72) }
            if family == .accessoryRectangular { return CGSize(width: 160, height: 72) }
            let (small, wide, tall): (CGFloat, CGFloat, CGFloat) = switch self {
            case .smallest: (141, 292, 311)
            case .middle: (158, 338, 354)
            case .largest: (170, 364, 382)
            }
            return CGSize(width: family == .systemSmall ? small : wide, height: family == .systemLarge ? tall : small)
        }
    }

    /// Dinners only show inside Meals.
    private static let sources = HubWidgetSource.allCases.filter { $0 != .dinners }

    /// Thursday 31 December 2026, 15:45 in London.
    private static let now = Date(timeIntervalSince1970: 1_798_731_900)

    private static func isAccessory(_ family: WidgetFamily) -> Bool { family == .accessoryCircular || family == .accessoryRectangular }
    private static func margin(_ family: WidgetFamily) -> CGFloat { isAccessory(family) ? 0 : 16 }

    // MARK: - Tests

    func testNothingSpillsOutOfItsWidget() async throws {
        for face in Self.everyday + Self.long + Self.quiet {
            for phone in Phone.allCases {
                for type in [DynamicTypeSize.large, .xxxLarge] {
                    let spill = try spill(face, on: phone, type: type)
                    XCTAssertLessThanOrEqual(spill.points, 1, "\(face.name) spills by \(spill.points) points at the \(spill.side) at the \(phone) size with \(type) text")
                }
            }
        }
    }

    /// With larger text the second lines go first, not the chores.
    func testSmallChoresShowsThreeChores() async throws {
        let entry = TodayEntry.sample(now: Self.now)
        for phone in [Phone.middle, .largest] {
            for type in [DynamicTypeSize.xSmall, .large, .xLarge, .xxLarge] {
                let marks = try marksOnTheLeft(Face("Chores", face: ChoresFace(entry: entry)), on: phone, type: type)
                XCTAssertEqual(marks, 4, "\(phone) with \(type) text")
            }
        }
    }

    func testSmallerPhonesKeepEveryWidgetReadable() async throws {
        try save(Self.everyday, "smallest", phone: .smallest)
        try save(Self.everyday, "large-text", type: .xxLarge)
        try save(Self.everyday, "largest-text", type: .xxxLarge)
        try save(Self.everyday, "smallest-text", type: .xSmall)
        try save(Self.long, "long")
        try save(Self.quiet, "quiet")
        try save(Self.quiet, "quiet-dark", scheme: .dark)
        try save(Self.quiet, "quiet-tinted", scheme: .dark, isFullColor: false)
        try save(Self.everyday, "everyday")
        try save(Self.everyday, "dark", scheme: .dark)
        try save(Self.everyday, "tinted", scheme: .dark, isFullColor: false)
    }

    // MARK: - Drawing

    private func render(_ view: some View, scale: CGFloat = 2) throws -> CGImage {
        let renderer = ImageRenderer(content: view)
        renderer.scale = scale
        return try XCTUnwrap(renderer.cgImage)
    }

    /// Which points the face draws on, with `around` points of space on every side of its room.
    private func ink(_ face: Face, on phone: Phone, type: DynamicTypeSize, around: CGFloat) throws -> (isDrawn: (_ row: Int, _ column: Int) -> Bool, width: Int, height: Int) {
        let size = phone.size(face.family), margin = Self.margin(face.family)
        let room = CGSize(width: size.width - 2 * margin, height: size.height - 2 * margin)
        let image = try render(face.view.foregroundStyle(AppTheme.ink).environment(\.widgetSurface, WidgetSurface(family: face.family))
            .dynamicTypeSize(type).frame(width: room.width, height: room.height).padding(around), scale: 1)
        let width = image.width, height = image.height
        var alpha = [UInt8](repeating: 0, count: width * height)
        try alpha.withUnsafeMutableBytes { bytes in
            let context = try XCTUnwrap(CGContext(data: bytes.baseAddress, width: width, height: height, bitsPerComponent: 8, bytesPerRow: width,
                                                  space: CGColorSpaceCreateDeviceGray(), bitmapInfo: CGImageAlphaInfo.alphaOnly.rawValue))
            context.draw(image, in: CGRect(x: 0, y: 0, width: width, height: height))
        }
        return ({ row, column in alpha[row * width + column] > 40 }, width, height)
    }

    /// How far, in points, the face draws outside the room that the system gives it.
    private func spill(_ face: Face, on phone: Phone, type: DynamicTypeSize) throws -> (side: String, points: CGFloat) {
        let around: CGFloat = 60
        let ink = try ink(face, on: phone, type: type, around: around)
        let rows = 0..<ink.height, columns = 0..<ink.width
        let usedRows = rows.filter { row in columns.contains { ink.isDrawn(row, $0) } }
        let usedColumns = columns.filter { column in rows.contains { ink.isDrawn($0, column) } }
        let top = try XCTUnwrap(usedRows.first, "\(face.name) drew nothing"), bottom = try XCTUnwrap(usedRows.last)
        let left = try XCTUnwrap(usedColumns.first), right = try XCTUnwrap(usedColumns.last)
        let sides = [("top", around - CGFloat(top)), ("bottom", CGFloat(bottom + 1 - ink.height) + around),
                     ("left", around - CGFloat(left)), ("right", CGFloat(right + 1 - ink.width) + around)]
        return try XCTUnwrap(sides.max { $0.1 < $1.1 })
    }

    /// Shapes down the left edge: the badge, then one circle for each row.
    private func marksOnTheLeft(_ face: Face, on phone: Phone, type: DynamicTypeSize) throws -> Int {
        let ink = try ink(face, on: phone, type: type, around: 0)
        let drawn = (0..<ink.height).map { row in (0..<16).contains { ink.isDrawn(row, $0) } }
        return zip([false] + drawn, drawn).filter { !$0 && $1 }.count
    }

    private func save(_ faces: [Face], _ name: String, phone: Phone = .middle, type: DynamicTypeSize = .large, scheme: ColorScheme = .light, isFullColor: Bool = true) throws {
        guard let folder = ProcessInfo.processInfo.environment["WIDGET_PICTURES"] else { return }
        let small = faces.filter { $0.family == .systemSmall || Self.isAccessory($0.family) }, wide = faces.filter { !small.map(\.name).contains($0.name) }
        for (part, items, columns) in [("small", small, 4), ("wide", wide, 2)] where !items.isEmpty {
            let rows = stride(from: 0, to: items.count, by: columns).map { Array(items[$0..<min($0 + columns, items.count)]) }
            let sheet = VStack(alignment: .leading, spacing: 20) {
                ForEach(Array(rows.enumerated()), id: \.offset) { _, row in
                    HStack(alignment: .top, spacing: 20) {
                        ForEach(row, id: \.name) { face in
                            VStack(spacing: 4) {
                                self.widget(face, phone: phone, isFullColor: isFullColor)
                                Text(face.name).font(.caption)
                            }
                            .dynamicTypeSize(type)
                        }
                    }
                }
            }
            .padding(24)
            .background(isFullColor ? Color(light: 0xddd5c5, dark: 0x11110e) : Color(light: 0x3f5a48, dark: 0x3f5a48))
            .environment(\.colorScheme, scheme)
            let image = try render(sheet)
            try XCTUnwrap(UIImage(cgImage: image).jpegData(compressionQuality: 0.75)).write(to: URL(filePath: folder).appending(path: "\(name)-\(part).jpg"))
        }
    }

    private func widget(_ face: Face, phone: Phone, isFullColor: Bool) -> some View {
        let size = phone.size(face.family), isAccessory = Self.isAccessory(face.family)
        return face.view
            .foregroundStyle(isAccessory ? Color.primary : AppTheme.ink)
            .padding(Self.margin(face.family))
            .frame(width: size.width, height: size.height)
            .background { if isFullColor && !isAccessory { face.background } else { Color.primary.opacity(0.14) } }
            .clipShape(RoundedRectangle(cornerRadius: isAccessory ? 12 : 26, style: .continuous))
            .grayscale(isFullColor ? 0 : 1)
            .environment(\.widgetSurface, WidgetSurface(family: face.family, isFullColor: isFullColor, hasBackground: isFullColor))
    }

    // MARK: - Faces

    private static func hub(_ name: String, _ entry: HubEntry, _ family: WidgetFamily = .systemSmall) -> Face {
        Face(name, family, background: HubBackground(entry: entry), face: HubFace(entry: entry))
    }

    private static func goals(_ name: String, _ entry: GoalsEntry, _ family: WidgetFamily = .systemSmall) -> Face {
        Face(name, family, background: GoalsBackground(entry: entry).environment(\.widgetSurface, WidgetSurface(family: family)), face: GoalsFace(entry: entry))
    }

    private static func rightNow(_ name: String, _ entry: RightNowEntry, _ family: WidgetFamily = .systemSmall) -> Face {
        Face(name, family, background: RightNowBackground(entry: entry).environment(\.widgetSurface, WidgetSurface(family: family)), face: RightNowFace(entry: entry))
    }

    /// Right now through the day, in both sizes.
    private static func rightNow(_ prefix: String, _ entry: RightNowEntry, _ times: [(String, Date)]) -> [Face] {
        times.flatMap { name, date in
            [rightNow("\(prefix)Right now, \(name)", entry.at(date)), rightNow("\(prefix)Right now, \(name), medium", entry.at(date), .systemMedium)]
        }
    }

    private static func day(_ entry: TodayEntry, prefix: String = "") -> [Face] {
        [Face(prefix + "Today", face: TodayFace(entry: entry)),
         Face(prefix + "Up next", background: UpNextBackground(entry: entry), face: UpNextFace(entry: entry)),
         Face(prefix + "Meals", background: TonightBackground(entry: entry), face: TonightFace(entry: entry)),
         Face(prefix + "Chores", background: ChoresBackground(entry: entry), face: ChoresFace(entry: entry)),
         Face(prefix + "Up next, Lock Screen", .accessoryRectangular, face: UpNextFace(entry: entry)),
         Face(prefix + "Chores, Lock Screen", .accessoryCircular, face: ChoresFace(entry: entry)),
         Face(prefix + "Today, medium", .systemMedium, face: TodayFace(entry: entry)),
         Face(prefix + "Chores, medium", .systemMedium, background: ChoresBackground(entry: entry), face: ChoresFace(entry: entry)),
         Face(prefix + "Meals, medium", .systemMedium, background: MealsBackground(entry: entry).environment(\.widgetSurface, WidgetSurface(family: .systemMedium)), face: MealPlanFace(entry: entry)),
         Face(prefix + "Meals, large", .systemLarge, background: WeekBackground(photo: entry.photo), face: WeekFace(entry: entry)),
         Face(prefix + "Today, large", .systemLarge, face: TodayFace(entry: entry))]
    }

    /// What most days look like.
    private static var everyday: [Face] {
        let goal = GoalsEntry.sample(now: now)
        let trip = HubEntry.sample(.leaveBy, now: now)
        let noPhoto = TodayEntry.sample(now: now)
        let stock = HubEntry.sample(.lowStock, now: now)
        let listed = HubEntry(date: now, source: .lowStock, data: stock.data?.listing(rowID: "a"), status: .ok)
        let trains = HubEntry.sample(.trains, now: now), changing = RightNowEntry.sample(now: now, photo: photo)
        let hour = { (hour: Double) in now.addingTimeInterval((hour - 15.75) * 3600) }
        let commute = RightNowEntry(date: now, now: RightNow(day: changing.now.day, trains: trains.data), day: changing.day)
        let evening = RightNowEntry(date: now, now: RightNow(day: changing.now.day, bins: changing.now.bins, tomorrow: HubEntry.sample(.tomorrow, now: now).data), day: changing.day)
        let quiet = RightNowEntry(date: now, now: RightNow(day: TodayWidgetData.blank(at: now)), day: TodayEntry(date: now, data: .blank(at: now), status: .ok))
        var faces = day(.sample(now: now, photo: photo))
        faces += sources.map { hub($0.title, .sample($0, now: now)) }
        faces += [
            hub("Low stock, one added", listed),
            hub("Leave now", trip.at(now.addingTimeInterval(35 * 60))),
            hub("Leave by, Lock Screen", trip, .accessoryRectangular),
            goals("Goals", goal), goals("Goals, medium", goal, .systemMedium), goals("Goals, Lock Screen", goal, .accessoryCircular),
            Face("Meals, no photo", background: TonightBackground(entry: noPhoto), face: TonightFace(entry: noPhoto)),
            Face("Meals, medium, no photo", .systemMedium, face: MealPlanFace(entry: noPhoto)),
        ]
        faces += rightNow("", changing, [("before a trip", now), ("leaving", hour(16.4)), ("dinner", hour(17.5))])
        faces += rightNow("", commute, [("commute", hour(14))])
        faces += rightNow("", evening, [("bin night", hour(20.5)), ("late", hour(21.5)), ("chore", hour(10))])
        return faces + rightNow("", quiet, [("clear", now)])
    }

    /// Long names, big numbers and old snapshots.
    private static var long: [Face] {
        let words = "Slow-roasted shoulder of lamb with rosemary potatoes and greens"
        func event(_ id: String) -> TodayWidgetData.Item {
            .init(id: id, kind: .event, title: words, subtitle: words, colorHex: "FACC15", eventStart: now.addingTimeInterval(600), eventEnd: now.addingTimeInterval(7200), isAllDay: false)
        }
        func chore(_ id: String) -> TodayWidgetData.Item {
            .init(id: id, kind: .chore, title: words, isOverdue: true, choreID: id, assignee: "Bartholomew", overdueSince: "Wednesday", initials: "WM")
        }
        let data = TodayWidgetData(items: [], choreItems: ["a", "b", "c", "d"].map(chore), eventItems: ["e", "f", "g"].map(event), totalItemCount: 70, overdueCount: 128,
                                   dueTodayCount: 10, eventCount: 3, meals: [.init(slot: .breakfast, name: words), .init(slot: .lunch, name: words), .init(slot: .dinner, name: words)],
                                   capturedAt: now)
        let dinners = (0..<6).map { HubWidgetData.Row(id: "\($0)", title: words, look: .init(days: $0)) }
        let week = HubWidgetData(rows: dinners, emptyText: "", capturedAt: now, validUntil: .distantFuture)
        let entry = TodayEntry(date: now, data: data, status: .cached, failedChoreID: "a", pendingChoreID: "b", photo: photo, week: week)
        let hubs = sources.map { source in
            let rows = (0..<6).map { index in
                HubWidgetData.Row(id: "\(index)", title: source == .trains ? "00:00" : words, detail: source == .bins ? "Wednesday" : words, isUrgent: index == 0, hides: source == .tomorrow ? .title : .nothing,
                                  urgentAfter: now.addingTimeInterval(59 * 60), version: 1,
                                  look: .init(colorHex: "FACC15", imageName: ["BinGrey", "BinMixedRecycling", "BinFoodCaddy", "BinGarden"][index % 4], level: 0.15, days: -128, note: words))
            }
            let data = HubWidgetData(headline: source == .trains ? "ECR to VIC" : source == .bills ? "£12,345.67" : nil, parts: [9, 8, 7, 6, 5, 4], rows: rows, total: 128, emptyText: "",
                                     capturedAt: now, validUntil: .distantFuture)
            return hub("Long \(source.title)", HubEntry(date: now, source: source, data: data, status: .cached))
        }
        let goal = GoalsEntry(date: now, data: GoalsWidgetData(items: ["a", "b", "c"].map {
            .init(id: $0, periodID: $0, title: words, progress: "1,250 of 12,500 pages read", fraction: 0.99, action: .addOne, periodEnd: .distantFuture, flower: "lupin")
        }, hasGoals: true, capturedAt: now), status: .cached)
        let changing = RightNowEntry(date: now, now: RightNow(day: data, leaveBy: HubEntry.sample(.leaveBy, now: now).data, bins: HubEntry.sample(.bins, now: now).data), day: entry)
        var faces = day(entry, prefix: "Long ") + hubs
        faces += rightNow("Long ", changing, [("trip", now), ("dinner", now.addingTimeInterval(9000)), ("chore", now.addingTimeInterval(-6 * 3600))])
        return faces + [goals("Long Goals", goal), goals("Long Goals, medium", goal, .systemMedium)]
    }

    /// Nothing to show, one thing to show, and no way to know.
    private static var quiet: [Face] {
        let clear = TodayEntry(date: now, data: .blank(at: now), status: .ok)
        let one = TodayEntry(date: now, data: TodayWidgetData(items: [.init(id: "c", kind: .chore, title: "Water the plants", choreID: "c")], totalItemCount: 1, overdueCount: 0, dueTodayCount: 1,
                                                              eventCount: 0, meals: [.init(slot: .dinner, name: "Curry")], capturedAt: now), status: .ok)
        let unknown = TodayEntry(date: now, data: .blank(at: now), status: .unavailable)
        let empty: [HubWidgetSource: String] = [.bins: "No bin days coming up", .upkeep: "Nothing due this month", .leaveBy: "Nowhere to be today", .trains: "Shows when you commute",
                                                .tomorrow: "Nothing planned yet", .lowStock: "Nothing is running low", .shopping: "Nothing to buy", .bills: "No bills yet"]
        let hubs = sources.map { source in
            hub("No \(source.title)", HubEntry(date: now, source: source, data: HubWidgetData(emptyText: empty[source] ?? "", capturedAt: now, validUntil: .distantFuture), status: .ok))
        }
        let noHome = HubWidgetData(emptyText: "Add your home address", needsSetup: true, capturedAt: now, validUntil: .distantFuture)
        let evening = clear.at(now.addingTimeInterval(4 * 3600), kind: WidgetKind.upNext)
        let noDates = HubWidgetData(headline: "£45", parts: [4500], emptyText: "Add due dates to see what is next", capturedAt: now, validUntil: .distantFuture)
        return day(clear, prefix: "Clear ") + day(one, prefix: "One ") + day(unknown, prefix: "Unknown ") + hubs + [
            hub("Leave by, no address", HubEntry(date: now, source: .leaveBy, data: noHome, status: .ok)),
            Face("Clear Up next, evening", background: UpNextBackground(entry: evening), face: UpNextFace(entry: evening)),
            hub("Bills without dates", HubEntry(date: now, source: .bills, data: noDates, status: .ok)),
            hub("Signed out", HubEntry(date: now, source: .shopping, data: nil, status: .signedOut)),
            goals("No goals", GoalsEntry(date: now, data: GoalsWidgetData(capturedAt: now), status: .ok)),
            goals("Every goal hit", GoalsEntry(date: now, data: GoalsWidgetData(hasGoals: true, capturedAt: now), status: .ok)),
            goals("No goals, medium", GoalsEntry(date: now, data: GoalsWidgetData(hasGoals: true, capturedAt: now), status: .ok), .systemMedium),
        ]
    }

    /// Stands in for a recipe photo: light at the top, where text would be hardest to read.
    private static let photo: Data? = {
        UIGraphicsImageRenderer(size: CGSize(width: 480, height: 360)).jpegData(withCompressionQuality: 0.8) { context in
            UIColor(red: 0.86, green: 0.82, blue: 0.74, alpha: 1).setFill()
            context.fill(CGRect(x: 0, y: 0, width: 480, height: 360))
            UIColor.white.setFill()
            context.cgContext.fillEllipse(in: CGRect(x: 90, y: 30, width: 300, height: 300))
            UIColor(red: 0.75, green: 0.42, blue: 0.2, alpha: 1).setFill()
            context.cgContext.fillEllipse(in: CGRect(x: 130, y: 70, width: 220, height: 220))
        }
    }()
}
