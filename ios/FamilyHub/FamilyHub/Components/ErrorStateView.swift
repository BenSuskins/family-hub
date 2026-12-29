import SwiftUI
import FamilyHubKit

/// Initial load failure after the networking layer has exhausted its automatic retries.
struct ErrorStateView: View {
    let error: APIError
    let retry: () async -> Void

    @State private var isRetrying = false

    private var systemImage: String {
        switch error {
        case .offline:      return "wifi.slash"
        case .timedOut:     return "clock.badge.exclamationmark"
        case .unauthorized: return "person.crop.circle.badge.exclamationmark"
        default:            return "exclamationmark.triangle"
        }
    }

    var body: some View {
        ContentUnavailableView {
            Label(error.errorDescription ?? "Something went wrong", systemImage: systemImage)
        } description: {
            if let suggestion = error.recoverySuggestion {
                Text(suggestion)
            }
        } actions: {
            Button {
                Task {
                    isRetrying = true
                    await retry()
                    isRetrying = false
                }
            } label: {
                if isRetrying {
                    ProgressView()
                } else {
                    Text("Try Again")
                }
            }
            .buttonStyle(AppCommitButtonStyle())
            .disabled(isRetrying)
        }
    }
}
