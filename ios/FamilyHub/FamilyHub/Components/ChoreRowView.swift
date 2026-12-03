import SwiftUI
import FamilyHubKit

struct ChoreRowView: View {
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    let chore: Chore
    let user: User?
    let apiClient: any APIClientProtocol
    let onComplete: () -> Void
    var onSkip: (() -> Void)?
    var isPending = false
    var isConfirmed = false
    var minHeight: CGFloat = 56
    @State private var confirmsSkip = false

    private var isComplete: Bool { chore.status == .completed || isConfirmed }

    var body: some View {
        HStack(spacing: 12) {
            if !dynamicTypeSize.isAccessibilitySize {
                UserAvatar(user: user, size: 32, apiClient: apiClient).accessibilityHidden(true)
            }

            VStack(alignment: .leading, spacing: 2) {
                Text(chore.name)
                    .font(.body.weight(.medium))
                    .strikethrough(isComplete)
                    .foregroundStyle(isComplete ? .tertiary : .primary)
                    .fixedSize(horizontal: false, vertical: true)
                Text(user?.name ?? "Unassigned")
                    .font(.footnote)
                    .foregroundStyle(AppTheme.secondary)
                if let date = chore.formattedDueDate {
                    Text("Due \(date)")
                        .font(.caption)
                        .foregroundStyle(chore.status == .overdue ? AppTheme.destructive : AppTheme.secondary)
                } else if chore.status == .overdue {
                    Text("Overdue")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(AppTheme.destructive)
                }
            }

            Spacer(minLength: 0)

            if onSkip != nil {
                Menu {
                    Button("Skip this task", systemImage: "forward.end") { confirmsSkip = true }
                    Link("Chore setup", destination: URL(string: "familyhub://chores")!)
                } label: {
                    Image(systemName: "ellipsis").frame(width: 44, height: 44)
                }
                .disabled(isPending)
                .accessibilityLabel("Actions for \(chore.name)")
            }

            Button(action: onComplete) {
                Group {
                    if isPending && !isComplete {
                        ProgressView().controlSize(.small)
                    } else {
                        CheckCircleView(isSelected: isComplete)
                    }
                }
                .frame(width: 44, height: 44)
            }
            .buttonStyle(.borderless)
            .accessibilityLabel(isComplete ? "Completed \(chore.name)" : "Complete \(chore.name)")
            .accessibilityValue(isPending && !isComplete ? "Saving" : "")
            .disabled(isPending || isComplete)
            .sensoryFeedback(.success, trigger: isComplete) { _, completed in completed }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(minHeight: minHeight)
        .confirmationDialog("Skip \(chore.name)?", isPresented: $confirmsSkip, titleVisibility: .visible) {
            Button("Skip task") { onSkip?() }
        } message: {
            Text("This records the task as skipped. A repeating chore moves to its next scheduled task.")
        }
    }
}
