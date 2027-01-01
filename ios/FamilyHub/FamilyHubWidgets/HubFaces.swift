import AppIntents
import SwiftUI
import WidgetKit
import FamilyHubKit

/// Draws the widget for one part of Family Hub.
struct HubFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: HubEntry

    var body: some View {
        if surface.family == .accessoryRectangular {
            LockScreenTrip(entry: entry)
        } else if let message = entry.message, !(entry.source == .tomorrow && entry.isClear) {
            WidgetMessage(label: WidgetLabel(text: entry.source.title, symbol: entry.source.symbol, savedAt: entry.savedAt),
                          art: entry.art, text: message)
        } else {
            switch entry.source {
            case .bins: BinsFace(entry: entry)
            case .upkeep: UpkeepFace(entry: entry)
            case .leaveBy: LeaveByFace(entry: entry)
            case .trains: TrainsFace(entry: entry)
            case .tomorrow: TomorrowFace(entry: entry)
            case .lowStock: LowStockFace(entry: entry)
            case .shopping: ShoppingFace(entry: entry)
            case .bills: BillsFace(entry: entry)
            case .dinners: if let data = entry.data { WeekDinners(data: data) }
            }
        }
    }
}

struct HubBackground: View {
    let entry: HubEntry

    var body: some View {
        switch entry.source {
        case _ where entry.isGoodNews: AppTheme.sage
        case .bins where !entry.rows.isEmpty: AppTheme.sage
        case .leaveBy where entry.isTimeToLeave: AppTheme.clay
        case .leaveBy where !entry.rows.isEmpty: AppTheme.departure
        default: AppTheme.surface
        }
    }
}

extension HubEntry {
    var savedAt: Date? { status == .cached ? data?.capturedAt : nil }

    func state(_ item: HubWidgetData.Row) -> WidgetTickState {
        switch ticks[item.id]?.status(at: date) {
        case .saving: .saving
        case .failed: .failed
        case nil: .ready
        }
    }

    var isTimeToLeave: Bool { source == .leaveBy && rows.first?.isUrgent(at: date) == true }

    /// The answer is that there is nothing, rather than no answer.
    var isClear: Bool { (status == .ok || status == .cached) && data != nil && message != nil && data?.needsSetup != true }

    /// Nothing to do is good news. No trains or no bins is only a fact.
    var isGoodNews: Bool { isClear && [.shopping, .lowStock, .upkeep, .leaveBy].contains(source) }

    var art: WidgetArt {
        guard status == .ok || status == .cached, data != nil else { return .symbol("exclamationmark.circle.fill", AppTheme.secondary) }
        switch source {
        case .bins: return .bin
        case .upkeep: return isClear ? .symbol("house.fill", AppTheme.accent) : .symbol(source.symbol, AppTheme.accent)
        case .leaveBy: return isClear ? .symbol("house.fill", AppTheme.accent) : .symbol("car.fill", AppTheme.clay)
        case .trains: return .symbol("tram.fill", AppTheme.accent)
        case .tomorrow: return .symbol("sun.max.fill", GoalPalette.petalGold)
        case .lowStock: return .symbol("shippingbox.fill", AppTheme.accent)
        case .shopping: return .symbol("cart.fill", AppTheme.accent)
        case .bills: return .symbol("sterlingsign.circle.fill", AppTheme.accent)
        case .dinners: return .plate
        }
    }
}

// MARK: - One fact

private struct LeaveByFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: HubEntry

    var body: some View {
        if let trip = entry.rows.first {
            // The background turns to clay when it is time to go, so the words turn light.
            let isFilled = entry.isTimeToLeave && surface.isFullColor && surface.hasBackground
            WidgetFactFace(label: WidgetLabel(text: trip.countdown(at: entry.date), symbol: "car", tint: isFilled ? AppTheme.onAccent : AppTheme.clay, savedAt: entry.savedAt),
                           fact: trip.leaveTime, title: trip.detail ?? "", detail: trip.look?.note, hidesTitle: trip.isDetailPrivate,
                           detailTint: isFilled ? AppTheme.onAccent : AppTheme.secondary)
                .foregroundStyle(isFilled ? AppTheme.onAccent : AppTheme.ink)
        }
    }
}

extension HubWidgetData.Row {
    func countdown(at date: Date) -> String {
        guard let urgentAfter, urgentAfter > date else { return "Leave now" }
        return WidgetCountdown.minutes(to: urgentAfter, at: date).map { "Leave in \($0) min" } ?? "Leave by"
    }

    var leaveTime: String { urgentAfter?.formatted(date: .omitted, time: .shortened) ?? title }
}

private struct LockScreenTrip: View {
    let entry: HubEntry

    var body: some View {
        if let trip = entry.rows.first {
            HStack(spacing: 8) {
                Image(systemName: "car.fill").font(.title3).widgetAccentable().accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 0) {
                    Text(entry.isTimeToLeave ? "Leave now" : "Leave \(trip.leaveTime)").font(.headline)
                    if let detail = trip.detail { Text(detail).font(.subheadline).privacySensitive(trip.isDetailPrivate) }
                }
                .lineLimit(1)
                Spacer(minLength: 0)
            }
            .accessibilityElement(children: .combine)
        } else {
            Text(entry.message ?? "").font(.headline)
        }
    }
}

private struct TrainsFace: View {
    let entry: HubEntry

    var body: some View {
        if let next = entry.rows.first {
            ViewThatFits(in: .vertical) {
                board(next, later: 2)
                board(next, later: 1)
                board(next, later: 0)
                board(next, later: 0).limitingTextGrowth()
            }
        }
    }

    private func board(_ next: HubWidgetData.Row, later: Int) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            WidgetLabel(text: entry.data?.headline ?? "Trains", symbol: "tram", savedAt: entry.savedAt)
            WidgetFact(text: next.title)
            if let status = next.detail {
                Text(status).font(WidgetText.detail.weight(.medium)).foregroundStyle(next.isUrgent ? AppTheme.clay : AppTheme.accent).lineLimit(1)
            }
            Spacer(minLength: 0)
            VStack(alignment: .leading, spacing: 4) {
                ForEach(entry.rows.dropFirst().prefix(later)) { train in
                    HStack(spacing: 4) {
                        Text(train.title).font(WidgetText.row.weight(.semibold).monospacedDigit())
                        Text(train.detail ?? "").font(WidgetText.detail).foregroundStyle(train.isUrgent ? AppTheme.clay : AppTheme.secondary)
                    }
                    .lineLimit(1)
                    .accessibilityElement(children: .combine)
                }
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}

private struct UpkeepFace: View {
    let entry: HubEntry

    var body: some View {
        ViewThatFits(in: .vertical) {
            face
            face.limitingTextGrowth()
        }
    }

    @ViewBuilder private var face: some View {
        if let job = entry.rows.first {
            VStack(alignment: .leading, spacing: 0) {
                HStack(alignment: .top, spacing: 4) {
                    CountdownRing(days: job.look?.days ?? 0)
                    Spacer(minLength: 0)
                    Image(systemName: entry.source.symbol).font(WidgetText.title).foregroundStyle(AppTheme.accent).widgetAccentable().accessibilityHidden(true)
                }
                Spacer(minLength: 0)
                Text(job.title).font(WidgetText.title)
                if let savedAt = entry.savedAt {
                    SavedAt(date: savedAt)
                } else if entry.rows.count > 1 {
                    Text("Next: \(entry.rows[1].title)").font(WidgetText.detail).foregroundStyle(AppTheme.secondary)
                }
            }
            .lineLimit(1)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
    }
}

/// Empties as the day comes closer. Turns to clay on the day and after it.
private struct CountdownRing: View {
    let days: Int

    private var tint: Color { days > 0 ? AppTheme.accent : AppTheme.clay }

    var body: some View {
        ZStack {
            Circle().stroke(tint.opacity(0.2), lineWidth: 8)
            Circle()
                .trim(from: 0, to: days > 0 ? min(1, Double(days) / 30) : 1)
                .stroke(tint, style: StrokeStyle(lineWidth: 8, lineCap: .round))
                .rotationEffect(.degrees(-90))
                .widgetAccentable()
            VStack(spacing: 0) {
                if days == 0 {
                    Text("Today").font(WidgetText.label)
                } else {
                    Text("\(abs(days))").font(.system(.title3, design: .rounded, weight: .bold))
                    Text(days < 0 ? "late" : days == 1 ? "day" : "days").font(.caption2.weight(.medium)).foregroundStyle(AppTheme.secondary)
                }
            }
            .lineLimit(1)
            .minimumScaleFactor(0.7)
            .padding(8)
        }
        .padding(4)
        .frame(width: 68, height: 68)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(days < 0 ? "\(-days) days overdue" : days == 0 ? "Due today" : "Due in \(days) days")
    }
}

private struct BillsFace: View {
    private static let palette = [AppTheme.accent, GoalPalette.petalBlue, GoalPalette.petalGold, GoalPalette.petalCoral, GoalPalette.petalPurple]

    @Environment(\.widgetSurface) private var surface
    let entry: HubEntry

    var body: some View {
        ViewThatFits(in: .vertical) {
            face
            face.limitingTextGrowth()
        }
    }

    private var face: some View {
        VStack(alignment: .leading, spacing: 0) {
            WidgetLabel(text: "Monthly bills", symbol: "sterlingsign", savedAt: entry.savedAt)
            WidgetFact(text: entry.data?.headline ?? "").privacySensitive(entry.data?.headlineIsPrivate == true)
            if let parts = entry.data?.parts, parts.reduce(0, +) > 0 { split(parts).padding(.top, 4) }
            Spacer(minLength: 0)
            if let next = entry.rows.first {
                Text(next.title).font(WidgetText.row.weight(.semibold)).privacySensitive(next.isTitlePrivate)
                Text(next.detail ?? "").font(WidgetText.detail).foregroundStyle(AppTheme.secondary).privacySensitive(next.isDetailPrivate)
            } else {
                Text(entry.data?.emptyText ?? "").font(WidgetText.detail).foregroundStyle(AppTheme.secondary).lineLimit(2)
            }
        }
        .lineLimit(1)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    /// The share of each kind of bill, largest first.
    private func split(_ parts: [Int]) -> some View {
        let shown = parts.filter { $0 > 0 }.prefix(Self.palette.count)
        let total = max(1, shown.reduce(0, +))
        return GeometryReader { proxy in
            let room = proxy.size.width - CGFloat(shown.count - 1) * 2
            HStack(spacing: 2) {
                ForEach(Array(shown.enumerated()), id: \.offset) { index, part in
                    Capsule()
                        // One tint cannot show five colours, so each part fades instead.
                        .fill(surface.isFullColor ? Self.palette[index] : AppTheme.ink.opacity(1 - Double(index) * 0.17))
                        .frame(width: room * CGFloat(part) / CGFloat(total))
                }
            }
        }
        .frame(height: 8)
        .privacySensitive()
        .accessibilityHidden(true)
    }
}

// MARK: - A day

private struct TomorrowFace: View {
    let entry: HubEntry

    private var day: Date { Calendar.current.date(byAdding: .day, value: 1, to: entry.data?.capturedAt ?? entry.date) ?? entry.date }

    var body: some View {
        if let message = entry.message {
            WidgetEmptyDay(heading: heading, art: entry.art, text: message)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                heading
                rows
            }
        }
    }

    private var heading: WidgetDate {
        WidgetDate(title: "Tomorrow", date: day.formatted(.dateTime.weekday(.abbreviated).day()), savedAt: entry.savedAt)
    }

    private var rows: some View {
        FittedRows(rows: entry.rows) { row in
            HStack(spacing: 8) {
                Group {
                    if row.isTitlePrivate {
                        WidgetEventBar(colorHex: row.look?.colorHex)
                    } else {
                        Image(systemName: row.look?.symbol ?? "circle").font(.caption2).foregroundStyle(row.id == "dinner" ? AppTheme.clay : AppTheme.accent).widgetAccentable()
                    }
                }
                .frame(width: 16)
                .accessibilityHidden(true)
                HStack(spacing: 4) {
                    if row.isTitlePrivate, let time = row.detail, time != "All day" { Text(time).foregroundStyle(AppTheme.secondary).layoutPriority(1) }
                    Text(row.title).privacySensitive(row.isTitlePrivate)
                }
                .font(WidgetText.row)
                .lineLimit(1)
            }
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityElement(children: .combine)
        }
    }
}

private struct BinsFace: View {
    @Environment(\.widgetSurface) private var surface
    let entry: HubEntry

    private var next: (bins: [HubWidgetData.Row], names: String, isTonight: Bool) { entry.data?.nextBins ?? ([], "", false) }
    private var bins: [HubWidgetData.Row] { next.bins }
    private var names: String { next.names }

    /// The bins go out the evening before, so say so once that is close.
    private var headline: String {
        if bins.first?.look?.days == 0 { return "Bins today" }
        let isEvening = Calendar.current.component(.hour, from: entry.date) >= 16
        return next.isTonight && isEvening ? "Bins tonight" : bins.first?.detail ?? "Bins"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 4) {
                Text(headline).font(WidgetText.headline).minimumScaleFactor(0.8).layoutPriority(1)
                Spacer(minLength: 0)
                if let savedAt = entry.savedAt { SavedAt(date: savedAt) }
            }
            Text(names).font(WidgetText.detail).foregroundStyle(AppTheme.secondary).lineLimit(2)
            HStack(alignment: .bottom, spacing: 4) {
                Spacer(minLength: 0)
                pictures
            }
            .frame(maxHeight: .infinity, alignment: .bottom)
            .padding(.top, 8)
        }
        .lineLimit(1)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(headline): \(names)")
    }

    private var pictures: some View {
        Group {
            if surface.isFullColor, bins.contains(where: { $0.look?.imageName != nil }) {
                // The small caddy stands in front, so the tall bins line up at the edge.
                ForEach(bins.sorted { $0.isCaddy && !$1.isCaddy }.prefix(3)) { bin in
                    if let name = bin.look?.imageName {
                        Image(name, bundle: WidgetPictures.bundle).resizable().scaledToFit().frame(maxHeight: bin.isCaddy ? 48 : 80, alignment: .bottom)
                    }
                }
            } else {
                Image(systemName: "trash").resizable().scaledToFit().fontWeight(.light).frame(maxHeight: 52).foregroundStyle(AppTheme.accent).widgetAccentable()
            }
        }
    }
}

extension HubWidgetData {
    /// Only the next day. Later ones can wait their turn.
    var nextBins: (bins: [Row], names: String, isTonight: Bool) {
        let days = rows.first?.look?.days
        let bins = rows.filter { $0.look?.days == days }
        let names = bins.enumerated().map { $0.offset == 0 ? $0.element.title : $0.element.title.lowercased() }
        return (bins, names.joined(separator: ", "), days == 1)
    }
}

private extension HubWidgetData.Row {
    var isCaddy: Bool { look?.imageName == "BinFoodCaddy" }
}

// MARK: - Lists

private struct ShoppingFace: View {
    let entry: HubEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            WidgetListHeading(name: "Shopping", symbol: entry.source.symbol, count: entry.data?.total ?? 0, savedAt: entry.savedAt)
            FittedRows(rows: entry.rows, spacing: 0) { item in
                WidgetTickRow(title: item.title, state: entry.state(item), actionLabel: "Tick off \(item.title)",
                              intent: item.version.map { BuyShoppingItemIntent(itemID: item.id, version: $0) })
            }
        }
    }
}

private struct LowStockFace: View {
    let entry: HubEntry

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            WidgetListHeading(name: "Running low", symbol: entry.source.symbol, count: entry.data?.total ?? 0, tint: AppTheme.clay, savedAt: entry.savedAt)
            FittedRows(rows: entry.rows, spacing: 4) { LowStockRow(item: $0, state: entry.state($0)) }
        }
    }
}

/// A tap on the plus puts the item on the shopping list.
private struct LowStockRow: View {
    let item: HubWidgetData.Row
    let state: WidgetTickState

    private var isListed: Bool { item.look?.isListed == true }

    var body: some View {
        HStack(spacing: 0) {
            Button(intent: AddLowStockIntent(itemID: item.id, name: item.title)) {
                Image(systemName: isListed ? "cart.fill" : state == .saving ? "circle.dotted" : "plus.circle")
                    .font(isListed ? .footnote : .title3)
                    .foregroundStyle(state == .failed ? AppTheme.clay : AppTheme.accent)
                    .frame(minWidth: 24, minHeight: 24, alignment: .leading)
                    .padding(.trailing, 4)
                    .contentShape(Rectangle())
                    .widgetAccentable()
            }
            .buttonStyle(.plain)
            .disabled(isListed || state == .saving)
            .accessibilityLabel(isListed ? "\(item.title) is on the shopping list" : "Add \(item.title) to the shopping list")
            VStack(alignment: .leading, spacing: 2) {
                Text(item.title).font(WidgetText.row)
                if state == .failed {
                    Text("Not added, tap to retry").font(WidgetText.rowDetail).foregroundStyle(AppTheme.clay)
                } else if let level = item.look?.level {
                    GoalProgressBar(fraction: level, tint: AppTheme.clay, height: 4)
                } else if let detail = item.detail {
                    Text(detail).font(WidgetText.rowDetail).foregroundStyle(AppTheme.clay)
                }
            }
            .lineLimit(1)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel([item.title, item.detail].compactMap { $0 }.joined(separator: ", "))
            Spacer(minLength: 0)
        }
    }
}
