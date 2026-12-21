import SwiftUI
import FamilyHubKit

/// Each person's own goal notifications.
struct GoalCheckInSettingsView: View {
    let apiClient: any APIClientProtocol
    @State private var saved: GoalPreferences?
    @State private var preferences = GoalPreferences()
    @State private var isSaving = false
    @State private var error: APIError?

    var body: some View {
        Form {
            Section {
                if saved != nil {
                    Toggle("Weekly check-in", isOn: $preferences.checkInEnabled)
                    if preferences.checkInEnabled {
                        Picker("Day", selection: $preferences.checkInWeekday) {
                            // Monday first, as in the goals week.
                            ForEach([2, 3, 4, 5, 6, 7, 1], id: \.self) { day in
                                Text(Calendar(identifier: .gregorian).weekdaySymbols[day - 1]).tag(day)
                            }
                        }
                        DatePicker("Time", selection: time, displayedComponents: .hourAndMinute)
                    }
                    Toggle("When someone gives me a goal", isOn: $preferences.notifyWhenAssigned)
                } else if error == nil {
                    ProgressView()
                } else {
                    Button("Retry") { Task { await load() } }
                }
                if let error { Text(error.localizedDescription).foregroundStyle(AppTheme.destructive) }
            } footer: {
                Text(saved?.pushAvailable == false
                     ? "The server needs Apple push credentials before these can be sent."
                     : "Only you receive these. To get them on this iPhone, turn on Receive notifications in your profile’s notification settings.")
            }
            .listRowBackground(AppTheme.surface)
            .disabled(isSaving)
        }
        // Times are household times, so show them exactly as they are stored.
        .environment(\.timeZone, TimeZone(secondsFromGMT: 0)!)
        .appListStyle()
        .navigationTitle("Goal notifications")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            Button("Save") { Task { await save() } }
                .buttonStyle(AppCommitButtonStyle())
                .disabled(saved == nil || preferences == saved || isSaving)
        }
        .task { await load() }
    }

    private static let clock: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.timeZone = TimeZone(secondsFromGMT: 0)
        formatter.dateFormat = "HH:mm"
        return formatter
    }()

    private var time: Binding<Date> {
        Binding(get: { Self.clock.date(from: preferences.checkInTime) ?? .now },
                set: { preferences.checkInTime = Self.clock.string(from: $0) })
    }

    private func load() async {
        guard saved == nil else { return }
        error = nil
        do {
            preferences = try await apiClient.fetchGoalPreferences()
            saved = preferences
        } catch {
            if !Task.isCancelled { self.error = .from(error) }
        }
    }

    private func save() async {
        isSaving = true
        defer { isSaving = false }
        error = nil
        do {
            preferences = try await apiClient.updateGoalPreferences(preferences)
            saved = preferences
        } catch { self.error = .from(error) }
    }
}
