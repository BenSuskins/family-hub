import SwiftUI
import FamilyHubKit

/// Reviews suggested meals for a week's empty days before anything is planned.
struct FillWeekSheet: View {
    @Bindable var model: FillWeekViewModel
    let apiClient: any APIClientProtocol
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        NavigationStack {
            StateContentView(state: model.state, retry: { await model.load() }) { slots in
                List {
                    Section {
                        Text("Suggestions for the empty days. Nothing changes until you save.")
                            .foregroundStyle(AppTheme.secondary)
                        mealTypePicker
                    }
                    .listRowBackground(Color.clear)
                    .listRowSeparator(.hidden)
                    .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
                    Section {
                        if slots.isEmpty {
                            Text(model.mealTypes.isEmpty ? "Choose a meal above." : "Every one of these is planned.")
                                .foregroundStyle(AppTheme.secondary)
                        }
                        ForEach(slots) { slotRow($0) }
                    }
                    .listRowBackground(AppTheme.surface)
                    rulesSection
                }
                .listStyle(.insetGrouped)
                .appListStyle()
                .safeAreaInset(edge: .bottom) { saveButton }
            }
            .disabled(model.isSaving)
            .groupedBackground()
            .navigationTitle("Fill my week")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Cancel") { dismiss() }.disabled(model.isSaving) }
            }
            .errorAlert($model.actionError)
            .interactiveDismissDisabled(model.isSaving)
        }
        .task { await model.load() }
    }

    private var mealTypePicker: some View {
        let layout = dynamicTypeSize.isAccessibilitySize ? AnyLayout(VStackLayout(spacing: 8)) : AnyLayout(HStackLayout(spacing: 8))
        return layout {
            ForEach(MealSlot.mealTypes, id: \.self) { mealType in
                let isOn = model.mealTypes.contains(mealType)
                Button { model.toggle(mealType: mealType) } label: {
                    Text(mealType.capitalized)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(isOn ? AppTheme.onAccent : AppTheme.ink)
                        .frame(maxWidth: .infinity, minHeight: 44)
                        .background(isOn ? AppTheme.accent : AppTheme.surface, in: Capsule())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(isOn ? .isSelected : [])
                .accessibilityIdentifier("Fill \(mealType)")
            }
        }
    }

    private func slotRow(_ slot: MealSlot) -> some View {
        let recipe = model.picks[slot]
        let day = APIDate.parse(slot.date) ?? Date()
        return HStack(spacing: 8) {
            if !dynamicTypeSize.isAccessibilitySize {
                if let recipe, recipe.hasImage {
                    RecipeThumbView(recipeID: recipe.id, apiClient: apiClient, size: AppMetrics.iconTile).accessibilityHidden(true)
                } else {
                    WarmIcon(symbol: "fork.knife")
                }
            }
            VStack(alignment: .leading, spacing: 2) {
                Text(day.formatted(.dateTime.weekday(.wide).day().month()) + (model.mealTypes.count > 1 ? " · " + slot.mealType.capitalized : ""))
                    .font(.caption).foregroundStyle(AppTheme.secondary)
                Text(title(slot, recipe)).font(.body.weight(.medium)).foregroundStyle(AppTheme.ink)
                Text(detail(slot, recipe)).font(.subheadline).foregroundStyle(AppTheme.secondary)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityElement(children: .combine)
            let meal = "\(day.formatted(.dateTime.weekday(.wide))) \(slot.mealType)"
            if recipe != nil {
                rowButton("Suggest something else for \(meal)", symbol: "shuffle") { model.swap(slot) }
                    .disabled(!model.canSwap(slot))
                rowButton("Leave \(meal) empty", symbol: "xmark") { model.toggleSkip(slot) }
            } else if model.skipped.contains(slot) {
                rowButton("Suggest something for \(meal)", symbol: "plus") { model.toggleSkip(slot) }
            }
        }
        .frame(minHeight: 52)
    }

    private func title(_ slot: MealSlot, _ recipe: Recipe?) -> String {
        recipe?.title ?? (model.skipped.contains(slot) ? "Left empty" : "No match")
    }

    private func detail(_ slot: MealSlot, _ recipe: Recipe?) -> String {
        guard let recipe else {
            return model.skipped.contains(slot) ? "You can plan it later" : "No \(slot.mealType) recipe fits the rules below"
        }
        let planned = recipe.timesPlanned.flatMap { count -> String? in
            count == 0 ? nil : count == 1 ? "Planned once" : "Planned \(count) times"
        }
        return [recipe.totalMinutes.map { "\($0) min" }, planned].compactMap { $0 }.joined(separator: " · ")
    }

    private func rowButton(_ label: String, symbol: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: symbol)
                .font(.body.weight(.semibold))
                .frame(width: 44, height: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.borderless)
        .foregroundStyle(AppTheme.accent)
        .accessibilityLabel(label)
    }

    private var rulesSection: some View {
        Section {
            Toggle(isOn: Binding(get: { model.rules.isQuickOnWeeknights }, set: { model.setQuickOnWeeknights($0) })) {
                Text("Quick on weeknights")
                Text("Monday to Thursday dinners take \(MealSuggester.quickMinutes) minutes or less")
            }
            Picker("Don’t repeat within", selection: Binding(get: { model.rules.repeatDays }, set: { model.setRepeatDays($0) })) {
                ForEach(FillWeekViewModel.repeatOptions, id: \.self) { days in
                    Text(days == 0 ? "The same week" : "\(days / 7) weeks").tag(days)
                }
            }
        } header: {
            Text("How it picks")
        } footer: {
            Text("Starts with the recipes you plan most. The quick rule leaves out recipes with no time set.")
        }
        .listRowBackground(AppTheme.surface)
    }

    private var saveButton: some View {
        Button {
            Task { if await model.save() != nil { dismiss() } }
        } label: {
            if model.isSaving {
                ProgressView()
            } else {
                Text(model.picks.isEmpty ? "Nothing to save" : model.picks.count == 1 ? "Save 1 meal" : "Save \(model.picks.count) meals")
            }
        }
        .buttonStyle(AppPrimaryButtonStyle())
        .disabled(model.picks.isEmpty)
        .pageMargin()
        .padding(.vertical, 12)
        .background(AppTheme.background)
        .accessibilityIdentifier("Save filled week")
    }
}
