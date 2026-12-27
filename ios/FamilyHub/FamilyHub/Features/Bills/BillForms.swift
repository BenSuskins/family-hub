import SwiftUI
import FamilyHubKit

struct BillFormView: View {
    @Bindable var model: BillsViewModel
    let bill: Bill?
    @State private var draft: BillDraft
    @State private var isSaving = false
    @State private var confirmDelete = false
    @FocusState private var nameFocused: Bool
    @Environment(\.dismiss) private var dismiss

    init(model: BillsViewModel, bill: Bill?) {
        self.model = model
        self.bill = bill
        _draft = State(initialValue: bill.map { BillDraft($0) } ?? BillDraft())
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Bill") {
                    TextField("Name", text: $draft.name).focused($nameFocused)
                }
                .listRowBackground(AppTheme.surface)
                AmountSection(title: "How often", period: $draft.period, amount: $draft.amount, footer: draft.hint)
                detailsSection
                if bill != nil {
                    Section { Button("Delete bill", role: .destructive) { confirmDelete = true }.foregroundStyle(AppTheme.destructive) }
                        .listRowBackground(AppTheme.surface)
                }
            }
            .billForm(title: bill == nil ? "Add a bill" : "Edit bill", isSaving: isSaving, canSave: draft.request != nil, save: save)
            .confirmationDialog("Delete \(bill?.name ?? "this bill")?", isPresented: $confirmDelete, titleVisibility: .visible) {
                Button("Delete bill", role: .destructive, action: delete)
            }
            .onAppear { nameFocused = bill == nil }
            .errorAlert($model.actionError)
        }
    }

    private var detailsSection: some View {
        Section {
            Picker(draft.period == .monthly ? "Comes out on the" : "Comes out in", selection: $draft.due) {
                Text("Not set").tag(0)
                ForEach(1...(draft.period == .monthly ? 31 : 12), id: \.self) { due in
                    Text(Bill.dueText(due, period: draft.period) ?? "").tag(due)
                }
            }
            Picker("Type", selection: $draft.category) {
                ForEach(BillCategory.allCases, id: \.self) { Text($0.title).tag($0) }
            }
            if model.book.people.count > 1 {
                Picker("Who it’s for", selection: $draft.userID) {
                    Text("Everyone").tag(String?.none)
                    ForEach(model.book.people, id: \.userID) { Text(model.name($0.userID)).tag(String?.some($0.userID)) }
                }
            }
        }
        .listRowBackground(AppTheme.surface)
    }

    private func save() {
        guard let request = draft.request else { return }
        submit { await model.save(request, id: bill?.id) }
    }

    private func delete() {
        guard let bill else { return }
        submit { await model.delete(id: bill.id) }
    }

    private func submit(_ operation: @escaping () async -> Bool) {
        isSaving = true
        Task {
            if await operation() { dismiss() }
            isSaving = false
        }
    }
}

struct PayFormView: View {
    @Bindable var model: BillsViewModel
    let userID: String
    private let isNew: Bool
    @State private var amount: String
    @State private var period: BillPeriod
    @State private var isSaving = false
    @State private var confirmRemove = false
    @Environment(\.dismiss) private var dismiss

    init(model: BillsViewModel, userID: String) {
        self.model = model
        self.userID = userID
        let person = model.book.people.first { $0.userID == userID }
        isNew = person == nil
        _amount = State(initialValue: person.map { $0.payPence > 0 ? Money.editable($0.payPence) : "" } ?? "")
        _period = State(initialValue: person?.period ?? .monthly)
    }

    var body: some View {
        NavigationStack {
            Form {
                AmountSection(title: "\(model.name(userID))’s take-home pay", period: $period, amount: $amount,
                              footer: "After tax and pension. Everyone who signs in to your Family Hub can see this.")
                if !isNew {
                    Section { Button("Remove from bills", role: .destructive) { confirmRemove = true }.foregroundStyle(AppTheme.destructive) }
                        .listRowBackground(AppTheme.surface)
                }
            }
            .billForm(title: isNew ? "Add pay" : "Edit pay", isSaving: isSaving, canSave: Money.pence(from: amount) != nil, save: save)
            .confirmationDialog("Remove \(model.name(userID)) from bills?", isPresented: $confirmRemove, titleVisibility: .visible) {
                Button("Remove from bills", role: .destructive) { submit { await model.removePerson(userID: userID) } }
            } message: {
                Text("This deletes their pay. Bills that were only theirs become shared, and shared bills are split equally.")
            }
            .errorAlert($model.actionError)
        }
    }

    private func save() {
        guard let pence = Money.pence(from: amount) else { return }
        submit { await model.savePay(PayRequest(payPence: pence, period: period), userID: userID) }
    }

    private func submit(_ operation: @escaping () async -> Bool) {
        isSaving = true
        Task {
            if await operation() { dismiss() }
            isSaving = false
        }
    }
}

struct BillSplitView: View {
    @Bindable var model: BillsViewModel
    private let people: [BillPerson]
    @State private var split: BillSplit
    /// The first person's percentage. A custom split is only offered to two people.
    @State private var share: Double
    @State private var isSaving = false
    @Environment(\.dismiss) private var dismiss

    init(model: BillsViewModel) {
        self.model = model
        people = model.book.people
        let isCustom = model.book.split == .custom && people.count == 2
        _split = State(initialValue: model.book.split == .custom && !isCustom ? .equal : model.book.split)
        _share = State(initialValue: isCustom ? Double(model.book.people[0].share) : 50)
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("Split", selection: $split) {
                        Text("Equally").tag(BillSplit.equal)
                        Text("By income").tag(BillSplit.income)
                        if people.count == 2 { Text("Your own split").tag(BillSplit.custom) }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                } footer: {
                    Text(split == .income ? "Whoever earns more pays more of the shared bills." : "This only changes the breakdown.")
                }
                .listRowBackground(AppTheme.surface)
                if split == .custom {
                    Section {
                        Slider(value: $share, in: 0...100, step: 5) { Text("\(model.name(people[0].userID))’s share") }
                            .accessibilityValue("\(Int(share)) percent")
                        LabeledContent(model.name(people[0].userID), value: "\(Int(share))%")
                        LabeledContent(model.name(people[1].userID), value: "\(100 - Int(share))%")
                    }
                    .listRowBackground(AppTheme.surface)
                }
            }
            .billForm(title: "Split shared bills", isSaving: isSaving, canSave: true, save: save)
            .errorAlert($model.actionError)
        }
    }

    private func save() {
        let shares = split == .custom ? [people[0].userID: Int(share), people[1].userID: 100 - Int(share)] : nil
        isSaving = true
        Task {
            if await model.saveSplit(BillSplitRequest(split: split, shares: shares)) { dismiss() }
            isSaving = false
        }
    }
}

/// An amount of money and whether it is for a month or a year.
private struct AmountSection: View {
    let title: String
    @Binding var period: BillPeriod
    @Binding var amount: String
    let footer: String?

    var body: some View {
        Section {
            SegmentedControl(options: BillPeriod.allCases, selection: $period, label: \.title).labelsHidden()
            LabeledContent("Amount") {
                HStack(spacing: 2) {
                    Text("£").accessibilityHidden(true)
                    TextField("0", text: $amount)
                        .keyboardType(.decimalPad)
                        .fixedSize()
                        .accessibilityLabel("Amount in pounds")
                }
            }
        } header: {
            Text(title)
        } footer: {
            if let footer { Text(footer) }
        }
        .listRowBackground(AppTheme.surface)
    }
}

private extension View {
    func billForm(title: String, isSaving: Bool, canSave: Bool, save: @escaping () -> Void) -> some View {
        modifier(BillFormStyle(title: title, isSaving: isSaving, canSave: canSave, save: save))
    }
}

private struct BillFormStyle: ViewModifier {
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
