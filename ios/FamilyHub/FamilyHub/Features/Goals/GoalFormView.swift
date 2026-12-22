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
    @State private var flower = GoalPlantVariety.daisy
    @State private var target = "3"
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
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private struct Step: Identifiable {
        let id = UUID()
        var milestoneID = ""
        var title = ""
    }

    private var isEditing: Bool { goal != nil }

    var body: some View {
        NavigationStack {
            Form {
                previewSection
                Section {
                    TextField("What do you want to do?", text: $title)
                        .font(.title3.weight(.semibold))
                        .accessibilityIdentifier("Goal title")
                }.listRowBackground(AppTheme.surface)
                flowerSection
                if !isEditing {
                    scheduleSection
                    trackingSection
                }
                measureSection
                assigneesSection
                Section("Why it matters") {
                    TextField("Optional. A note to your future self.", text: $notes, axis: .vertical).lineLimit(1...4)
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
                        Button(isEditing ? "Save" : "Plant") { Task { await save() } }
                            .buttonStyle(AppCommitButtonStyle())
                            .disabled(request == nil)
                    }
                }
            }
            .onAppear(perform: populate)
            .onChange(of: measure) { _, measure in
                // A number that suits counting rarely suits a savings goal.
                if !isEditing { target = measure == .count ? "3" : "" }
            }
            .errorAlert($model.actionError)
        }
    }

    private var scheduleSection: some View {
        Section {
            Picker("How often", selection: $period) {
                ForEach(GoalCadence.allCases, id: \.self) { Text($0.title).tag($0) }
            }
            .modifier(AdaptivePickerStyle(isAccessibilitySize: dynamicTypeSize.isAccessibilitySize))
            Picker("Starts", selection: $starts) {
                Text("This \(period.noun)").tag(GoalRequest.Starts.current)
                Text("Next \(period.noun)").tag(GoalRequest.Starts.next)
            }
            if measure != .value {
                Toggle("Repeat every \(period.noun)", isOn: $repeating)
            }
        } header: {
            Text("How often")
        } footer: {
            Text("Weeks run from Monday to Sunday.")
        }.listRowBackground(AppTheme.surface)
    }

    /// The goal as it would look on the Goals tab if it were saved now.
    private var preview: Goal {
        var goal = self.goal ?? Goal(id: "preview", title: "", openPeriods: [GoalPeriod(id: "preview", start: "", lastDay: "", target: 1)])
        let title = self.title.trimmingCharacters(in: .whitespacesAndNewlines)
        goal.title = title.isEmpty ? "Your goal" : title
        goal.flower = flower.rawValue
        goal.unit = measure == .count || measure == .value ? unit : ""
        goal.measure = measure
        guard !isEditing else {
            let index = goal.openPeriods.firstIndex(where: \.current) ?? goal.openPeriods.count - 1
            guard measure == .count, index >= 0, let target = GoalNumber.parse(target), target > 0 else { return goal }
            var period = goal.openPeriods[index]
            period.target = target
            period.fraction = min(period.progress / target, 1)
            if period.state == .active || period.state == .completed { period.state = period.progress >= target ? .completed : .active }
            goal.openPeriods[index] = period
            return goal
        }
        goal.openPeriods[0].target = measure == .milestones ? Double(max(steps.count, 1)) : GoalNumber.parse(target) ?? 1
        goal.openPeriods[0].startValue = GoalNumber.parse(startValue) ?? 0
        goal.openPeriods[0].progress = measure == .value ? goal.openPeriods[0].startValue : 0
        goal.openPeriods[0].pace.daysLeft = period == .weekly ? 7 : period == .monthly ? 30 : 365
        return goal
    }

    private var previewSection: some View {
        let layout = dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(alignment: .leading, spacing: 12)) : AnyLayout(HStackLayout(spacing: 16))
        return Section {
            layout {
                GoalCard(goal: preview, names: nil).frame(maxWidth: dynamicTypeSize.isAccessibilitySize ? .infinity : 166)
                Text(isEditing ? "Changes show here as you make them." : "This is how it will look on your Goals tab.")
                    .font(.subheadline).foregroundStyle(AppTheme.secondary)
            }
            .accessibilityHidden(true)
        }
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets())
    }

    private var flowerSection: some View {
        Section("Flower") {
            HStack(spacing: 6) {
                ForEach(GoalPlantVariety.allCases, id: \.self) { variety in
                    let isSelected = flower == variety
                    Button { flower = variety } label: {
                        GoalFlower(variety: variety, size: 38)
                            .frame(maxWidth: .infinity, minHeight: 56)
                            .background(AppTheme.iconBackground, in: RoundedRectangle(cornerRadius: 16))
                            .overlay { if isSelected { RoundedRectangle(cornerRadius: 16).strokeBorder(AppTheme.accent, lineWidth: 3) } }
                            .contentShape(RoundedRectangle(cornerRadius: 16))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(variety.name)
                    .accessibilityAddTraits(isSelected ? .isSelected : [])
                }
            }
            .padding(.vertical, 6)
            .listRowInsets(EdgeInsets(top: 6, leading: 12, bottom: 6, trailing: 12))
        }.listRowBackground(AppTheme.surface)
    }

    private var trackingSection: some View {
        Section("How will you track it?") {
            trackingRow(.count, title: "Counting up", example: "For example, run 3 times")
            trackingRow(.done, title: "Done or not", example: "For example, book the MOT")
            trackingRow(.milestones, title: "Steps", example: "For example, redecorate a room")
            trackingRow(.value, title: "Reaching a number", example: "For example, save £1,200")
        }.listRowBackground(AppTheme.surface)
    }

    private func trackingRow(_ option: GoalMeasure, title: String, example: String) -> some View {
        Button { measure = option } label: {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title).font(.body.weight(.medium)).foregroundStyle(AppTheme.ink)
                    Text(example).font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
                Spacer()
                if measure == option { Image(systemName: "checkmark").foregroundStyle(AppTheme.accent) }
            }
            .contentShape(Rectangle())
        }
        .accessibilityAddTraits(measure == option ? .isSelected : [])
    }

    @ViewBuilder
    private var measureSection: some View {
        switch measure {
        case .count:
            Section("Target") {
                countField
                unitField(prompt: "runs, books, miles")
            }.listRowBackground(AppTheme.surface)
        case .value:
            Section {
                numberField("Starting at", text: $startValue)
                numberField("Aiming for", text: $target)
                unitField(prompt: "£, kg")
            } header: {
                Text("Target")
            } footer: {
                Text("It can go down as well as up.")
            }.listRowBackground(AppTheme.surface)
        case .milestones:
            Section {
                ForEach($steps) { $step in
                    TextField("Step", text: $step.title)
                }
                .onDelete { steps.remove(atOffsets: $0) }
                Button("Add step", systemImage: "plus") { steps.append(Step()) }
            } header: {
                Text("Steps")
            } footer: {
                Text("Swipe a step to remove it.")
            }.listRowBackground(AppTheme.surface)
        case .done:
            EmptyView()
        }
    }

    private var countField: some View {
        HStack(spacing: 4) {
            Text("How many").accessibilityHidden(true)
            Spacer()
            countButton("Fewer", systemImage: "minus", by: -1)
            TextField("0", text: $target)
                .keyboardType(.decimalPad)
                .multilineTextAlignment(.center)
                .font(.headline)
                .frame(width: 72)
                .frame(minHeight: 44)
                .accessibilityLabel("How many")
            countButton("More", systemImage: "plus", by: 1)
        }
    }

    private func countButton(_ label: String, systemImage: String, by step: Double) -> some View {
        Button { target = GoalNumber.editingText(max(1, (GoalNumber.parse(target) ?? 0) + step)) } label: {
            Image(systemName: systemImage)
                .font(.headline)
                .foregroundStyle(AppTheme.accent)
                .frame(width: 44, height: 44)
                .background(AppTheme.sage, in: Circle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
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
            // Each new goal starts on a different flower.
            flower = GoalPlantVariety.allCases[model.goals.count % GoalPlantVariety.allCases.count]
            return
        }
        title = goal.title
        flower = goal.variety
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
        var request = GoalRequest(title: title, notes: notes, unit: unit, flower: flower.rawValue, assigneeIDs: assignees.sorted())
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
