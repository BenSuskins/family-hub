import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

// The parts every widget is built from. docs/DESIGN.md explains the rules behind them.

enum WidgetText {
    /// The one big fact: a time, a date or an amount. Each widget has at most one.
    static let fact = Font.system(.largeTitle, design: .rounded, weight: .bold)
    /// The number of things in a list.
    static let count = Font.system(.title, design: .rounded, weight: .bold)
    static let headline = Font.headline.weight(.bold)
    static let title = Font.subheadline.weight(.semibold)
    static let row = Font.footnote.weight(.medium)
    static let label = Font.caption.weight(.semibold)
    static let detail = Font.caption
    static let rowDetail = Font.caption2
}

/// What the widget was placed on. Read once at the top, so tests can draw every case.
struct WidgetSurface: Equatable {
    var family: WidgetFamily
    /// False on tinted, clear and Lock Screen widgets, which draw every colour as one shade.
    var isFullColor = true
    /// False where the system removes the background, such as StandBy.
    var hasBackground = true
}

private extension WidgetFamily {
    var isOnLockScreen: Bool { [.accessoryCircular, .accessoryRectangular, .accessoryInline].contains(self) }
}

extension EnvironmentValues {
    @Entry var widgetSurface = WidgetSurface(family: .systemSmall)
}

struct WidgetSurfaceReader<Content: View>: View {
    @Environment(\.widgetFamily) private var family
    @Environment(\.widgetRenderingMode) private var renderingMode
    @Environment(\.showsWidgetContainerBackground) private var hasBackground
    @ViewBuilder let content: Content

    var body: some View {
        content
            .foregroundStyle(family.isOnLockScreen ? Color.primary : AppTheme.ink)
            .environment(\.widgetSurface, WidgetSurface(family: family, isFullColor: renderingMode == .fullColor, hasBackground: hasBackground))
            // The whole Text Size slider. A widget cannot grow, so the accessibility sizes past it stop here.
            .dynamicTypeSize(...DynamicTypeSize.xxxLarge)
    }
}

extension WidgetConfiguration {
    func familyHubWidget(_ name: String, _ description: String, _ families: [WidgetFamily]) -> some WidgetConfiguration {
        configurationDisplayName(name).description(description).supportedFamilies(families)
    }
}

/// Pictures live in the widget's own bundle, which is not the main one in tests.
enum WidgetPictures {
    private final class Token {}
    static let bundle = Bundle(for: Token.self)
}

// MARK: - Headings

/// Names the widget in a few words. The icon alone may mean nothing to a guest reading a shared screen.
struct WidgetLabel: View {
    let text: String
    let symbol: String
    var tint = AppTheme.accent
    /// Set when the server was out of reach, so older facts carry their time.
    var savedAt: Date?

    var body: some View {
        ViewThatFits(in: .horizontal) {
            line(showsSymbol: true, showsTime: true)
            line(showsSymbol: false, showsTime: true)
            line(showsSymbol: false, showsTime: false)
        }
        .font(WidgetText.label)
        .foregroundStyle(tint)
        .lineLimit(1)
        .widgetAccentable()
    }

    /// The words matter most. Where the saved time has no room, its clock still says the facts are older.
    private func line(showsSymbol: Bool, showsTime: Bool) -> some View {
        HStack(spacing: 4) {
            if showsSymbol { Image(systemName: symbol).accessibilityHidden(true) }
            Text(text).minimumScaleFactor(0.8).layoutPriority(1)
            Spacer(minLength: 0)
            if let savedAt { SavedAt(date: savedAt, tint: tint == AppTheme.accent ? AppTheme.secondary : tint, showsTime: showsTime) }
        }
    }
}

struct SavedAt: View {
    let date: Date
    var tint = AppTheme.secondary
    var showsTime = true

    var body: some View {
        HStack(spacing: 2) {
            Image(systemName: "clock")
            if showsTime { Text(date, style: .time) }
        }
        .font(.caption2)
        .foregroundStyle(tint)
        .lineLimit(1)
        .fixedSize()
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Saved at \(date.formatted(date: .omitted, time: .shortened))")
    }
}

/// An icon and a count above a list, as in Reminders.
struct WidgetListHeading: View {
    let name: String
    let symbol: String
    let count: Int
    var tint = AppTheme.accent
    var savedAt: Date?

    var body: some View {
        ViewThatFits(in: .horizontal) {
            line(showsBadge: true)
            line(showsBadge: false)
            line(showsBadge: false, shrinksCount: true)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(name), \(count)")
    }

    /// The count matters more than the icon, so it keeps its room.
    private func line(showsBadge: Bool, shrinksCount: Bool = false) -> some View {
        HStack(spacing: 4) {
            if showsBadge { WidgetBadge(symbol: symbol, tint: tint) }
            Spacer(minLength: 0)
            if let savedAt { SavedAt(date: savedAt) }
            Text(count, format: .number).font(WidgetText.count).lineLimit(1).minimumScaleFactor(0.5).fixedSize(horizontal: !shrinksCount, vertical: false)
        }
    }
}

struct WidgetBadge: View {
    @Environment(\.widgetSurface) private var surface
    let symbol: String
    var tint = AppTheme.accent

    var body: some View {
        Image(systemName: symbol)
            .font(.footnote.weight(.semibold))
            // A solid circle would hide the icon where every colour is one shade.
            .foregroundStyle(surface.isFullColor ? AppTheme.onAccent : tint)
            .frame(width: 28, height: 28)
            .background(tint.opacity(surface.isFullColor ? 1 : 0.2), in: Circle())
            .widgetAccentable()
            .accessibilityHidden(true)
    }
}

/// The weekday above the date, as in Calendar.
struct WidgetDate: View {
    let title: String
    let date: String
    var savedAt: Date?

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 4) {
                Text(title).font(WidgetText.label).foregroundStyle(AppTheme.clay).widgetAccentable()
                Spacer(minLength: 0)
                if let savedAt { SavedAt(date: savedAt) }
            }
            WidgetFact(text: date)
        }
        .lineLimit(1)
        .accessibilityElement(children: .combine)
    }
}

struct WidgetFact: View {
    let text: String

    var body: some View {
        Text(text)
            .font(WidgetText.fact.monospacedDigit())
            .lineLimit(1)
            .minimumScaleFactor(0.6)
    }
}

// MARK: - Whole faces

extension View {
    /// The last resort in a `ViewThatFits`, for the largest text on the smallest phones.
    func limitingTextGrowth() -> some View { dynamicTypeSize(...DynamicTypeSize.xLarge) }
}

/// One fact and what it is about. Shortens the words, never the fact, when space is tight.
struct WidgetFactFace: View {
    let label: WidgetLabel
    let fact: String
    var title: String
    var detail: String?
    var hidesTitle = false
    var hidesDetail = false
    var detailTint = AppTheme.secondary

    var body: some View {
        ViewThatFits(in: .vertical) {
            face(titleLines: 2, showsDetail: true)
            face(titleLines: 1, showsDetail: true)
            face(titleLines: 1, showsDetail: false)
            face(titleLines: 1, showsDetail: false).limitingTextGrowth()
        }
    }

    private func face(titleLines: Int, showsDetail: Bool) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            label
            WidgetFact(text: fact)
            Spacer(minLength: 0)
            Text(title).font(WidgetText.title).lineLimit(titleLines).privacySensitive(hidesTitle)
            if showsDetail, let detail {
                Text(detail).font(WidgetText.detail).foregroundStyle(detailTint).lineLimit(1).privacySensitive(hidesDetail)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

/// The picture on a widget with nothing to list. Drawn inside the margins, because tinted widgets lose their background.
enum WidgetArt {
    case symbol(String, Color)
    case plant(GoalPlantVariety, Double)
    case plate
    case bin

    static let done = WidgetArt.symbol("checkmark.circle.fill", AppTheme.accent)

    /// The sun while there is day left, then the moon.
    static func sky(at date: Date) -> WidgetArt {
        (6..<18).contains(Calendar.current.component(.hour, from: date)) ? .symbol("sun.max.fill", GoalPalette.petalGold) : .symbol("moon.stars.fill", GoalPalette.petalBlue)
    }
}

struct WidgetArtwork: View {
    @Environment(\.widgetSurface) private var surface
    let art: WidgetArt
    let size: CGFloat

    var body: some View {
        Group {
            switch art {
            case .symbol(let name, let tint): symbol(name, tint)
            case .plant(let variety, let fraction): GoalPlantDrawing(variety: variety, fraction: fraction, isComplete: fraction >= 1, size: size)
            case .plate: plate
            case .bin:
                if surface.isFullColor {
                    Image("BinGrey", bundle: WidgetPictures.bundle).resizable().scaledToFit()
                } else {
                    symbol("trash.fill", AppTheme.accent)
                }
            }
        }
        .frame(width: size, height: size, alignment: .bottomTrailing)
        .accessibilityHidden(true)
    }

    private func symbol(_ name: String, _ tint: Color) -> some View {
        Image(systemName: name).resizable().scaledToFit().symbolRenderingMode(.hierarchical).foregroundStyle(tint).widgetAccentable()
    }

    /// An empty plate, laid for dinner.
    private var plate: some View {
        ZStack {
            Circle().fill(AppTheme.surface.opacity(surface.isFullColor ? 1 : 0.2))
            Circle().stroke(AppTheme.border, lineWidth: 2).padding(size * 0.16)
            Image(systemName: "fork.knife").resizable().scaledToFit().frame(height: size * 0.36).foregroundStyle(AppTheme.clay).widgetAccentable()
        }
    }
}

/// Nothing to show, or no way to know: the words, then a picture in the corner.
struct WidgetMessage: View {
    @Environment(\.widgetSurface) private var surface
    let label: WidgetLabel
    let art: WidgetArt
    let text: String

    var body: some View {
        if surface.family == .systemMedium {
            HStack(spacing: 16) {
                words.frame(maxHeight: .infinity, alignment: .top)
                WidgetArtwork(art: art, size: 88)
            }
        } else {
            let sizes: [CGFloat] = surface.family == .systemLarge ? [112] : [68, 56, 44, 32]
            ViewThatFits(in: .vertical) {
                ForEach(sizes, id: \.self) { size in
                    VStack(alignment: .leading, spacing: 4) {
                        words
                        WidgetArtwork(art: art, size: size).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing)
                    }
                }
                words.frame(maxHeight: .infinity, alignment: .top)
            }
        }
    }

    private var words: some View {
        VStack(alignment: .leading, spacing: 4) {
            label
            Text(text).font(WidgetText.headline).lineLimit(3).minimumScaleFactor(0.8)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// A date with nothing on it. The picture shrinks before the words do.
struct WidgetEmptyDay: View {
    let heading: WidgetDate
    let art: WidgetArt
    let text: String

    var body: some View {
        ViewThatFits(in: .vertical) {
            ForEach([48, 40, 32, 24] as [CGFloat], id: \.self) { size in
                VStack(alignment: .leading, spacing: 0) {
                    words
                    WidgetArtwork(art: art, size: size).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomTrailing)
                }
            }
            words.frame(maxHeight: .infinity, alignment: .top)
        }
    }

    private var words: some View {
        VStack(alignment: .leading, spacing: 4) {
            heading
            Text(text).font(WidgetText.title).lineLimit(1).minimumScaleFactor(0.8)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - Lists

/// Ticks with a second line while they fit. Without room, the second lines go before any chore does.
struct FittedTickRows<Row: Identifiable, Content: View>: View {
    let rows: [Row]
    var spacing: CGFloat = 8
    @ViewBuilder let row: (_ row: Row, _ showsDetail: Bool) -> Content

    var body: some View {
        ViewThatFits(in: .vertical) {
            ForEach(Array((1...max(1, min(3, rows.count))).reversed()), id: \.self) { count in
                list(count, showsDetail: true)
                list(count, showsDetail: false)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading)
    }

    private func list(_ count: Int, showsDetail: Bool) -> some View {
        VStack(alignment: .leading, spacing: showsDetail ? spacing : 0) {
            ForEach(rows.prefix(count)) { row($0, showsDetail) }
        }
    }
}

/// Shows as many rows as fit, up to `limit`. The heading already counts them all.
struct FittedRows<Row: Identifiable, Content: View>: View {
    let rows: [Row]
    var limit = 3
    var spacing: CGFloat = 8
    @ViewBuilder let row: (Row) -> Content

    var body: some View {
        ViewThatFits(in: .vertical) {
            ForEach(Array((1...max(1, min(limit, rows.count))).reversed()), id: \.self) { count in
                VStack(alignment: .leading, spacing: spacing) {
                    ForEach(rows.prefix(count)) { row($0) }
                }
            }
        }
        // Takes all the room that is left, or the rows would be offered only a share of it.
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .bottomLeading)
    }
}

struct WidgetEventBar: View {
    let colorHex: String?

    var body: some View {
        Capsule()
            .fill(colorHex.flatMap { Color(hex: $0) } ?? AppTheme.accent)
            .frame(width: 4)
            .widgetAccentable()
            .accessibilityHidden(true)
    }
}

/// An event: its calendar's colour, what it is, and when.
struct WidgetEventRow: View {
    let title: String
    var detail: String?
    /// Goes before the title where there is no second line.
    var time: String?
    let colorHex: String?

    var body: some View {
        HStack(spacing: 8) {
            WidgetEventBar(colorHex: colorHex)
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 4) {
                    if let time { Text(time).font(WidgetText.row).foregroundStyle(AppTheme.secondary).layoutPriority(1) }
                    Text(title).font(WidgetText.row.weight(.semibold))
                }
                if let detail { Text(detail).font(WidgetText.rowDetail).foregroundStyle(AppTheme.secondary) }
            }
            .lineLimit(1)
            .privacySensitive()
            Spacer(minLength: 0)
        }
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityElement(children: .combine)
    }
}

struct WidgetIconRow: View {
    let symbol: String
    let text: String
    var tint = AppTheme.accent

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: symbol).font(.caption2).foregroundStyle(tint).widgetAccentable().frame(width: 16).accessibilityHidden(true)
            Text(text).font(WidgetText.row).lineLimit(1)
            Spacer(minLength: 0)
        }
    }
}

enum WidgetTickState { case ready, saving, failed }

/// An open circle to tick, then the words. The circle is empty because the job is not done.
struct WidgetTickRow<Intent: AppIntent>: View {
    let title: String
    var detail: String?
    var isLate = false
    var initials: String?
    let state: WidgetTickState
    let actionLabel: String
    /// Nil when there is nothing to send, so the row is only read.
    let intent: Intent?

    var body: some View {
        HStack(spacing: 0) {
            if let intent {
                Button(intent: intent) { circle }
                    .buttonStyle(.plain)
                    .disabled(state == .saving)
                    .accessibilityLabel(actionLabel)
            }
            VStack(alignment: .leading, spacing: 0) {
                // Without its second line, a late job still has to stand out.
                Text(title).font(WidgetText.row).foregroundStyle(isLate && line == nil ? AppTheme.clay : AppTheme.ink).lineLimit(1)
                if let line {
                    Text(line.text).font(WidgetText.rowDetail).foregroundStyle(line.tint).lineLimit(1)
                }
            }
            .accessibilityElement(children: .combine)
            Spacer(minLength: 0)
            if let initials {
                Text(initials)
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(AppTheme.accent)
                    .frame(width: 24, height: 24)
                    .background(AppTheme.accent.opacity(0.14), in: Circle())
                    .accessibilityHidden(true)
            }
        }
    }

    private var circle: some View {
        Image(systemName: state == .saving ? "circle.dotted" : "circle")
            .font(.title3)
            .foregroundStyle(state == .failed ? AppTheme.clay : AppTheme.secondary)
            // Reaches past the circle, so it is easier to hit.
            .frame(minWidth: 24, minHeight: 26, alignment: .leading)
            .padding(.trailing, 4)
            .contentShape(Rectangle())
            .widgetAccentable()
    }

    private var line: (text: String, tint: Color)? {
        switch state {
        case .saving: ("Saving…", AppTheme.secondary)
        case .failed: ("Not saved, tap to retry", AppTheme.clay)
        case .ready: detail.map { ($0, isLate ? AppTheme.clay : AppTheme.secondary) }
        }
    }
}

// MARK: - Photos

/// Fills the widget with tonight's dinner. Plain where a photo would hide the words.
struct DinnerBackground: View {
    @Environment(\.widgetSurface) private var surface
    let photo: Data?

    var body: some View {
        if surface.isFullColor, let picture = photo.flatMap(UIImage.init(data:)) {
            Color.clear
                .overlay { Image(uiImage: picture).resizable().scaledToFill() }
                .overlay {
                    LinearGradient(stops: [.init(color: AppTheme.photoShade.opacity(0), location: 0.18),
                                           .init(color: AppTheme.photoShade.opacity(0.72), location: 0.58),
                                           .init(color: AppTheme.photoShade.opacity(0.9), location: 1)], startPoint: .top, endPoint: .bottom)
                }
                .clipped()
        } else {
            AppTheme.departure.overlay(alignment: .topTrailing) {
                Circle()
                    .fill(AppTheme.surface)
                    .overlay { Circle().stroke(AppTheme.border, lineWidth: 2).padding(20) }
                    .frame(width: 116, height: 116)
                    .offset(x: 48, y: -48)
            }
            .clipped()
        }
    }
}

/// The dinner photo as part of a larger widget. Draws nothing where photos do not show.
struct DinnerPicture: View {
    @Environment(\.widgetSurface) private var surface
    let photo: Data?

    static func isShown(_ photo: Data?, on surface: WidgetSurface) -> Bool { photo != nil && surface.isFullColor && surface.hasBackground }

    var body: some View {
        if Self.isShown(photo, on: surface), let picture = photo.flatMap(UIImage.init(data:)) {
            Color.clear.overlay { Image(uiImage: picture).resizable().scaledToFill() }.clipped().accessibilityHidden(true)
        }
    }
}
