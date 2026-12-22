import SwiftUI
import UIKit
import FamilyHubKit

/// Flower colours, shared by the app and the widgets. Muted to sit beside the app's sage and clay.
enum GoalPalette {
    private static func adaptive(_ light: UInt32, _ dark: UInt32) -> Color {
        Color(uiColor: UIColor { traits in
            let value = traits.userInterfaceStyle == .dark ? dark : light
            return UIColor(red: CGFloat((value >> 16) & 255) / 255,
                           green: CGFloat((value >> 8) & 255) / 255,
                           blue: CGFloat(value & 255) / 255, alpha: 1)
        })
    }

    static let leaf = adaptive(0x5c9468, 0x6fa57c)
    static let flowerCentre = adaptive(0x5c4436, 0x5c4436)
    static let petalCoral = adaptive(0xd88560, 0xe3a081)
    static let petalPink = adaptive(0xc97a8d, 0xdda0ae)
    static let petalGold = adaptive(0xdfae4c, 0xe6bf6c)
    static let petalBlue = adaptive(0x8089bd, 0xa3abd6)
    static let petalPurple = adaptive(0x9a78a8, 0xbd9fc9)
    static let petalEdge = Color.black.opacity(0.15)
}

extension GoalPlantVariety {
    var petal: Color {
        switch self {
        case .daisy: return GoalPalette.petalCoral
        case .tulip: return GoalPalette.petalPink
        case .sunflower: return GoalPalette.petalGold
        case .bluebell: return GoalPalette.petalBlue
        case .lupin: return GoalPalette.petalPurple
        }
    }

    var name: String { rawValue.capitalized }
}
