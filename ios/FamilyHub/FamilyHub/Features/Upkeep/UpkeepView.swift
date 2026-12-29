import SwiftUI
import FamilyHubKit

/// Services, checks and renewals, soonest first.
struct UpkeepView: View {
    @Bindable var model: UpkeepViewModel
    @State private var isAdding = false
    @Environment(\.scenePhase) private var scenePhase

    var body: some View {
        StateContentView(state: model.state, retry: { await model.load() }, loadingTitle: "Loading home upkeep") { book in
            List {
                UpkeepUndoSection(model: model)
                jobsSection(book)
                laterSection(book)
                historySection(book)
            }
            .listStyle(.insetGrouped)
            .refreshable { await model.load() }
        }
        .appListStyle()
        .navigationTitle("Home upkeep")
        .toolbar {
            if case .loaded = model.state {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("New upkeep", systemImage: "plus") { isAdding = true }
                }
            }
        }
        .sheet(isPresented: $isAdding) { UpkeepFormView(model: model, job: nil) }
        // A form shows its own errors.
        .errorAlert(isAdding ? .constant(nil) : $model.actionError)
        .task { await model.load() }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await model.load() } } }
    }

    private func jobsSection(_ book: UpkeepBook) -> some View {
        let jobs = book.due(within: 30, of: model.today)
        return Section("Coming up") {
            if book.jobs.isEmpty {
                Text("Add the boiler, the car or a warranty.").foregroundStyle(AppTheme.secondary)
            } else if jobs.isEmpty {
                Text("Nothing due in the next month.").foregroundStyle(AppTheme.secondary)
            }
            ForEach(jobs) { UpkeepLink(job: $0, model: model) }
            Button("Add something", systemImage: "plus") { isAdding = true }.foregroundStyle(AppTheme.accent)
        }
        .listRowBackground(AppTheme.surface)
    }

    @ViewBuilder
    private func laterSection(_ book: UpkeepBook) -> some View {
        let jobs = book.jobs.filter { UpkeepDates.days(from: model.today, to: $0.dueDate) > 30 }
        if !jobs.isEmpty {
            Section("Later") {
                ForEach(jobs) { UpkeepLink(job: $0, model: model) }
            }
            .listRowBackground(AppTheme.surface)
        }
    }

    @ViewBuilder
    private func historySection(_ book: UpkeepBook) -> some View {
        if !book.history.isEmpty {
            let spent = book.spentInTheLastYear(to: model.today)
            Section {
                ForEach(book.history) { UpkeepEntryRow(entry: $0, title: $0.name, model: model) }
            } header: {
                Text("Done")
            } footer: {
                if spent > 0 { Text("\(Money.text(spent)) spent in the last 12 months.") }
            }
            .listRowBackground(AppTheme.surface)
        }
    }
}

private struct UpkeepLink: View {
    let job: UpkeepJob
    let model: UpkeepViewModel

    var body: some View {
        NavigationLink {
            UpkeepJobView(jobID: job.id, name: job.name, model: model)
        } label: {
            FeatureEntryLabel(title: job.name, subtitle: UpkeepDates.dueText(job.dueDate, today: model.today), systemImage: job.symbol)
        }
    }
}

struct UpkeepJobView: View {
    let jobID: String
    /// Kept for a job that has finished and left the list.
    let name: String
    @Bindable var model: UpkeepViewModel
    @State private var sheet: UpkeepSheet?

    private enum UpkeepSheet: String, Identifiable {
        case edit, done
        var id: String { rawValue }
    }

    var body: some View {
        let job = model.job(id: jobID)
        List {
            UpkeepUndoSection(model: model)
            if let job {
                detailsSection(job)
            } else {
                Section {
                    Text("There is nothing left to do here.").foregroundStyle(AppTheme.secondary)
                }
                .listRowBackground(AppTheme.surface)
            }
            historySection
        }
        .listStyle(.insetGrouped)
        .appListStyle()
        .navigationTitle(job?.name ?? name)
        .refreshable { await model.load() }
        .toolbar {
            if job != nil {
                ToolbarItem(placement: .topBarTrailing) { Button("Edit") { sheet = .edit } }
            }
        }
        .sheet(item: $sheet) { sheet in
            if let job {
                switch sheet {
                case .edit: UpkeepFormView(model: model, job: job)
                case .done: UpkeepDoneView(model: model, job: job)
                }
            }
        }
        .errorAlert(sheet == nil ? $model.actionError : .constant(nil))
    }

    private func detailsSection(_ job: UpkeepJob) -> some View {
        Section {
            LabeledContent("Due", value: UpkeepDates.text(job.dueDate))
            LabeledContent("Repeats", value: UpkeepDates.repeatText(job.repeatMonths))
            if job.costPence > 0 { LabeledContent("Usual cost", value: Money.text(job.costPence)) }
            if !job.contact.isEmpty { LabeledContent("Who to call", value: job.contact).textSelection(.enabled) }
            Button("Mark as done", systemImage: "checkmark") { sheet = .done }.foregroundStyle(AppTheme.accent)
        } header: {
            Text(UpkeepDates.dueText(job.dueDate, today: model.today))
        }
        .listRowBackground(AppTheme.surface)
    }

    @ViewBuilder
    private var historySection: some View {
        let history = model.history(jobID: jobID)
        if !history.isEmpty {
            Section("History") {
                ForEach(history) { UpkeepEntryRow(entry: $0, title: UpkeepDates.text($0.doneOn), model: model) }
            }
            .listRowBackground(AppTheme.surface)
        }
    }
}

private struct UpkeepEntryRow: View {
    let entry: UpkeepEntry
    let title: String
    let model: UpkeepViewModel

    var body: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                if title == entry.name {
                    Text(UpkeepDates.text(entry.doneOn)).font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
            }
            Spacer(minLength: 8)
            if entry.costPence > 0 { Text(Money.text(entry.costPence)).monospacedDigit() }
        }
        .accessibilityElement(children: .combine)
        .swipeActions { removeButton }
        .contextMenu { removeButton }
    }

    private var removeButton: some View {
        Button("Remove", systemImage: "trash", role: .destructive) { Task { await model.undoCompletion(entryID: entry.id) } }
    }
}

private struct UpkeepUndoSection: View {
    let model: UpkeepViewModel

    var body: some View {
        if let undo = model.undo {
            Section {
                HStack {
                    Text("\(undo.name) marked as done").foregroundStyle(AppTheme.secondary)
                    Spacer()
                    Button("Undo") { Task { await model.undoCompletion(entryID: undo.entryID) } }
                        .buttonStyle(.borderless)
                        .fontWeight(.semibold)
                        .accessibilityLabel("Undo \(undo.name)")
                }
            }
            .listRowBackground(AppTheme.surface)
        }
    }
}

/// What is overdue or due soon, on Home. Hidden when there is nothing.
struct TodayUpkeepCard: View {
    let model: UpkeepViewModel
    let navigation: AppNavigation
    private static let limit = 3

    var body: some View {
        let jobs = model.book.reminders(on: model.today)
        if !jobs.isEmpty {
            VStack(alignment: .leading, spacing: 0) {
                HomeSectionHeader(title: "Home upkeep") {
                    Button { navigation.openUpkeep() } label: {
                        Text("View all").font(.subheadline.weight(.medium)).foregroundStyle(AppTheme.accent)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("View all home upkeep")
                }
                VStack(spacing: 0) {
                    ForEach(Array(jobs.prefix(Self.limit).enumerated()), id: \.element.id) { index, job in
                        if index > 0 { Divider().padding(.leading, AppMetrics.dividerInset(after: AppMetrics.iconTile)) }
                        NavigationLink {
                            UpkeepJobView(jobID: job.id, name: job.name, model: model)
                        } label: {
                            FeatureEntryLabel(title: job.name, subtitle: UpkeepDates.dueText(job.dueDate, today: model.today), systemImage: job.symbol)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 4)
                    }
                }
                .groupedCard()
                .pageMargin()
            }
        }
    }
}
