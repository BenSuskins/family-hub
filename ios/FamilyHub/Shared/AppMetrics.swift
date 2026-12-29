import SwiftUI

/// Sizes shared by the app and the widgets. docs/DESIGN.md explains when to use each one.
///
/// Write other gaps as a step on the spacing scale: 2, 4, 8, 12, 16, 20, 24, 32 or 40.
enum AppMetrics {
    /// The space between a card's edge and its content.
    static let cardPadding: CGFloat = 16
    /// The space between a leading icon, picture or avatar and its text.
    static let iconGap: CGFloat = 12
    /// A leading icon, recipe picture or goal flower.
    static let iconTile: CGFloat = 40
    static let avatar: CGFloat = 32

    /// Starts a divider where the text above it starts.
    static func dividerInset(after leadingWidth: CGFloat) -> CGFloat {
        cardPadding + leadingWidth + iconGap
    }
}

enum AppRadius {
    /// Event marks in a dense calendar.
    static let mark: CGFloat = 4
    /// Buttons, tiles, thumbnails and panels inside a card.
    static let control: CGFloat = 12
    /// Cards that sit on the page.
    static let card: CGFloat = 28
}
