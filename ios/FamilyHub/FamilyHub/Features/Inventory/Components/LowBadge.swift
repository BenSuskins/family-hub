import SwiftUI

struct LowBadge: View {
    var body: some View {
        Text("Low")
            .font(.caption.weight(.bold))
            .textCase(.uppercase)
            .kerning(0.3)
            .foregroundStyle(InventoryStyle.low)
            .padding(.horizontal, 6)
            .padding(.vertical, 1)
            .background(InventoryStyle.low.opacity(0.14), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
    }
}
