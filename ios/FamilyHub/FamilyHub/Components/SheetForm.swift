import SwiftUI

/// The shared frame for a form in a sheet: a title, Cancel, and Save that shows progress.
struct SheetForm: ViewModifier {
    let title: String
    let isSaving: Bool
    let canSave: Bool
    let save: () -> Void
    @Environment(\.dismiss) private var dismiss

    func body(content: Content) -> some View {
        content
            .disabled(isSaving)
            .appListStyle()
            .scrollDismissesKeyboard(.interactively)
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() }.disabled(isSaving) }
                ToolbarItem(placement: .confirmationAction) {
                    if isSaving {
                        ProgressView()
                    } else {
                        Button("Save", action: save).buttonStyle(AppCommitButtonStyle()).disabled(!canSave)
                    }
                }
            }
            .interactiveDismissDisabled(isSaving)
    }
}

extension View {
    func sheetForm(title: String, isSaving: Bool, canSave: Bool, save: @escaping () -> Void) -> some View {
        modifier(SheetForm(title: title, isSaving: isSaving, canSave: canSave, save: save))
    }
}

/// A row for typing an amount in pounds.
struct PoundsField: View {
    let title: String
    @Binding var amount: String

    var body: some View {
        LabeledContent(title) {
            HStack(spacing: 2) {
                Text("£").accessibilityHidden(true)
                TextField("0", text: $amount)
                    .keyboardType(.decimalPad)
                    .fixedSize()
                    .accessibilityLabel("\(title) in pounds")
            }
        }
    }
}
