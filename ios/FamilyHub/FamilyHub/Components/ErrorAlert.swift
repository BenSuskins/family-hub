import SwiftUI
import FamilyHubKit

private struct ErrorAlertModifier: ViewModifier {
    @Binding var error: APIError?

    func body(content: Content) -> some View {
        content.alert(
            "Something went wrong",
            isPresented: Binding(
                get: { error != nil },
                set: { if !$0 { error = nil } }
            ),
            presenting: error
        ) { _ in
            Button("OK", role: .cancel) { error = nil }
        } message: { error in
            Text(error.errorDescription ?? "Please try again.")
        }
    }
}

extension View {
    func errorAlert(_ error: Binding<APIError?>) -> some View {
        modifier(ErrorAlertModifier(error: error))
    }
}
