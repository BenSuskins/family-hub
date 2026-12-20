import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class HomeViewModelTests: XCTestCase {
    func testDoesNotRestoreAnotherAccountsCachedProfile() async throws {
        let key = "cached_current_user"
        let previous = UserDefaults.standard.data(forKey: key)
        defer { UserDefaults.standard.set(previous, forKey: key) }
        let otherUser = User(id: "other", name: "Other User", email: "", avatarURL: "/avatar/other", role: "member")
        UserDefaults.standard.set(try JSONEncoder().encode(otherUser), forKey: key)
        let model = HomeViewModel(apiClient: FakeAPIClient())
        XCTAssertNil(model.currentUser)
    }

    func testLoadSuccess() async {
        let fake = FakeAPIClient()
        fake.dashboardResult = .success(DashboardStats(
            choresDueToday: 2,
            choresOverdue: 1,
            choresDueTodayList: [],
            choresOverdueList: [],
            mealsThisWeek: 0,
            todayMeals: []
        ))
        let viewModel = HomeViewModel(apiClient: fake)

        await viewModel.load()

        guard case .loaded(let stats) = viewModel.state else {
            XCTFail("expected loaded state, got \(viewModel.state)")
            return
        }
        XCTAssertEqual(stats.choresDueToday, 2)
        XCTAssertEqual(stats.choresOverdue, 1)
    }

    func testLoadFailure() async {
        let fake = FakeAPIClient()
        fake.dashboardResult = .failure(APIError.server(status: 500, serverMessage: nil))
        let viewModel = HomeViewModel(apiClient: fake)

        await viewModel.load()

        guard case .failed(let error) = viewModel.state else {
            XCTFail("expected failed state")
            return
        }
        if case .server(let code, _) = error {
            XCTAssertEqual(code, 500)
        } else {
            XCTFail("expected server error, got \(error)")
        }
    }

    func testPersonalChoresComeFirstWithoutHidingHouseholdWork() {
        let model = HomeViewModel(apiClient: FakeAPIClient())
        model.currentUser = User(id: "me", name: "Me", email: "", avatarURL: "", role: "member")
        model.completedChoreIDs = ["done"]
        let chores = ["shared", "other", "me", "done"].map { id in
            Chore(id: id, name: id, description: "", status: .pending, assignedToUserID: id == "shared" ? nil : id)
        }
        XCTAssertEqual(model.outstanding(chores).map(\.id), ["me", "other", "shared"])
        XCTAssertEqual(model.myOverdueChores(chores).map(\.id), ["me"])

        model.currentUser = User(id: "other", name: "Partner", email: "", avatarURL: "", role: "member")
        XCTAssertEqual(model.outstanding(chores).map(\.id), ["other", "me", "shared"])
        XCTAssertEqual(model.myOverdueChores(chores).map(\.id), ["other"])

        model.currentUser = nil
        XCTAssertEqual(model.outstanding(chores).map(\.id), ["shared", "other", "me"])
        XCTAssertTrue(model.myOverdueChores(chores).isEmpty)
    }

    func testLoadFetchesUsers() async {
        let fake = FakeAPIClient()
        fake.dashboardResult = .success(
            DashboardStats(choresDueToday: 1, choresOverdue: 0, choresDueTodayList: [], choresOverdueList: [], mealsThisWeek: 0, todayMeals: [])
        )
        fake.usersResult = .success([User(id: "u1", name: "Ben Suskins", email: "", avatarURL: "", role: "member")])
        let viewModel = HomeViewModel(apiClient: fake)

        await viewModel.load()

        XCTAssertEqual(viewModel.users["u1"]?.name, "Ben Suskins")
    }

    func testIndependentHomeFailuresKeepDashboardVisible() async {
        let fake = FakeAPIClient()
        fake.usersResult = .failure(APIError.offline)
        fake.dashboardResult = .success(DashboardStats(choresDueToday: 0, choresOverdue: 0,
            choresDueTodayList: [], choresOverdueList: [], mealsThisWeek: 0, todayMeals: [], unavailable: ["calendar"]))
        let viewModel = HomeViewModel(apiClient: fake)

        await viewModel.load()

        guard case .loaded(let stats) = viewModel.state else { return XCTFail("Dashboard remains visible") }
        XCTAssertEqual(stats.choresDueToday, 0)
        XCTAssertEqual(Set(viewModel.refreshErrors.keys), ["users"])
        XCTAssertFalse(stats.canPublishWidget)
    }

    func testCompleteChoreSuccess() async throws {
        let fake = FakeAPIClient()
        let chores = ["c1", "c2"].map { id in
            Chore(id: id, name: id, description: "", status: .pending)
        }
        fake.choresResult = .success(chores)
        fake.dashboardResult = .success(
            DashboardStats(choresDueToday: 2, choresOverdue: 0, choresDueTodayList: chores, choresOverdueList: [], mealsThisWeek: 0, todayMeals: [])
        )
        let viewModel = HomeViewModel(apiClient: fake)
        await viewModel.load()

        let result = await viewModel.completeChore(id: "c1")

        XCTAssertTrue(result)
        let savedChores = try await fake.fetchChores()
        XCTAssertEqual(savedChores.map(\.status), [.completed, .pending])
        XCTAssertEqual(viewModel.outstanding(chores).map(\.id), ["c2"])
    }

    func testCompleteChoreFailure() async {
        let fake = FakeAPIClient()
        fake.dashboardResult = .success(
            DashboardStats(choresDueToday: 0, choresOverdue: 0, choresDueTodayList: [], choresOverdueList: [], mealsThisWeek: 0, todayMeals: [])
        )
        fake.completeChoreResult = .failure(APIError.server(status: 500, serverMessage: nil))
        let viewModel = HomeViewModel(apiClient: fake)
        await viewModel.load()

        let result = await viewModel.completeChore(id: "c1")

        XCTAssertFalse(result)
        XCTAssertNotNil(viewModel.actionError)
        XCTAssertFalse(viewModel.completedChoreIDs.contains("c1"))
    }
}

@MainActor
final class HomeSkipTests: XCTestCase {
    func testSkipRefreshesTheDashboard() async {
        let fake = FakeAPIClient()
        let bins = Chore(id: "bins", name: "Bins", description: "", status: .overdue)
        fake.dashboardResult = .success(DashboardStats(choresDueToday: 0, choresOverdue: 1, choresDueTodayList: [], choresOverdueList: [bins], mealsThisWeek: 0, todayMeals: []))
        let model = HomeViewModel(apiClient: fake)
        await model.load()
        XCTAssertEqual(model.dashboard?.choresOverdue, 1)
        fake.dashboardResult = .success(DashboardStats(choresDueToday: 0, choresOverdue: 0, choresDueTodayList: [], choresOverdueList: [], mealsThisWeek: 0, todayMeals: []))
        let success = await model.skipChore(id: "bins")
        XCTAssertTrue(success)
        guard case .loaded(let stats) = model.state else { return XCTFail("Expected refreshed dashboard") }
        XCTAssertEqual(stats.choresOverdue, 0)
    }

    func testSkipFailureKeepsTheTaskVisible() async {
        let fake = FakeAPIClient()
        fake.skipChoreResult = .failure(APIError.offline)
        let model = HomeViewModel(apiClient: fake)
        let success = await model.skipChore(id: "bins")
        XCTAssertFalse(success)
        XCTAssertFalse(model.completedChoreIDs.contains("bins"))
        XCTAssertNotNil(model.actionError)
    }

    func testReminderOpensHomeAndRequestsFreshData() {
        let navigation = AppNavigation()
        navigation.selectedTab = .calendar
        let previous = navigation.rootRefreshID(for: .today)
        navigation.open(URL(string: "familyhub://today")!)
        XCTAssertEqual(navigation.selectedTab, .today)
        XCTAssertNotEqual(navigation.rootRefreshID(for: .today), previous)
    }
}
