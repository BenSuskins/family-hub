import SwiftUI
import UIKit

extension AppTheme {
    static func configureNavigationAppearance() {
        let base = UIFont.systemFont(ofSize: 34, weight: .bold)
        let descriptor = base.fontDescriptor.withDesign(.rounded) ?? base.fontDescriptor
        UINavigationBar.appearance().largeTitleTextAttributes = [
            .font: UIFontMetrics(forTextStyle: .largeTitle).scaledFont(for: UIFont(descriptor: descriptor, size: 34)),
            .foregroundColor: UIColor(ink)
        ]
    }
}

struct AppAppearance: ViewModifier {
    func body(content: Content) -> some View {
        content
            .tint(AppTheme.accent)
            .foregroundStyle(AppTheme.ink)
            .background(AppTheme.background)
    }
}

struct AppListStyle: ViewModifier {
    func body(content: Content) -> some View {
        content
            .scrollContentBackground(.hidden)
            .background(AppTheme.background)
            .listSectionSpacing(24)
            .environment(\.defaultMinListRowHeight, 52)
    }
}

struct AppPrimaryButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.headline)
            .frame(maxWidth: .infinity, minHeight: 52)
            .foregroundStyle(isEnabled ? AppTheme.onAccent : AppTheme.secondary)
            .background(isEnabled ? AppTheme.accent : AppTheme.border, in: Capsule())
            .opacity(configuration.isPressed ? 0.75 : 1)
    }
}

struct AppSecondaryButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.semibold))
            .foregroundStyle(AppTheme.accent)
            .frame(maxWidth: .infinity, minHeight: 52)
            .padding(.horizontal, 16)
            .background(AppTheme.sage, in: Capsule())
            .opacity(isEnabled ? (configuration.isPressed ? 0.7 : 1) : 0.45)
    }
}

struct AppCommitButtonStyle: ButtonStyle {
    @Environment(\.isEnabled) private var isEnabled
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.semibold))
            .padding(.horizontal, 16)
            .frame(minHeight: 44)
            .foregroundStyle(isEnabled ? AppTheme.onAccent : AppTheme.secondary)
            .background(isEnabled ? AppTheme.accent : AppTheme.border, in: Capsule())
            .opacity(configuration.isPressed ? 0.75 : 1)
    }
}

struct WarmIcon: View {
    let symbol: String
    var body: some View {
        Image(systemName: symbol)
            .font(.title3)
            .foregroundStyle(AppTheme.clay)
            .frame(width: AppMetrics.iconTile, height: AppMetrics.iconTile)
            .background(AppTheme.iconBackground, in: RoundedRectangle(cornerRadius: AppRadius.control))
            .accessibilityHidden(true)
    }
}

extension Color {
    static let appGreen = AppTheme.accent
}

struct GroupedCardModifier: ViewModifier {
    var fill = AppTheme.surface
    @Environment(\.colorSchemeContrast) private var contrast

    func body(content: Content) -> some View {
        content
            .background(fill, in: RoundedRectangle(cornerRadius: AppRadius.card))
            .overlay {
                if contrast == .increased {
                    RoundedRectangle(cornerRadius: AppRadius.card)
                        .stroke(Color.primary, lineWidth: 1)
                }
            }
    }
}

struct AdaptiveTabStyle: ViewModifier {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    @ViewBuilder
    func body(content: Content) -> some View {
        if dynamicTypeSize.isAccessibilitySize {
            content.tabViewStyle(.tabBarOnly)
        } else {
            content.tabViewStyle(.sidebarAdaptable)
        }
    }
}

struct AccessibleMotionModifier: ViewModifier {
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        content.transaction { transaction in
            if reduceMotion {
                transaction.animation = nil
                transaction.disablesAnimations = true
            }
        }
    }
}

extension View {
    func appListStyle() -> some View { modifier(AppListStyle()) }
    func appAppearance() -> some View { modifier(AppAppearance()) }
    func groupedBackground() -> some View {
        background(AppTheme.background)
    }

    /// The only way to draw a card, so each one has the same corners and gains an outline with Increase Contrast.
    func groupedCard(fill: Color = AppTheme.surface) -> some View {
        modifier(GroupedCardModifier(fill: fill))
    }

    /// A short status beside a row's title. It is not a button, so it stays smaller than one.
    func statusChip(fill: Color) -> some View {
        padding(.horizontal, 8).padding(.vertical, 4).background(fill, in: Capsule())
    }

    /// Titles a section that sits on the page, outside a system list.
    func sectionTitle() -> some View {
        font(.system(.title2, design: .rounded, weight: .bold)).foregroundStyle(AppTheme.ink)
    }

    /// Introduces a list in one text style, starting at the page margin under the title.
    func introRow() -> some View {
        font(.subheadline).foregroundStyle(AppTheme.secondary).listRowInsets(EdgeInsets())
    }

    /// Lines content up with the navigation title and grouped lists on every device.
    func pageMargin() -> some View {
        scenePadding(.horizontal)
    }
}
