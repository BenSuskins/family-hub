import XCTest
import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

private final class ChoreHTTPFixture: @unchecked Sendable {
    private let lock = NSLock()
    private var calls: [String] = []
    private let definition = #"{"ID":"bins","Chore":{"ID":"bins","Name":"Bins","Description":"","Status":"pending"},"CurrentTask":null,"Active":true,"DeletedAt":null}"#

    func respond(_ request: URLRequest) throws -> (Int, Data) {
        lock.lock()
        defer { lock.unlock() }
        guard request.value(forHTTPHeaderField: "Authorization") == "Bearer fixture-token" else { return (401, Data()) }
        let path = request.url!.path
        let method = request.httpMethod!
        calls.append("\(method) \(path)")
        let query = URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems ?? []
        if path == "/api/chore-history" {
            guard query.contains(URLQueryItem(name: "definition_id", value: "bins")),
                  query.contains(URLQueryItem(name: "cursor", value: "previous")) else { return (400, Data()) }
            return (200, Data(#"{"Items":[],"NextCursor":""}"#.utf8))
        }
        if method == "DELETE" || path.hasSuffix("/skip") { return (204, Data()) }
        if method == "GET" {
            guard query.contains(URLQueryItem(name: "include_inactive", value: "true")) else { return (400, Data()) }
            return (200, Data("[\(definition)]".utf8))
        }
        return (method == "POST" ? 201 : 200, Data(definition.utf8))
    }

    func requests() -> [String] {
        lock.lock()
        defer { lock.unlock() }
        return calls
    }
}

private final class ChoreURLProtocol: StubURLProtocol, @unchecked Sendable {
    static let fixture = ChoreHTTPFixture()
    override class func respond(to request: URLRequest) throws -> Response {
        let (status, data) = try fixture.respond(request)
        return (status, data, [:])
    }
}

final class ChoreAPIClientTests: XCTestCase {
    func testDefinitionHistoryAndSkipUseTheAuthenticatedContract() async throws {
        let client = ChoreURLProtocol.makeClient(host: "chores.example")
        let definitions = try await client.fetchChoreDefinitions(includeInactive: true, forceRefresh: true)
        XCTAssertEqual(definitions.first?.id, "bins")
        let request = ChoreRequest(name: "Bins", description: "", assignees: [])
        _ = try await client.createChoreDefinition(request)
        _ = try await client.updateChoreDefinition(id: "bins", request)
        try await client.skipChore(id: "task")
        let history = try await client.fetchChoreHistory(definitionID: "bins", cursor: "previous")
        XCTAssertTrue(history.items.isEmpty)
        try await client.deleteChoreDefinition(id: "bins")
        XCTAssertEqual(ChoreURLProtocol.fixture.requests(), ["GET /api/chore-definitions", "POST /api/chore-definitions", "PUT /api/chore-definitions/bins", "POST /api/chores/task/skip", "GET /api/chore-history", "DELETE /api/chore-definitions/bins"])
    }
}
