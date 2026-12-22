import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class FamilySettingsTests: XCTestCase {
    /// Keeps an edit's own save out of the way so a test can call `save()` itself.
    private let never = Duration.seconds(600)

    func testEditIsSaved() async {
        let client = FakeAPIClient()
        let setting = AutoSavedSetting<GoalPreferences>(
            fetch: { try await client.fetchGoalPreferences() },
            store: { try await client.updateGoalPreferences($0) }
        )
        await setting.load()
        setting.edit(savingAfter: never) { $0.checkInTime = "19:15" }
        await setting.save()
        XCTAssertEqual(client.goalPreferences.checkInTime, "19:15")
        XCTAssertEqual(setting.value?.checkInTime, "19:15")
        XCTAssertNil(setting.error)
    }

    func testFailedSaveGoesBackToTheSavedValue() async {
        let setting = AutoSavedSetting<Bool>(fetch: { false }, store: { _ in throw APIError.offline })
        await setting.load()
        setting.edit(savingAfter: never) { $0 = true }
        XCTAssertEqual(setting.value, true)
        await setting.save()
        XCTAssertEqual(setting.value, false)
        XCTAssertNotNil(setting.error)
    }

    func testRepeatedEditsSendOnlyTheLastValue() async throws {
        var stored: [Int] = []
        let saved = expectation(description: "saved")
        let setting = AutoSavedSetting<Int>(fetch: { 0 }, store: { value in
            stored.append(value)
            saved.fulfill()
            return value
        })
        await setting.load()
        for value in 1...5 { setting.edit(savingAfter: .milliseconds(50)) { $0 = value } }
        await fulfillment(of: [saved], timeout: 5)
        XCTAssertEqual(stored, [5])
    }

    func testEditMadeDuringASaveIsSentNext() async {
        var stored: [Int] = []
        var setting: AutoSavedSetting<Int>!
        setting = AutoSavedSetting<Int>(fetch: { 0 }, store: { value in
            if stored.isEmpty { setting.edit(savingAfter: .seconds(600)) { $0 = 2 } }
            stored.append(value)
            return value
        })
        await setting.load()
        setting.edit(savingAfter: never) { $0 = 1 }
        await setting.save()
        XCTAssertEqual(stored, [1, 2])
        XCTAssertEqual(setting.value, 2)
    }

    func testMatchingChoreTimesAreNotSent() async {
        let client = FakeAPIClient()
        let setting = AutoSavedSetting<ChoreReminders>(
            isValid: { $0.hasDistinctTimes },
            fetch: { try await client.fetchChoreReminders() },
            store: { reminders in
                try await client.updateChoreReminders(reminders)
                return reminders
            }
        )
        await setting.load()
        setting.edit(savingAfter: never) { $0.times[1] = $0.times[0] }
        await setting.save()
        XCTAssertEqual(client.choreReminders.times, ["10:00", "16:30"])
        XCTAssertEqual(setting.value?.times, ["10:00", "10:00"])
        setting.edit(savingAfter: never) { $0.times[1] = "17:00" }
        await setting.save()
        XCTAssertEqual(client.choreReminders.times, ["10:00", "17:00"])
    }

    func testHouseholdClockKeepsStoredTimes() {
        XCTAssertEqual(HouseholdClock.string(from: HouseholdClock.date(from: "16:30")), "16:30")
    }

    func testFamilyDetailsSavesNameAndMealWeekTogether() async throws {
        let client = FakeAPIClient()
        let model = FamilyDetailsViewModel(apiClient: client)
        await model.load()
        XCTAssertFalse(model.canSave)
        model.familyName = "  The Smiths "
        model.mealWeekStart = .monday
        XCTAssertTrue(model.canSave)
        let didSave = await model.save()
        XCTAssertTrue(didSave)
        let settings = try client.settingsResult.get()
        XCTAssertEqual(settings.familyName, "The Smiths")
        XCTAssertEqual(settings.mealWeekStart, .monday)
    }

    func testFailedMealWeekKeepsTheEditForAnotherTry() async {
        let client = FakeAPIClient()
        client.updateMealWeekStartResult = .failure(APIError.offline)
        let model = FamilyDetailsViewModel(apiClient: client)
        await model.load()
        model.familyName = "The Smiths"
        model.mealWeekStart = .monday
        let didSave = await model.save()
        XCTAssertFalse(didSave)
        XCTAssertNotNil(model.actionError)
        XCTAssertEqual(model.mealWeekStart, .monday)
        XCTAssertTrue(model.canSave)
    }

    func testFamilyDetailsKeepsEditsWhenShownAgain() async {
        let model = FamilyDetailsViewModel(apiClient: FakeAPIClient())
        await model.load()
        model.familyName = "Draft"
        await model.load()
        XCTAssertEqual(model.familyName, "Draft")
    }
}
