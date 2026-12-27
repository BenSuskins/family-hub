import XCTest
import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

private final class CommuteURLProtocol: StubURLProtocol, @unchecked Sendable {
    override class func respond(to request: URLRequest) throws -> Response {
        let query = URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems ?? []
        let count = query.first { $0.name == "count" }?.value
        let pathComponents = request.url!.path.split(separator: "/")
        let origin = pathComponents.count == 7 ? String(pathComponents[4]) : ""
        let destination = pathComponents.count == 7 ? String(pathComponents[6]) : ""
        let authorized = request.value(forHTTPHeaderField: "Authorization") == "Bearer fixture-token"
        let valid = request.httpMethod == "GET" && request.url?.path == "/api/commute/trains/from/\(origin)/to/\(destination)" && count == "3"
        let response = fixture.replacingOccurrences(of: "ORIGIN_CODE", with: origin)
            .replacingOccurrences(of: "DESTINATION_CODE", with: destination)
        return (!authorized ? 401 : valid ? 200 : 503, Data(response.utf8), [:])
    }

    private static let fixture = #"""
    {"origin":{"code":"ORIGIN_CODE"},"destination":{"code":"DESTINATION_CODE"},"generatedAt":"2026-10-21T07:30:00+01:00","fetchedAt":"2026-10-21T06:30:01.123456Z","timezone":"Europe/London","trains":[
      {"serviceId":"late","operator":"Greater Anglia","platform":"1","status":"delayed","scheduledDeparture":"08:03","expectedDeparture":"08:08","scheduledArrival":"08:58","expectedArrival":"09:03","cancellationReason":null,"delayReason":"A signal fault"},
      {"serviceId":"cancelled","operator":"Greater Anglia","platform":null,"status":"cancelled","scheduledDeparture":"08:21","expectedDeparture":null,"scheduledArrival":"09:15","expectedArrival":null,"cancellationReason":"A train fault","delayReason":null},
      {"serviceId":"unknown","operator":"Greater Anglia","platform":null,"status":"unknown","scheduledDeparture":null,"expectedDeparture":null,"scheduledArrival":null,"expectedArrival":null,"cancellationReason":null,"delayReason":null}
    ]}
    """#
}

final class CommuteAPIClientTests: XCTestCase {
    @MainActor
    func testBothDirectionsUseTheAuthenticatedTrainContract() async throws {
        let client = CommuteURLProtocol.makeClient(host: "commute.example")
        for (origin, destination) in [("KEL", "LST"), ("LST", "KEL")] {
            let board = try await client.fetchCommuteTrains(from: origin, to: destination, count: 3)
            XCTAssertEqual(board.origin.code, origin)
            XCTAssertEqual(board.destination.code, destination)
            XCTAssertEqual(board.trains.count, 3)
            XCTAssertEqual(board.trains[0].departure.original, "08:03")
            XCTAssertEqual(board.trains[1].statusLabel, "Cancelled")
            XCTAssertNil(board.trains[1].platform)
            XCTAssertEqual(board.trains[2].departure.display, "Time unavailable")
            XCTAssertNotNil(APIDate.parse(board.fetchedAt))
            XCTAssertEqual(board.fetchedDate?.timeIntervalSince1970 ?? 0, 1_792_564_201.123456, accuracy: 0.001)
        }
        do {
            _ = try await client.fetchCommuteTrains(from: "KEL", to: "LST", count: 1)
            XCTFail("Expected the provider failure to reach the caller")
        } catch {
            guard case .server(let status, _) = APIError.from(error) else { return XCTFail("Expected a server error") }
            XCTAssertEqual(status, 503)
        }
    }

    @MainActor
    func testLiveCommuteContractWhenConfigured() async throws {
        let environment = ProcessInfo.processInfo.environment
        guard let base = environment["FAMILY_HUB_COMMUTE_TEST_URL"],
              let token = environment["FAMILY_HUB_COMMUTE_TEST_TOKEN"], let url = URL(string: base) else {
            throw XCTSkip("Set the commute test URL and token to check the live API.")
        }
        let provider = StaticTokenProvider(token: token)
        let client = APIClient(baseURL: url, tokenProvider: provider, retryPolicy: .none)
        for (origin, destination) in [("KEL", "LST"), ("LST", "KEL")] {
            let board = try await client.fetchCommuteTrains(from: origin, to: destination, count: 3)
            XCTAssertEqual(board.origin.code, origin)
            XCTAssertEqual(board.destination.code, destination)
            XCTAssertLessThanOrEqual(board.trains.count, 3)
            XCTAssertEqual(board.timezone, "Europe/London")
            XCTAssertNotNil(APIDate.parse(board.fetchedAt))
        }
    }
}
