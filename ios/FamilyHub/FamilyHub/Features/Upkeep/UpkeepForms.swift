import SwiftUI
import FamilyHubKit

struct UpkeepFormView: View {
    @Bindable var model: UpkeepViewModel
    let job: UpkeepJob?
    @State private var draft: UpkeepDraft
    @State private var isSaving = false
    @State private var confirmDelete = false
    @Environment(\.dismiss) private var dismiss

    init(model: UpkeepViewModel, job: UpkeepJob?) {
        self.model = model
        self.job = job
        _draft = State(initialValue: job.map { UpkeepDraft($0) } ?? UpkeepDraft())
    }

    /// Keeps an unusual repeat that was saved somewhere else.
    private var repeatChoices: [Int] {
        let choices = [0, 3, 6, 12, 24]
        return choices.contains(draft.repeatMonths) ? choices : (choices + [draft.repeatMonths]).sorted()
    }

    var body: some View {
        NavigationStack {
            Form {
                if job == nil { ideasSection }
                Section {
                    TextField("Name", text: $draft.name)
                    DatePicker("Due", selection: $draft.due, displayedComponents: .date)
                    Picker("Repeats", selection: $draft.repeatMonths) {
                        ForEach(repeatChoices, id: \.self) { Text(UpkeepDates.repeatText($0)).tag($0) }
                    }
                }
                .listRowBackground(AppTheme.surface)
                Section("Optional") {
                    PoundsField(title: "Usual cost", amount: $draft.cost)
                    TextField("Who to call", text: $draft.contact)
                }
                .listRowBackground(AppTheme.surface)
                if job != nil {
                    Section { Button("Delete", role: .destructive) { confirmDelete = true }.foregroundStyle(AppTheme.destructive) }
                        .listRowBackground(AppTheme.surface)
                }
            }
            .sheetForm(title: job == nil ? "Add to upkeep" : "Edit upkeep", isSaving: isSaving, canSave: draft.request != nil, save: save)
            .confirmationDialog("Delete \(job?.name ?? "this")?", isPresented: $confirmDelete, titleVisibility: .visible) {
                Button("Delete", role: .destructive, action: delete)
            } message: {
                Text("Its history stays under Done.")
            }
            .errorAlert($model.actionError)
        }
    }

    private var ideasSection: some View {
        Section("Ideas") {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(spacing: 8) {
                    ForEach(UpkeepIdea.all) { idea in
                        let isChosen = draft.name == idea.name
                        Button(idea.name) { draft.use(idea) }
                            .buttonStyle(.plain)
                            .font(.subheadline.weight(.medium))
                            .foregroundStyle(isChosen ? AppTheme.onAccent : AppTheme.accent)
                            .padding(.horizontal, 16)
                            .frame(minHeight: 44)
                            .background(isChosen ? AppTheme.accent : AppTheme.sage, in: Capsule())
                            .accessibilityAddTraits(isChosen ? .isSelected : [])
                    }
                }
            }
            .listRowInsets(EdgeInsets())
        }
        .listRowBackground(Color.clear)
    }

    private func save() {
        guard let request = draft.request else { return }
        submit { await model.save(request, id: job?.id) }
    }

    private func delete() {
        guard let job else { return }
        submit { await model.delete(id: job.id) }
    }

    private func submit(_ operation: @escaping () async -> Bool) {
        isSaving = true
        Task {
            if await operation() { dismiss() }
            isSaving = false
        }
    }
}

struct UpkeepDoneView: View {
    @Bindable var model: UpkeepViewModel
    let job: UpkeepJob
    /// One ID for the whole form, so saving again after a lost connection does not count twice.
    @State private var completionID = UUID().uuidString
    @State private var doneOn = Date()
    @State private var cost: String
    @State private var isSaving = false
    @Environment(\.dismiss) private var dismiss

    init(model: UpkeepViewModel, job: UpkeepJob) {
        self.model = model
        self.job = job
        _cost = State(initialValue: job.costPence > 0 ? Money.editable(job.costPence) : "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    DatePicker("Done on", selection: $doneOn, in: ...Date(), displayedComponents: .date)
                    PoundsField(title: "Cost", amount: $cost)
                } footer: {
                    Text(nextText)
                }
                .listRowBackground(AppTheme.surface)
            }
            .sheetForm(title: job.name, isSaving: isSaving, canSave: UpkeepDraft.pence(cost) != nil, save: save)
            .errorAlert($model.actionError)
        }
    }

    private var nextText: String {
        guard job.repeatMonths > 0 else { return "It doesn’t repeat, so it moves to Done." }
        return "Next one: \(UpkeepDates.text(UpkeepDates.adding(months: job.repeatMonths, to: APIDate.dayString(doneOn))))."
    }

    private func save() {
        guard let pence = UpkeepDraft.pence(cost) else { return }
        let completion = UpkeepCompletion(id: completionID, doneOn: APIDate.dayString(doneOn), costPence: pence)
        isSaving = true
        Task {
            if await model.complete(job, completion) { dismiss() }
            isSaving = false
        }
    }
}
