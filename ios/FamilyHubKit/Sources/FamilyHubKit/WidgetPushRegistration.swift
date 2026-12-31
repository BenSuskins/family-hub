import Foundation

/// Tells the server where to send widget refreshes. Both the app and the widget extension do this,
/// because WidgetKit gives a new token to whichever of them is running.
///
/// Failures are left alone: an older server has no such address, and widgets still refresh by themselves.
public enum WidgetPushRegistration {
    public static func register(token: Data, bundle: Bundle, client: any APIClientProtocol, defaults: UserDefaults? = SharedContainer.defaults) async {
        guard client.serverIdentifier != nil, let id = deviceID(in: defaults) else { return }
        let device = NotificationDevice(id: id, token: token.map { String(format: "%02x", $0) }.joined(), environment: environment(of: bundle))
        try? await client.registerWidgetDevice(device)
    }

    public static func remove(client: any APIClientProtocol, defaults: UserDefaults? = SharedContainer.defaults) async {
        guard client.serverIdentifier != nil, let id = defaults?.string(forKey: SharedContainer.Key.widgetDeviceID) else { return }
        try? await client.removeWidgetDevice(id: id)
    }

    /// Apple has separate push servers for development builds.
    public static func environment(of bundle: Bundle) -> String {
        bundle.object(forInfoDictionaryKey: "APNsEnvironment") as? String == "development" ? "sandbox" : "production"
    }

    private static func deviceID(in defaults: UserDefaults?) -> String? {
        guard let defaults else { return nil }
        if let id = defaults.string(forKey: SharedContainer.Key.widgetDeviceID) { return id }
        let id = UUID().uuidString
        defaults.set(id, forKey: SharedContainer.Key.widgetDeviceID)
        return id
    }
}
