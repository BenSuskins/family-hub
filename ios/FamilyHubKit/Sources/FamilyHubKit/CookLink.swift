import Foundation

/// A web page for one recipe. It stops working after a few hours.
public struct CookLink: Codable, Equatable, Sendable {
    public let path: String
    public let expiresAt: String

    public init(path: String, expiresAt: String) {
        self.path = path
        self.expiresAt = expiresAt
    }

    /// Handoff raises an exception for anything but a web address, so this returns nil instead.
    public func url(server: String?) -> URL? {
        guard let server, let base = URL(string: server), ["http", "https"].contains(base.scheme?.lowercased()), base.host != nil else { return nil }
        return base.appending(path: path)
    }
}
