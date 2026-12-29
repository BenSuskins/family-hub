import SwiftUI
import FamilyHubKit
import UserNotifications

/// Every notification choice: this iPhone, the person's own goals, and the family's reminders.
struct NotificationSettingsView: View {
    let apiClient: any APIClientProtocol
    let isAdmin: Bool

    @State private var notifications = ChoreNotificationManager.shared
    @State private var goals: AutoSavedSetting<GoalPreferences>
    @State private var chores: AutoSavedSetting<ChoreReminders>
    @State private var bins: AutoSavedSetting<BinScheduleSettings>
    @State private var upkeep: AutoSavedSetting<UpkeepReminders>
    @State private var isDeviceReady = false
    @State private var isChangingDevice = false
    @State private var actionError: APIError?
    @State private var permissionDescription = "Checking…"
    @Environment(\.scenePhase) private var scenePhase

    /// Long enough for a time wheel to settle before its value is saved.
    private static let timeSaveDelay = Duration.milliseconds(600)

    init(apiClient: any APIClientProtocol, isAdmin: Bool) {
        self.apiClient = apiClient
        self.isAdmin = isAdmin
        _goals = State(initialValue: AutoSavedSetting(
            fetch: { try await apiClient.fetchGoalPreferences() },
            store: { try await apiClient.updateGoalPreferences($0) }
        ))
        _chores = State(initialValue: AutoSavedSetting(
            isValid: { $0.hasDistinctTimes },
            fetch: { try await apiClient.fetchChoreReminders() },
            store: { reminders in
                try await apiClient.updateChoreReminders(reminders)
                return reminders
            }
        ))
        _bins = State(initialValue: AutoSavedSetting(
            fetch: { try await apiClient.fetchBinSchedule() },
            store: { try await apiClient.updateBinReminders(enabled: $0.enabled) }
        ))
        _upkeep = State(initialValue: AutoSavedSetting(
            fetch: { try await apiClient.fetchUpkeep().reminders },
            store: { reminders in
                try await apiClient.updateUpkeepReminders(reminders)
                return reminders
            }
        ))
    }

    var body: some View {
        Form {
            deviceSection
            goalsSection
            choresSection
            upkeepSection
            binsSection
        }
        // Times are household times, so show them exactly as they are stored.
        .environment(\.timeZone, .gmt)
        .appListStyle()
        .navigationTitle("Notifications")
        .navigationBarTitleDisplayMode(.large)
        .errorAlert($actionError)
        .task { await prepareDevice() }
        .task { await goals.load() }
        .task { await chores.load() }
        .task { await bins.load() }
        .task { await upkeep.load() }
        .onChange(of: scenePhase) { _, phase in if phase == .active { Task { await refreshPermission() } } }
    }

    private var deviceSection: some View {
        Section {
            Toggle("Receive notifications", isOn: Binding(
                get: { notifications.isEnabled },
                set: { enabled in Task { await setDeviceEnabled(enabled) } }
            ))
            .disabled(!isDeviceReady || isChangingDevice || apiClient.serverIdentifier == nil)
            Button {
                guard let url = URL(string: UIApplication.openNotificationSettingsURLString) else { return }
                UIApplication.shared.open(url)
            } label: {
                HStack {
                    LabeledContent("Permission", value: permissionDescription)
                    Image(systemName: "arrow.up.forward")
                        .font(.footnote)
                        .foregroundStyle(AppTheme.secondary)
                        .accessibilityHidden(true)
                }
                .contentShape(.rect)
            }
            .buttonStyle(.plain)
            .accessibilityHint("Opens iPhone Settings")
            .accessibilityIdentifier("Open iPhone Notification Settings")
            if notifications.isEnabled && !notifications.isRegistered {
                Text("Connecting this iPhone for notifications…")
                    .foregroundStyle(AppTheme.secondary)
            }
            if let error = notifications.actionError {
                Text(error.localizedDescription).foregroundStyle(AppTheme.destructive)
                Button("Retry Connection") { Task { await setDeviceEnabled(true) } }
            }
        } header: { Text("This iPhone") } footer: {
            Text(apiClient.serverIdentifier == nil
                 ? "Demo mode cannot register this iPhone for notifications."
                 : "Turn this on to get family messages and everything below on this iPhone.")
        }.listRowBackground(AppTheme.surface)
    }

    private var goalsSection: some View {
        Section {
            if let preferences = goals.value {
                Toggle("Weekly check-in", isOn: Binding(
                    get: { preferences.checkInEnabled },
                    set: { enabled in goals.edit { $0.checkInEnabled = enabled } }
                ))
                if preferences.checkInEnabled {
                    Picker("Day", selection: Binding(
                        get: { preferences.checkInWeekday },
                        set: { day in goals.edit { $0.checkInWeekday = day } }
                    )) {
                        // Monday first, as in the goals week.
                        ForEach([2, 3, 4, 5, 6, 7, 1], id: \.self) { day in
                            Text(Calendar(identifier: .gregorian).weekdaySymbols[day - 1]).tag(day)
                        }
                    }
                    DatePicker("Time", selection: Binding(
                        get: { HouseholdClock.date(from: preferences.checkInTime) },
                        set: { date in
                            goals.edit(savingAfter: Self.timeSaveDelay) { $0.checkInTime = HouseholdClock.string(from: date) }
                        }
                    ), displayedComponents: .hourAndMinute)
                }
                Toggle("When someone gives me a goal", isOn: Binding(
                    get: { preferences.notifyWhenAssigned },
                    set: { enabled in goals.edit { $0.notifyWhenAssigned = enabled } }
                ))
            }
            status(of: goals)
        } header: { Text("Your goals") } footer: {
            Text(goals.value?.pushAvailable == false
                 ? "The server needs Apple push credentials before these can be sent."
                 : "Only you receive these.")
        }.listRowBackground(AppTheme.surface)
    }

    private var choresSection: some View {
        Section {
            if let reminders = chores.value {
                Toggle("Chore reminders", isOn: Binding(
                    get: { reminders.enabled },
                    set: { enabled in chores.edit { $0.enabled = enabled } }
                ))
                .accessibilityIdentifier("Family Reminders")
                .disabled(!isAdmin || !reminders.pushAvailable)
                Group {
                    DatePicker("First reminder", selection: choreTime(0, in: reminders), displayedComponents: .hourAndMinute)
                    DatePicker("Second reminder", selection: choreTime(1, in: reminders), displayedComponents: .hourAndMinute)
                }
                .disabled(!isAdmin)
                if !reminders.hasDistinctTimes {
                    Text("Choose two different times to save this change.")
                        .foregroundStyle(AppTheme.destructive)
                }
                LabeledContent("Time zone", value: reminders.timezone)
            }
            status(of: chores)
        } header: { Text("Family reminders") } footer: {
            if chores.value?.pushAvailable == false {
                Text("The server needs Apple push credentials before family reminders can start.")
            }
        }.listRowBackground(AppTheme.surface)
    }

    private var upkeepSection: some View {
        Section {
            if let reminders = upkeep.value {
                Toggle("Home upkeep", isOn: Binding(
                    get: { reminders.enabled },
                    set: { enabled in upkeep.edit { $0.enabled = enabled } }
                ))
                .accessibilityIdentifier("Upkeep Reminders")
                if reminders.enabled {
                    Picker("How early", selection: Binding(
                        get: { reminders.leadDays },
                        set: { days in upkeep.edit { $0.leadDays = days } }
                    )) {
                        ForEach(UpkeepReminders.leadChoices, id: \.self) { Text(UpkeepReminders.title(leadDays: $0)).tag($0) }
                    }
                }
            }
            status(of: upkeep)
        } footer: {
            Text(upkeep.value?.pushAvailable == false
                 ? "Shows what is due soon on Home. The server needs Apple push credentials before it can also notify you."
                 : "Shows what is due soon on Home, and notifies everyone at 9am then and on the day it is due.")
        }
        .disabled(!isAdmin)
        .listRowBackground(AppTheme.surface)
    }

    private var binsSection: some View {
        Section {
            if let schedule = bins.value {
                Toggle("Bin reminders at 7pm", isOn: Binding(
                    get: { schedule.enabled },
                    set: { enabled in bins.edit { $0 = $0.with(enabled: enabled) } }
                ))
                .accessibilityIdentifier("Bin Reminders")
                .disabled(!isAdmin || schedule.collectionCount == 0 || !schedule.pushAvailable)
            }
            status(of: bins)
        } footer: {
            VStack(alignment: .leading, spacing: 4) {
                if bins.value?.collectionCount == 0 {
                    Text(isAdmin
                         ? "Upload a calendar in Settings > Bin collections before turning on bin reminders."
                         : "Bin reminders need a collection calendar from an admin.")
                }
                Text(isAdmin
                     ? "Family reminders apply to everyone."
                     : "Family reminders apply to everyone. Only an admin can change them.")
            }
        }.listRowBackground(AppTheme.surface)
    }

    @ViewBuilder
    private func status<Value>(of setting: AutoSavedSetting<Value>) -> some View {
        if let error = setting.error {
            Text(error.localizedDescription).foregroundStyle(AppTheme.destructive)
            if setting.value == nil { Button("Retry") { Task { await setting.load() } } }
        } else if setting.value == nil {
            ProgressView()
        }
    }

    private func choreTime(_ index: Int, in reminders: ChoreReminders) -> Binding<Date> {
        Binding(
            get: { HouseholdClock.date(from: reminders.times[index]) },
            set: { date in
                chores.edit(savingAfter: Self.timeSaveDelay) { $0.times[index] = HouseholdClock.string(from: date) }
            }
        )
    }

    private func refreshPermission() async {
        let status = await UNUserNotificationCenter.current().notificationSettings().authorizationStatus
        switch status {
        case .authorized, .provisional, .ephemeral: permissionDescription = "Allowed"
        case .denied: permissionDescription = "Off"
        case .notDetermined: permissionDescription = "Not requested"
        @unknown default: permissionDescription = "Unknown"
        }
    }

    private func prepareDevice() async {
        await refreshPermission()
        do {
            try await notifications.configure(apiClient: apiClient)
            isDeviceReady = true
        } catch {
            if !Task.isCancelled { actionError = .from(error) }
        }
    }

    private func setDeviceEnabled(_ enabled: Bool) async {
        isChangingDevice = true
        defer { isChangingDevice = false }
        do {
            if enabled { try await notifications.enable() }
            else { try await notifications.disable() }
        } catch { actionError = .from(error) }
        await refreshPermission()
    }
}

/// Converts the `HH:mm` household times the server stores to dates for a GMT time picker.
enum HouseholdClock {
    private static let formatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.timeZone = TimeZone(secondsFromGMT: 0)
        formatter.dateFormat = "HH:mm"
        return formatter
    }()

    static func date(from time: String) -> Date { formatter.date(from: time) ?? .now }
    static func string(from date: Date) -> String { formatter.string(from: date) }
}

extension ChoreReminders {
    /// The server needs two different times.
    var hasDistinctTimes: Bool { Set(times).count == times.count }
}

private extension BinScheduleSettings {
    func with(enabled: Bool) -> BinScheduleSettings {
        BinScheduleSettings(enabled: enabled, uploadedAt: uploadedAt, collectionCount: collectionCount, pushAvailable: pushAvailable)
    }
}
