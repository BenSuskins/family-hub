import SwiftUI
import FamilyHubKit

struct ShoppingListView: View {
    @State private var model: ShoppingViewModel
    @State private var inventoryModel: InventoryViewModel
    @State private var newName = ""
    @State private var renameID: String?
    @State private var renameDraft = ""
    @FocusState private var renameFocused: Bool
    @FocusState private var addFocused: Bool
    @State private var deletingItem: ShoppingItem?
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var scenePhase
    @State private var isVisible = false

    init(apiClient: any APIClientProtocol, model: ShoppingViewModel? = nil) {
        _model = State(wrappedValue: model ?? ShoppingViewModel(apiClient: apiClient))
        _inventoryModel = State(wrappedValue: InventoryViewModel(apiClient: apiClient))
    }

    var body: some View {
        List {
            if !model.canEdit {
                Section {
                    if let date = model.capturedAt {
                        Label("Read-only copy", systemImage: "wifi.slash")
                        Text("Last updated \(date.formatted(date: .abbreviated, time: .shortened))")
                            .font(.caption).foregroundStyle(AppTheme.secondary)
                    } else {
                        if model.isLoading || !model.hasAttemptedLoad {
                            ProgressView("Loading shopping list")
                        } else {
                            Text("Shopping list unavailable.")
                        }
                    }
                    Button("Refresh") { Task { await model.load() } }
                }.listRowBackground(AppTheme.surface)
            }
            if model.canEdit || model.capturedAt != nil {
                Section {
                    Text("\(model.remainingCount) \(model.remainingCount == 1 ? "item" : "items") to buy")
                        .font(.subheadline).foregroundStyle(AppTheme.secondary)
                        .listRowInsets(EdgeInsets(top: 0, leading: 0, bottom: 0, trailing: 0))
                }.listRowBackground(Color.clear)
                Section {
                    HStack {
                        Button {
                            if newName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { addFocused = true }
                            else { add() }
                        } label: { Image(systemName: "plus").font(.title2) }
                        .frame(minWidth: 44, minHeight: 44)
                        .accessibilityLabel("Add item")
                        .buttonStyle(.borderless)
                        TextField("Item name", text: $newName, prompt: Text("Add an item"))
                            .focused($addFocused)
                            .accessibilityLabel("Item name")
                            .accessibilityIdentifier("Item name")
                            .submitLabel(.done)
                            .onSubmit { add() }
                    }
                    .disabled(!model.canEdit || model.changingIDs.contains("new-item"))
                }.listRowBackground(AppTheme.surface)
                Section {
                    if model.visibleItems.isEmpty { Text("The list is empty.").foregroundStyle(AppTheme.secondary) }
                    ForEach(model.visibleItems) { row($0) }
                }.listRowBackground(AppTheme.surface)
            }
        }
        .animation(reduceMotion ? nil : .snappy, value: model.visibleItems.map(\.id))
        .listStyle(.insetGrouped)
        .appListStyle()
        .navigationTitle("Shopping List")
        .onReceive(NotificationCenter.default.publisher(for: .familyHubIntentChanged)) { _ in Task { await refresh() } }
        .refreshable { await refresh() }
        .errorAlert(Binding(
            get: { model.error ?? inventoryModel.actionError },
            set: { if $0 == nil { model.error = nil; inventoryModel.actionError = nil } }
        ))
        .toolbar {
            if let item = model.items.first(where: { $0.id == renameID }) {
                ToolbarItemGroup(placement: .keyboard) {
                    Spacer()
                    Button("Done") { saveRename(item) }
                        .disabled(!canSaveRename(item))
                }
            }
        }
        .confirmationDialog("Delete \(deletingItem?.name ?? "item")?", isPresented: Binding(
            get: { deletingItem != nil }, set: { if !$0 { deletingItem = nil } }
        ), titleVisibility: .visible) {
            if let item = deletingItem {
                Button("Delete Item", role: .destructive) { Task { await model.remove(item) } }
            }
        }
        .onAppear { isVisible = true; model.expirePurchases() }
        .onDisappear { isVisible = false }
        .task(id: scenePhase == .active && isVisible) { [shouldRefresh = scenePhase == .active && isVisible] in
            guard shouldRefresh else { return }
            await refresh()
            var lastRefresh = Date.now
            while !Task.isCancelled {
                model.expirePurchases()
                if lastRefresh.timeIntervalSinceNow < -30 { await refresh(); lastRefresh = .now }
                do { try await Task.sleep(for: .milliseconds(200)) } catch { return }
            }
        }
    }

    private func refresh() async {
        await model.load()
        await inventoryModel.load()
    }

    private func add() {
        let name = newName
        Task {
            await model.add(name: name)
            if model.error == nil { newName = ""; addFocused = false }
        }
    }

    private func row(_ item: ShoppingItem) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center, spacing: 8) {
                Button { Task { _ = await model.toggle(item) } } label: {
                    Image(systemName: model.isPurchased(item) ? "checkmark.circle.fill" : "circle")
                        .font(.title2).frame(width: 44, height: 44)
                }
                .buttonStyle(.borderless)
                .accessibilityLabel(model.isPurchased(item) ? "Restore \(item.name)" : "Purchase \(item.name)")
                .disabled(!model.canEdit || renameID == item.id)
                if renameID == item.id {
                    TextField("Item name", text: $renameDraft, axis: .vertical)
                        .focused($renameFocused)
                        .accessibilityIdentifier("Rename item inline")
                        .submitLabel(.done)
                        .onSubmit { saveRename(item) }
                        .disabled(isSavingRename)
                } else {
                    itemButton(item)
                    itemActions(item)
                }
            }
            if renameID == item.id {
                if trimmedRename.utf8.count > 200 {
                    Text("Use a shorter item name.").font(.footnote).foregroundStyle(AppTheme.destructive)
                }
                renameActions(item)
            }
            if model.changingIDs.contains(item.id) && !model.isPurchased(item) { ProgressView("Saving…").font(.caption) }
            if let error = model.rowErrors[item.id] {
                Text(error.localizedDescription).font(.footnote).foregroundStyle(AppTheme.destructive)
            }
        }
        .padding(.vertical, 4)
    }

    private func itemButton(_ item: ShoppingItem) -> some View {
        Button { beginRename(item) } label: {
            VStack(alignment: .leading, spacing: 4) {
                Text(item.name).strikethrough(model.isPurchased(item))
                if model.isPurchased(item) {
                    TimelineView(.periodic(from: .now, by: 1)) { _ in
                        if model.changingIDs.contains(item.id) {
                            Text("Saving purchase…")
                        } else if let seconds = model.remainingUndoSeconds(for: item) {
                            Text(seconds > 0 ? "Hides in \(seconds)s" : "Hiding item…")
                        }
                    }.font(.caption).foregroundStyle(AppTheme.secondary)
                }
                if let area = inventoryModel.areas.first(where: { area in area.items.contains { $0.id == item.inventoryItemID } }) {
                    Text(area.name).font(.subheadline).foregroundStyle(AppTheme.secondary)
                }
            }
            .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Rename \(item.name)")
        .disabled(!model.canEdit || isSavingRename || model.changingIDs.contains(item.id))
    }

    @ViewBuilder
    private func itemActions(_ item: ShoppingItem) -> some View {
        if model.isPurchased(item) {
            Button("Undo") { Task { _ = await model.toggle(item) } }
                .buttonStyle(.borderless).frame(minWidth: 44, minHeight: 44)
                .disabled(!model.canEdit)
        } else {
            Menu {
                Button("Delete", role: .destructive) { deletingItem = item }
            } label: { Image(systemName: "ellipsis").frame(width: 44, height: 44) }
            .accessibilityLabel("Actions for \(item.name)")
            .disabled(!model.canEdit || model.changingIDs.contains(item.id))
        }
    }

    private var trimmedRename: String {
        renameDraft.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var isSavingRename: Bool {
        guard let renameID else { return false }
        return model.changingIDs.contains(renameID)
    }

    private func canSaveRename(_ item: ShoppingItem) -> Bool {
        renameID == item.id && model.canEdit && !isSavingRename &&
            !trimmedRename.isEmpty && trimmedRename.utf8.count <= 200
    }

    private func renameActions(_ item: ShoppingItem) -> some View {
        let layout = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .trailing, spacing: 4))
            : AnyLayout(HStackLayout(spacing: 12))
        return layout {
            Button {
                renameID = nil
                renameFocused = false
            } label: {
                Text("Cancel").frame(minWidth: 44, minHeight: 44)
            }
            .buttonStyle(.borderless)
            .disabled(isSavingRename)
            Button {
                saveRename(item)
            } label: {
                Text("Save").fontWeight(.semibold).frame(minWidth: 44, minHeight: 44)
            }
            .buttonStyle(.borderless)
            .accessibilityIdentifier("Save item name")
            .disabled(!canSaveRename(item))
        }
        .frame(maxWidth: .infinity, alignment: .trailing)
    }

    private func saveRename(_ item: ShoppingItem) {
        Task {
            guard canSaveRename(item) else { return }
            let name = trimmedRename
            if await model.rename(item, name: name), renameID == item.id {
                renameID = nil
                renameFocused = false
            }
        }
    }

    private func beginRename(_ item: ShoppingItem) {
        guard model.canEdit, !isSavingRename, !model.changingIDs.contains(item.id) else { return }
        renameID = item.id
        renameDraft = item.name
        renameFocused = true
    }
}
