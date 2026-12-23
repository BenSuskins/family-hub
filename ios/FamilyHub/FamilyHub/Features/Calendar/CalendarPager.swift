import SwiftUI

/// Pages sideways between neighbouring periods with the system's own paging, so the
/// next page is already drawn and follows the finger.
struct CalendarPager<Page: View>: View {
    let pages: ClosedRange<Int>
    let selection: Int
    /// The exact page width. Sizing pages from their scroll container instead can use the wrong
    /// container for the first layout, which leaves the pager open on a different page.
    let width: CGFloat
    /// Reports a page as soon as it is mostly in view, or only once scrolling stops.
    let selectsWhileScrolling: Bool
    let onScroll: (Double) -> Void
    let onSelect: (Int) -> Void
    let page: (Int) -> Page

    @State private var position: Int?
    @State private var phase: ScrollPhase = .idle
    @State private var isUserScrolling = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    init(pages: ClosedRange<Int>, selection: Int, width: CGFloat, selectsWhileScrolling: Bool = true,
         onScroll: @escaping (Double) -> Void = { _ in }, onSelect: @escaping (Int) -> Void,
         @ViewBuilder page: @escaping (Int) -> Page) {
        self.pages = pages
        self.selection = selection
        self.width = width
        self.selectsWhileScrolling = selectsWhileScrolling
        self.onScroll = onScroll
        self.onSelect = onSelect
        self.page = page
        _position = State(initialValue: selection)
    }

    var body: some View {
        ScrollView(.horizontal) {
            LazyHStack(spacing: 0) {
                ForEach(pages, id: \.self) { index in
                    page(index).frame(width: width)
                }
            }.scrollTargetLayout()
        }
        .scrollTargetBehavior(.paging)
        .scrollPosition(id: $position)
        .scrollIndicators(.hidden)
        .frame(width: width)
        .onAppear { onScroll(Double(selection)) }
        .onScrollGeometryChange(for: Double.self) { geometry in
            geometry.containerSize.width > 0 ? Double(geometry.contentOffset.x / geometry.containerSize.width) : 0
        } action: { _, offset in
            // Layout can report offsets before the first page is in place.
            if phase != .idle { onScroll(Double(pages.lowerBound) + offset) }
        }
        .onScrollPhaseChange { _, newPhase in
            phase = newPhase
            if newPhase == .interacting { isUserScrolling = true }
            if newPhase == .idle { settle() }
        }
        .onChange(of: position) { _, position in
            guard isUserScrolling, selectsWhileScrolling, let position, position != selection else { return }
            onSelect(position)
        }
        .onChange(of: selection) { _, selection in show(selection) }
    }

    private func settle() {
        guard let position else { return }
        onScroll(Double(position))
        if isUserScrolling, position != selection { onSelect(position) }
        isUserScrolling = false
    }

    private func show(_ selection: Int) {
        guard !isUserScrolling, position != selection else { return }
        let distance = abs(selection - (position ?? selection))
        if reduceMotion || distance > 6 {
            position = selection
            onScroll(Double(selection))
        } else {
            withAnimation(.snappy, completionCriteria: .removed) {
                position = selection
            } completion: {
                if phase == .idle, position == selection { onScroll(Double(selection)) }
            }
        }
    }
}

/// A pager keeps its scroll offset when its pages change size, so a new width needs a new pager.
struct CalendarPagerIdentity: Hashable {
    let anchor: Date
    let width: CGFloat
}

/// Lifting two fingers can also count as a tap on whatever is under one of them.
/// This ignores taps during a pinch and just after it.
final class CalendarPinchGuard {
    private var isPinching = false
    private var endedAt = Date.distantPast

    func update(isPinching: Bool) {
        if self.isPinching, !isPinching { endedAt = Date() }
        self.isPinching = isPinching
    }

    func tap(_ action: () -> Void) {
        guard !isPinching, Date().timeIntervalSince(endedAt) > 0.3 else { return }
        action()
    }
}

/// Moves a header in step with the pager below it. Only this view redraws while paging.
struct CalendarPagedHeader<Content: View>: View {
    let state: CalendarTimelineState
    let width: CGFloat
    @ViewBuilder let content: (Int) -> Content

    var body: some View {
        let first = Int(state.progress.rounded(.down))
        let fraction = state.progress - Double(first)
        ZStack(alignment: .topLeading) {
            ForEach(fraction > 0.001 ? [first, first + 1] : [first], id: \.self) { page in
                content(page)
                    .frame(width: width, alignment: .topLeading)
                    .offset(x: CGFloat(Double(page) - state.progress) * width)
            }
        }
        .frame(width: width, alignment: .topLeading)
        .clipped()
    }
}

@Observable
final class CalendarTimelineState {
    /// The page in view, with a fraction while paging.
    var progress = 0.0
    var allDaySheetDate: Date?
    @ObservationIgnored let pinchGuard = CalendarPinchGuard()
    @ObservationIgnored var verticalOffset = 0.0
}
