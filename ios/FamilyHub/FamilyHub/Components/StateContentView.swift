import SwiftUI
import FamilyHubKit

struct StateContentView<T, Content: View>: View {
    let state: ViewState<T>
    let retry: () async -> Void
    var loadingTitle: LocalizedStringKey = "Loading"
    @ViewBuilder let content: (T) -> Content

    var body: some View {
        switch state {
        case .idle, .loading:
            ProgressView(loadingTitle)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 60)
        case .failed(let error):
            ErrorStateView(error: error, retry: retry)
        case .loaded(let value):
            content(value)
        }
    }
}
