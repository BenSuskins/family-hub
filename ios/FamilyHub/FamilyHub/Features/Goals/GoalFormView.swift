import SwiftUI
import FamilyHubKit

struct GoalFormView: View {
    @Bindable var model: GoalsViewModel
    /// The goal to edit, or nil to create one.
    var goal: Goal?

    @State private var title = ""
    @State private var notes = ""
    @State private var period = GoalCadence.weekly
    @State private var measure = GoalMeasure.count
    @State private var target = ""
    @State private var startValue = ""
    @State private var unit = ""
    @State private var repeating = true
    @State private var starts = GoalRequest.Starts.current
    @State private var sharing = GoalRequest.Sharing.together
    @State private var assignees: Set<String> = []
    @State private var steps: [Step] = [Step()]
    @State private var isSaving = false
    @State private var hasPopulated = false
    @Environment(\.dismiss) private var dismiss

    private struct Step: Identifiable {
        let id = UUID()
        var milestoneID = ""
        var title = ""
    }

    private var isEditing: Bool { goal != nil }

    var body: some View {
        NavigationStack {
            Form {
                Section("Goal") {
                    TextField("What do you want to do?", text: $title)
                        .accessibilityIdentifier("Goal title")
                }.listRowBackground(AppTheme.surface)
                if !isEditing { scheduleSection }
                measureSection
                assigneesSection
                Section("Notes · Optional") {
                    TextField("Why it matters, or how you’ll do it", text: $notes, axis: .vertical).lineLimit(1...4)
                }.listRowBackground(AppTheme.surface)
            }
            .appListStyle()
            .scrollDismissesKeyboard(.interactively)
            .disabled(isSaving)
            .interactiveDismissDisabled(isSaving)
            .navigationTitle(isEditing ? "Edit Goal" : "New Goal")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }.disabled(isSaving)
                }
                ToolbarItem(placement: .confirmationAction) {
                    if isSaving {
                        ProgressView()
                    } else {
                        Button("Save") { Task { await save() } }
                            .buttonStyle(AppCommitButtonStyle())
                            .disabled(request == nil)
                    }
                }
            }
            .onAppear(perform: populate)
            .errorAlert($model.actionError)
        }
    }

    private var scheduleSection: some View {
        Section {
            Picker("How often", selection: $period) {
                ForEach(GoalCadence.allCases, id: \.self) { Text($0.title).tag($0) }
            }
            .pickerStyle(.segmented)
            Picker("Starts", selection: $starts) {
                Text("This \(period.noun)").tag(GoalRequest.Starts.current)
                Text("Next \(period.noun)").tag(GoalRequest.Starts.next)
            }
            if measure != .value {
                Toggle("Repeat every \(period.noun)", isOn: $repeating)
            }
        } header: {
            Text("When")
        } footer: {
            Text("Weeks run from Monday to Sunday.")
        }.listRowBackground(AppTheme.surface)
    }

    @ViewBuilder
    private var measureSection: some View {
        Section {
            if !isEditing {
                Picker("Track by", selection: $measure) {
                    Text("Counting up").tag(GoalMeasure.count)
                    Text("Done or not").tag(GoalMeasure.done)
                    Text("Steps").tag(GoalMeasure.milestones)
                    Text("Reaching a number").tag(GoalMeasure.value)
                }
                .accessibilityIdentifier("Goal measure")
            }
            switch measure {
            case .count:
                numberField("Target", text: $target)
                unitField(prompt: "runs, books, miles")
            case .value:
                numberField("Starting at", text: $startValue)
                numberField("Aiming for", text: $target)
                unitField(prompt: "£, kg")
            case .milestones:
                ForEach($steps) { $step in
                    TextField("Step", text: $step.title)
                }
                .onDelete { steps.remove(atOffsets: $0) }
                Button("Add step", systemImage: "plus") { steps.append(Step()) }
            case .done:
                EmptyView()
            }
        } header: {
            Text("Progress")
        } footer: {
            switch measure {
            case .count: Text("For example, run 3 times a week.")
            case .done: Text("For example, book the MOT.")
            case .milestones: Text("For example, the steps to redecorate a room. Swipe to remove one.")
            case .value: Text("For example, savings from £2,000 to £5,000. It can go down as well as up.")
            }
        }.listRowBackground(AppTheme.surface)
    }

    private func numberField(_ label: String, text: Binding<String>) -> some View {
        LabeledContent(label) {
            TextField("0", text: text)
                .keyboardType(.numbersAndPunctuation)
                .multilineTextAlignment(.trailing)
                .accessibilityLabel(label)
        }
    }

    private func unitField(prompt: String) -> some View {
        LabeledContent("Unit") {
            TextField(prompt, text: $unit)
                .multilineTextAlignment(.trailing)
                .textInputAutocapitalization(.never)
                .accessibilityLabel("Unit")
        }
    }

    private var assigneesSection: some View {
        Section {
            ForEach(model.people) { user in
                Button {
                    if assignees.contains(user.id) { assignees.remove(user.id) } else { assignees.insert(user.id) }
                } label: {
                    HStack {
                        UserAvatar(user: user, size: 32, apiClient: model.apiClient)
                        Text(user.name).foregroundStyle(AppTheme.ink)
                        Spacer()
                        if assignees.contains(user.id) {
                            Image(systemName: "checkmark").foregroundStyle(AppTheme.accent)
                        }
                    }
                }
                .accessibilityAddTraits(assignees.contains(user.id) ? .isSelected : [])
            }
            if !isEditing && assignees.count > 1 {
                Picker("Progress", selection: $sharing) {
                    Text("Together").tag(GoalRequest.Sharing.together)
                    Text("Each").tag(GoalRequest.Sharing.each)
                }
                .pickerStyle(.segmented)
            }
        } header: {
            Text("Who")
        } footer: {
            if !isEditing && assignees.count > 1 {
                Text(sharing == .together ? "Everyone adds to one shared total." : "Each person gets their own copy of this goal.")
            }
        }.listRowBackground(AppTheme.surface)
    }

    private func populate() {
        guard !hasPopulated else { return }
        hasPopulated = true
        model.actionError = nil
        guard let goal else {
            if let currentUserID = model.currentUserID { assignees = [currentUserID] }
            return
        }
        title = goal.title
        notes = goal.notes
        period = goal.period
        measure = goal.measure
        target = GoalNumber.editingText(goal.target)
        startValue = GoalNumber.editingText(goal.startValue)
        unit = goal.unit
        repeating = goal.repeating
        assignees = Set(goal.assigneeIDs)
        steps = goal.milestones.map { Step(milestoneID: $0.id, title: $0.title) }
    }

    /// Nil until the form is complete. The server checks the same rules.
    private var request: GoalRequest? {
        let title = self.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !title.isEmpty, !assignees.isEmpty else { return nil }
        var request = GoalRequest(title: title, notes: notes, unit: unit, assigneeIDs: assignees.sorted())
        switch measure {
        case .count:
            guard let value = GoalNumber.parse(target), value > 0 else { return nil }
            request.target = value
        case .value:
            guard let value = GoalNumber.parse(target), let start = GoalNumber.parse(startValue), value != start else { return nil }
            request.target = value
            request.startValue = start
        case .milestones:
            request.milestones = steps.compactMap { step in
                let title = step.title.trimmingCharacters(in: .whitespacesAndNewlines)
                return title.isEmpty ? nil : GoalMilestone(id: step.milestoneID, title: title)
            }
            guard !request.milestones.isEmpty else { return nil }
        case .done:
            break
        }
        if !isEditing {
            request.period = period
            request.measure = measure
            request.repeating = repeating && measure != .value
            request.sharing = assignees.count > 1 ? sharing : .together
            request.starts = starts
        }
        return request
    }

    private func save() async {
        guard let request else { return }
        isSaving = true
        defer { isSaving = false }
        let saved: Bool
        if let goal {
            saved = await model.update(id: goal.id, request)
        } else {
            saved = await model.create(request)
        }
        if saved { dismiss() }
    }
}
