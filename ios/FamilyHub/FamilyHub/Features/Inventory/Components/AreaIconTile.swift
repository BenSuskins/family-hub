import SwiftUI
import FamilyHubKit

struct AreaIconTile: View {
    let icon: String
    let tint: String
    var size: CGFloat = AppMetrics.iconTile

    init(icon: String, tint: String, size: CGFloat = AppMetrics.iconTile) {
        self.icon = icon
        self.tint = tint
        self.size = size
    }

    init(area: InventoryArea, size: CGFloat = AppMetrics.iconTile) {
        self.icon = area.icon
        self.tint = area.tint
        self.size = size
    }

    var body: some View {
        RoundedRectangle(cornerRadius: AppRadius.control)
            .fill(AppTheme.iconBackground)
            .frame(width: size, height: size)
            .overlay {
                Image(systemName: InventoryStyle.symbol(icon))
                    .font(.system(size: size * 0.5, weight: .semibold))
                    .foregroundStyle(InventoryStyle.color(tint))
            }
    }
}
