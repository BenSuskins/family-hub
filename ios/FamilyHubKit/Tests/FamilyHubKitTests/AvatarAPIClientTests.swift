import XCTest
import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

private final class AvatarURLProtocol: StubURLProtocol, @unchecked Sendable {
    override class func respond(to request: URLRequest) throws -> Response {
        if request.httpMethod == "POST" {
            return (200, Data(#"{"ID":"one","Name":"Test User","Email":"","AvatarURL":"/avatar/one","Role":"member"}"#.utf8), [:])
        }
        let isUpdated = request.value(forHTTPHeaderField: "Authorization") == "Bearer after-upload"
        return (200, Data((isUpdated ? "new-photo" : "old-photo").utf8), [:])
    }
}

final class AvatarAPIClientTests: XCTestCase {
    @MainActor
    func testUploadedPhotoReplacesTheCachedPhoto() async throws {
        var token = "before-upload"
        let provider = StaticTokenProvider(read: { token })
        let client = AvatarURLProtocol.makeClient(host: "avatar.example", provider: provider)
        let previous = try await client.fetchUserAvatar(id: "one")
        XCTAssertEqual(previous, Data("old-photo".utf8))
        _ = try await client.uploadAvatar(imageData: Data("new-photo".utf8), mimeType: "image/png")
        token = "after-upload"
        let updated = try await client.fetchUserAvatar(id: "one")
        XCTAssertEqual(updated, Data("new-photo".utf8))
    }
}
