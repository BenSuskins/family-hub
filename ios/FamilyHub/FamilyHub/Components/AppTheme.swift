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
            .frame(width: 42, height: 42)
            .background(AppTheme.iconBackground, in: RoundedRectangle(cornerRadius: 14))
            .accessibilityHidden(true)
    }
}

extension Color {
    static let appGreen = AppTheme.accent
}

struct GroupedCardModifier: ViewModifier {
    var radius: CGFloat = 28
    @Environment(\.colorSchemeContrast) private var contrast

    func body(content: Content) -> some View {
        content
            .background(AppTheme.surface, in: RoundedRectangle(cornerRadius: radius))
            .overlay {
                if contrast == .increased {
                    RoundedRectangle(cornerRadius: radius)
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

    func groupedCard(radius: CGFloat = 28) -> some View {
        modifier(GroupedCardModifier(radius: radius))
    }
}
