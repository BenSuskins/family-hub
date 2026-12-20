import Foundation
import FamilyHubKit

@Observable @MainActor
final class ConfigStore {
    var baseURL: String
    var clientID: String
    var authorizationEndpoint: String
    var tokenEndpoint: String

    var isConfigured: Bool {
        ![baseURL, clientID, authorizationEndpoint, tokenEndpoint]
            .contains(where: \.isEmpty)
    }

    private let defaults: UserDefaults

    // Avoid the Swift 6 isolated deinit runtime crash in synchronous callers.
    nonisolated deinit {}

    init(defaults: UserDefaults = SharedContainer.defaults ?? .standard) {
        self.defaults = defaults
        self.baseURL = defaults.string(forKey: SharedContainer.Key.baseURL) ?? ""
        self.clientID = defaults.string(forKey: "clientID") ?? ""
        self.authorizationEndpoint = defaults.string(forKey: "authorizationEndpoint") ?? ""
        self.tokenEndpoint = defaults.string(forKey: "tokenEndpoint") ?? ""
    }

    func applyDiscovery(_ result: OIDCDiscoveryResult) {
        clientID = result.clientID
        authorizationEndpoint = result.authorizationEndpoint.absoluteString
        tokenEndpoint = result.tokenEndpoint.absoluteString
    }

    func save() {
        defaults.set(baseURL, forKey: SharedContainer.Key.baseURL)
        defaults.set(clientID, forKey: "clientID")
        defaults.set(authorizationEndpoint, forKey: "authorizationEndpoint")
        defaults.set(tokenEndpoint, forKey: "tokenEndpoint")
        // The watch holds its own copy of the server URL; refresh it.
        PhoneWatchLink.shared.syncStoredCredentials()
        SiriEnvironment.refreshSuggestions()
    }
}
