import Foundation

/// A colour parsed from the `RRGGBB` strings the server stores for calendars, as plain components.
/// Foundation-only, so the Linux CI job can test the parsing.
public struct HexColor: Equatable {
    public let red: Double
    public let green: Double
    public let blue: Double

    /// Parses `#RRGGBB` or `RRGGBB`, either case. Returns nil for anything
    /// else — a three-digit short form, a colour name, an empty string — so
    /// callers fall back to their own tint rather than drawing black.
    public init?(hex: String) {
        let cleaned = hex
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "#", with: "")
        guard cleaned.count == 6, let rgb = UInt64(cleaned, radix: 16) else { return nil }
        red = Double((rgb >> 16) & 0xFF) / 255
        green = Double((rgb >> 8) & 0xFF) / 255
        blue = Double(rgb & 0xFF) / 255
    }
}
