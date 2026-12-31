import SwiftUI
import UIKit
import FamilyHubKit

extension Color {
    init(light: UInt32, dark: UInt32) {
        self.init(uiColor: UIColor { traits in
            let value = traits.userInterfaceStyle == .dark ? dark : light
            return UIColor(red: CGFloat((value >> 16) & 255) / 255,
                           green: CGFloat((value >> 8) & 255) / 255,
                           blue: CGFloat(value & 255) / 255, alpha: 1)
        })
    }

    /// Reads one of the server's `RRGGBB` calendar colours.
    init?(hex: String) {
        guard let parsed = HexColor(hex: hex) else { return nil }
        self.init(red: parsed.red, green: parsed.green, blue: parsed.blue)
    }
}

enum AppTheme {
    static let background = Color(light: 0xf7f1e7, dark: 0x201f1a)
    static let surface = Color(light: 0xfffcf6, dark: 0x2d3028)
    static let ink = Color(light: 0x343c31, dark: 0xf7f0e2)
    static let secondary = Color(light: 0x646357, dark: 0xc3beaf)
    static let accent = Color(light: 0x3c654c, dark: 0xbad0ab)
    static let onAccent = Color(light: 0xffffff, dark: 0x201f1a)
    static let border = Color(light: 0xe6dfd2, dark: 0x494a3e)
    static let sage = Color(light: 0xe6eddd, dark: 0x3e4a37)
    static let clay = Color(light: 0x8b503c, dark: 0xe0baa0)
    static let iconBackground = Color(light: 0xf3e5d4, dark: 0x473c2d)
    static let departure = Color(light: 0xf0e4d2, dark: 0x3c3428)
    /// Text over a photo, which a dark gradient keeps readable in light and dark.
    static let onPhoto = Color(light: 0xffffff, dark: 0xffffff)
    static let photoShade = Color(light: 0x14120c, dark: 0x14120c)
    static let destructive = Color(light: 0x9d3c34, dark: 0xf0b6a5)
}
