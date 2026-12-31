import XCTest
import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

private final class ReminderHTTPFixture: @unchecked Sendable {
    private let lock = NSLock()
    private var settings = ChoreReminders(pushAvailable: true)
    private var devices: [String: String] = [:]

    func respond(_ request: URLRequest) throws -> (Int, Data) {
        lock.lock()
        defer { lock.unlock() }
        guard request.value(forHTTPHeaderField: "Authorization") == "Bearer fixture-token" else { return (401, Data()) }
        if request.url?.path == "/api/chore-reminders" {
            if request.httpMethod == "PATCH" {
                let body = try XCTUnwrap(JSONSerialization.jsonObject(with: request.sentBody) as? [String: Any])
                settings.enabled = try XCTUnwrap(body["enabled"] as? Bool)
                settings.times = try XCTUnwrap(body["times"] as? [String])
            }
            return (200, try JSONEncoder().encode(settings))
        }
        let identifier = request.url!.lastPathComponent
        switch request.httpMethod {
        case "PUT":
            let body = try XCTUnwrap(JSONSerialization.jsonObject(with: request.sentBody) as? [String: Any])
            guard body["environment"] as? String == "sandbox", let token = body["token"] as? String else { return (400, Data()) }
            devices[identifier] = token
        case "DELETE": devices.removeValue(forKey: identifier)
        default: return (404, Data())
        }
        return (204, Data())
    }

    func token(for identifier: String) -> String? {
        lock.lock()
        defer { lock.unlock() }
        return devices[identifier]
    }
}

private final class ReminderURLProtocol: StubURLProtocol, @unchecked Sendable {
    static let fixture = ReminderHTTPFixture()
    override class func respond(to request: URLRequest) throws -> Response {
        let (status, data) = try fixture.respond(request)
        return (status, data, [:])
    }
}

final class ReminderAPIClientTests: XCTestCase {
    func testSettingsAndDeviceLifecycleUseTheAuthenticatedWireContract() async throws {
        let client = ReminderURLProtocol.makeClient(host: "reminders.example")
        var settings = try await client.fetchChoreReminders()
        XCTAssertEqual(settings.times, ["10:00", "16:30"])
        settings.enabled = true
        settings.times = ["09:00", "18:00"]
        try await client.updateChoreReminders(settings)
        let updated = try await client.fetchChoreReminders()
        XCTAssertEqual(updated, settings)
        try await client.registerNotificationDevice(NotificationDevice(id: "phone", token: "abcd", environment: "sandbox"))
        XCTAssertEqual(ReminderURLProtocol.fixture.token(for: "phone"), "abcd")
        try await client.registerNotificationDevice(NotificationDevice(id: "phone", token: "ef01", environment: "sandbox"))
        XCTAssertEqual(ReminderURLProtocol.fixture.token(for: "phone"), "ef01")
        try await client.removeNotificationDevice(id: "phone")
        XCTAssertNil(ReminderURLProtocol.fixture.token(for: "phone"))
    }

    func testWidgetsKeepOneDeviceAsTheirTokenChanges() async throws {
        let client = ReminderURLProtocol.makeClient(host: "reminders.example")
        let defaults = try XCTUnwrap(UserDefaults(suiteName: UUID().uuidString))
        let bundle = try Self.developmentBundle()
        await WidgetPushRegistration.register(token: Data([0xab, 0x01]), bundle: bundle, client: client, defaults: defaults)
        let id = try XCTUnwrap(defaults.string(forKey: SharedContainer.Key.widgetDeviceID))
        XCTAssertEqual(ReminderURLProtocol.fixture.token(for: id), "ab01")
        await WidgetPushRegistration.register(token: Data([0xcd]), bundle: bundle, client: client, defaults: defaults)
        XCTAssertEqual(ReminderURLProtocol.fixture.token(for: id), "cd")
        await WidgetPushRegistration.remove(client: client, defaults: defaults)
        XCTAssertNil(ReminderURLProtocol.fixture.token(for: id))
    }

    /// The fixture accepts only sandbox devices, so this also covers the push environment.
    private static func developmentBundle() throws -> Bundle {
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent("\(UUID().uuidString).bundle")
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let info = try PropertyListSerialization.data(fromPropertyList: ["APNsEnvironment": "development"], format: .xml, options: 0)
        try info.write(to: folder.appendingPathComponent("Info.plist"))
        return try XCTUnwrap(Bundle(url: folder))
    }
}
