import Foundation
import WidgetKit
import FamilyHubKit

/// WidgetKit calls this when the phone's widget push token changes. The server then asks the
/// widgets to reload soon after someone in the family changes something.
struct WidgetPushes: WidgetPushHandler {
    func pushTokenDidChange(_ pushInfo: WidgetPushInfo, widgets: [WidgetInfo]) {
        let token = pushInfo.token
        Task { @MainActor in
            guard let client = WidgetEnvironment.client() else { return }
            await WidgetPushRegistration.register(token: token, bundle: .main, client: client)
        }
    }
}
