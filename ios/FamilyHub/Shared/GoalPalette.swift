import SwiftUI
import FamilyHubKit

/// Flower colours, shared by the app and the widgets. Muted to sit beside the app's sage and clay.
enum GoalPalette {
    static let leaf = Color(light: 0x5c9468, dark: 0x6fa57c)
    static let flowerCentre = Color(light: 0x5c4436, dark: 0x5c4436)
    static let petalCoral = Color(light: 0xd88560, dark: 0xe3a081)
    static let petalPink = Color(light: 0xc97a8d, dark: 0xdda0ae)
    static let petalGold = Color(light: 0xdfae4c, dark: 0xe6bf6c)
    static let petalBlue = Color(light: 0x8089bd, dark: 0xa3abd6)
    static let petalPurple = Color(light: 0x9a78a8, dark: 0xbd9fc9)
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
