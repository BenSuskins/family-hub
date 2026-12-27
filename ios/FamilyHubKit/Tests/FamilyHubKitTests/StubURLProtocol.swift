import Foundation
#if canImport(FoundationNetworking)
import FoundationNetworking
#endif
@testable import FamilyHubKit

/// Answers every request in a session. A test overrides `respond` with the server it needs.
class StubURLProtocol: URLProtocol, @unchecked Sendable {
    typealias Response = (status: Int, data: Data, headers: [String: String])

    /// The client keeps only a weak reference to its provider.
    private static let signedIn = StaticTokenProvider(token: "fixture-token")

    class func respond(to request: URLRequest) throws -> Response { (404, Data(), [:]) }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func startLoading() {
        do {
            let (status, data, headers) = try Self.respond(to: request)
            let fields = ["Content-Type": "application/json"].merging(headers) { _, new in new }
            let response = HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: "HTTP/1.1", headerFields: fields)!
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            client?.urlProtocol(self, didLoad: data)
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }
    override func stopLoading() {}

    static func makeClient(host: String, provider: StaticTokenProvider? = nil) -> APIClient {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [Self.self]
        return APIClient(baseURL: URL(string: "https://\(host)")!, session: URLSession(configuration: configuration), tokenProvider: provider ?? signedIn, retryPolicy: .none)
    }
}

extension URLRequest {
    /// URLSession hands a stub the body as a stream.
    var sentBody: Data {
        if let httpBody { return httpBody }
        guard let stream = httpBodyStream else { return Data() }
        stream.open()
        defer { stream.close() }
        var result = Data()
        var buffer = [UInt8](repeating: 0, count: 1024)
        while stream.hasBytesAvailable {
            let count = stream.read(&buffer, maxLength: buffer.count)
            if count <= 0 { break }
            result.append(buffer, count: count)
        }
        return result
    }
}
