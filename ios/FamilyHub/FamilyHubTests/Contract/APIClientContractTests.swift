import XCTest
@testable import FamilyHub
import FamilyHubKit

@MainActor
final class DemoAPIClientContractTests: XCTestCase {
    private func makeClient() -> any APIClientProtocol {
        DemoAPIClient()
    }

    func test_commuteReturnsTheRequestedRouteAndCount() async throws {
        let client = makeClient()
        for (origin, destination) in [("KEL", "LST"), ("LST", "KEL")] {
            let board = try await client.fetchCommuteTrains(from: origin, to: destination, count: 2)
            XCTAssertEqual(board.origin.code, origin)
            XCTAssertEqual(board.destination.code, destination)
            XCTAssertLessThanOrEqual(board.trains.count, 2)
            XCTAssertEqual(board.timezone, "Europe/London")
            XCTAssertNotNil(board.fetchedDate)
        }
        await assertThrows { _ = try await client.fetchCommuteTrains(from: "KEL", to: "LST", count: 0) }
    }

    func test_shoppingPurchaseRestockIsAppliedOnce() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Shopping contract", icon: "box", tint: "blue"))
        let inventory = try await client.createItem(areaID: area.id, ItemRequest(name: "Soap", quantity: 1, unit: "", lowAt: 1))
        let first = try await client.addShopping(name: "Soap", inventoryItemID: inventory.id)
        let duplicate = try await client.addShopping(name: "Soap", inventoryItemID: inventory.id)
        XCTAssertEqual(first.id, duplicate.id)
        let bought = try await client.updateShopping(id: first.id, change: ShoppingChange(purchased: true, version: first.version))
        let request = ShoppingRestock(purchaseID: try XCTUnwrap(bought.purchaseID), quantity: 3)
        _ = try await client.restockShopping(id: first.id, request: request)
        _ = try await client.restockShopping(id: first.id, request: request)
        let areas = try await client.fetchInventory()
        XCTAssertEqual(areas.flatMap(\.items).first { $0.id == inventory.id }?.quantity, 4)
        let fetched = try await client.fetchShopping()
        XCTAssertTrue(fetched.first { $0.id == first.id }?.restocked == true)
    }

    func test_upkeepMovesOnOnceAndUndoRestoresIt() async throws {
        let client = makeClient()
        let today = APIDate.dayString(Date())
        let request = UpkeepJobRequest(name: "Boiler", dueDate: today, repeatMonths: 12)
        let job = try await client.createUpkeepJob(request)
        let completion = UpkeepCompletion(id: UUID().uuidString, doneOn: today, costPence: 9_000)
        try await client.completeUpkeepJob(id: job.id, completion)
        try await client.completeUpkeepJob(id: job.id, completion)
        var book = try await client.fetchUpkeep()
        XCTAssertEqual(book.history.filter { $0.jobID == job.id }.count, 1)
        XCTAssertEqual(book.jobs.first { $0.id == job.id }?.dueDate, UpkeepDates.adding(months: 12, to: today))
        try await client.undoUpkeepCompletion(id: completion.id)
        book = try await client.fetchUpkeep()
        XCTAssertEqual(book.jobs.first { $0.id == job.id }, job)
        try await client.deleteUpkeepJob(id: job.id)
        await assertThrows { try await client.deleteUpkeepJob(id: job.id) }
    }

    func test_removingSomeoneSharesTheirBillsEqually() async throws {
        let client = makeClient()
        let userID = try await client.fetchMe().id
        let request = BillRequest(name: "Gym", category: .other, amountPence: 2_500, period: .monthly, userID: userID)
        let bill = try await client.createBill(request)
        try await client.saveBillSplit(BillSplitRequest(split: .income))
        try await client.removeBillPerson(userID: userID)
        let book = try await client.fetchBills()
        XCTAssertEqual(book.split, .equal)
        XCTAssertFalse(book.people.contains { $0.userID == userID })
        XCTAssertNil(try XCTUnwrap(book.bills.first { $0.id == bill.id }).userID)
        try await client.deleteBill(id: bill.id)
        await assertThrows { try await client.deleteBill(id: bill.id) }
    }

    func test_shoppingItemSurvivesInventoryDeletion() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Disposable area", icon: "box", tint: "blue"))
        let inventory = try await client.createItem(areaID: area.id, ItemRequest(name: "Soap", quantity: 1, unit: "", lowAt: 1))
        let shopping = try await client.addShopping(name: "Soap", inventoryItemID: inventory.id)
        try await client.deleteArea(id: area.id)
        let list = try await client.fetchShopping()
        let kept = try XCTUnwrap(list.first { $0.id == shopping.id })
        XCTAssertNil(kept.inventoryItemID)
    }

    func test_stockChangesPreserveDetailsAndRejectWrongMode() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Stock contract", icon: "box", tint: "blue"))
        let item = try await client.createItem(areaID: area.id, ItemRequest(name: "Pods", quantity: 12, unit: "pods", lowAt: 3))
        let changed = try await client.changeStock(id: item.id, change: .quantityDelta(-2))
        XCTAssertEqual(changed.quantity, 10)
        XCTAssertEqual(changed.unit, "pods")
        XCTAssertEqual(changed.lowAt, 3)
        let empty = try await client.changeStock(id: item.id, change: .quantityDelta(-20))
        XCTAssertEqual(empty.quantity, 0)
        await assertThrows { _ = try await client.changeStock(id: item.id, change: .level(50)) }
        let fetched = try await client.fetchInventory()
        XCTAssertEqual(fetched.flatMap(\.items).first { $0.id == item.id }?.quantity, 0)
    }

    // MARK: - Chores

    func test_createChore_isReturnedByFetch_asPending() async throws {
        let client = makeClient()
        let created = try await client.createChore(choreRequest(name: "Water the plants"))

        XCTAssertEqual(created.status, .pending)
        let all = try await client.fetchChores()
        XCTAssertTrue(all.contains { $0.id == created.id && $0.name == "Water the plants" })
    }

    func test_updateChore_reflectedByFetch() async throws {
        let client = makeClient()
        let created = try await client.createChore(choreRequest(name: "Original"))

        _ = try await client.updateChore(id: created.id, choreRequest(name: "Renamed"))

        let all = try await client.fetchChores()
        XCTAssertEqual(all.first { $0.id == created.id }?.name, "Renamed")
    }

    func test_completeChore_marksItCompleted() async throws {
        let client = makeClient()
        let created = try await client.createChore(choreRequest(name: "Take out bins"))

        try await client.completeChore(id: created.id)

        let all = try await client.fetchChores()
        XCTAssertEqual(all.first { $0.id == created.id }?.status, .completed)
    }

    func test_deleteChore_removesItFromFetch() async throws {
        let client = makeClient()
        let created = try await client.createChore(choreRequest(name: "Temp"))

        try await client.deleteChore(id: created.id)

        let all = try await client.fetchChores()
        XCTAssertFalse(all.contains { $0.id == created.id })
    }

    // MARK: - Recipes

    func test_createRecipe_isFetchableByListAndID() async throws {
        let client = makeClient()
        let created = try await client.createRecipe(recipeRequest(title: "Soup"))

        let list = try await client.fetchRecipes(forceRefresh: true)
        XCTAssertTrue(list.contains { $0.id == created.id })

        let detail = try await client.fetchRecipe(id: created.id)
        XCTAssertEqual(detail.title, "Soup")
    }

    func test_updateRecipe_reflectedByFetch() async throws {
        let client = makeClient()
        let created = try await client.createRecipe(recipeRequest(title: "Before"))

        _ = try await client.updateRecipe(id: created.id, recipeRequest(title: "After"))

        let detail = try await client.fetchRecipe(id: created.id)
        XCTAssertEqual(detail.title, "After")
    }

    func test_deleteRecipe_removesItAndDetailFails() async throws {
        let client = makeClient()
        let created = try await client.createRecipe(recipeRequest(title: "Doomed"))

        try await client.deleteRecipe(id: created.id)

        let list = try await client.fetchRecipes(forceRefresh: true)
        XCTAssertFalse(list.contains { $0.id == created.id })
        await assertThrows { _ = try await client.fetchRecipe(id: created.id) }
    }

    // MARK: - Meals

    func test_saveMeal_isReturnedByFetch_andReplacesSameSlot() async throws {
        let client = makeClient()
        let date = "2099-01-01"

        _ = try await client.saveMeal(date: date, mealType: "dinner", name: "Pasta", recipeID: nil)
        _ = try await client.saveMeal(date: date, mealType: "dinner", name: "Pizza", recipeID: nil)

        let meals = try await client.fetchMeals(week: Date())
        let slot = meals.filter { $0.date == date && $0.mealType == "dinner" }
        XCTAssertEqual(slot.count, 1, "Saving the same slot twice must replace, not duplicate")
        XCTAssertEqual(slot.first?.name, "Pizza")
    }

    func test_deleteMeal_removesIt() async throws {
        let client = makeClient()
        let date = "2099-02-02"
        _ = try await client.saveMeal(date: date, mealType: "lunch", name: "Salad", recipeID: nil)

        try await client.deleteMeal(date: date, mealType: "lunch")

        let meals = try await client.fetchMeals(week: Date())
        XCTAssertFalse(meals.contains { $0.date == date && $0.mealType == "lunch" })
    }

    // MARK: - Categories

    func test_categoryLifecycle() async throws {
        let client = makeClient()
        let created = try await client.createCategory(name: "Snacks")
        var all = try await client.fetchCategories()
        XCTAssertTrue(all.contains { $0.id == created.id && $0.name == "Snacks" })

        let updated = try await client.updateCategory(id: created.id, name: "Treats")
        XCTAssertEqual(updated.name, "Treats")
        all = try await client.fetchCategories()
        XCTAssertEqual(all.first { $0.id == created.id }?.name, "Treats")

        try await client.deleteCategory(id: created.id)
        all = try await client.fetchCategories()
        XCTAssertFalse(all.contains { $0.id == created.id })
    }

    // MARK: - Tokens

    func test_tokenLifecycle() async throws {
        let client = makeClient()
        let created = try await client.createToken(name: "iPad")
        XCTAssertFalse(created.plaintext.isEmpty, "A freshly created token must expose its plaintext once")

        var all = try await client.fetchTokens()
        XCTAssertTrue(all.contains { $0.id == created.id && $0.name == "iPad" })

        try await client.deleteToken(id: created.id)
        all = try await client.fetchTokens()
        XCTAssertFalse(all.contains { $0.id == created.id })
    }

    // MARK: - Inventory

    func test_createArea_isReturnedByFetch() async throws {
        let client = makeClient()
        let created = try await client.createArea(AreaRequest(name: "Garage", icon: "box", tint: "indigo"))

        XCTAssertEqual(created.name, "Garage")
        let all = try await client.fetchInventory()
        XCTAssertTrue(all.contains { $0.id == created.id && $0.name == "Garage" })
    }

    func test_createItem_isNestedUnderItsArea() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Office", icon: "box", tint: "blue"))

        let item = try await client.createItem(areaID: area.id, ItemRequest(name: "Printer paper", quantity: 5, unit: "reams", lowAt: 2))
        XCTAssertEqual(item.areaID, area.id)

        let all = try await client.fetchInventory()
        let fetchedArea = all.first { $0.id == area.id }
        XCTAssertEqual(fetchedArea?.items.contains { $0.id == item.id }, true)
    }

    func test_updateItem_quantityReflectedByFetch() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Pantry", icon: "cart", tint: "orange"))
        let item = try await client.createItem(areaID: area.id, ItemRequest(name: "Rice", quantity: 4, unit: "bags", lowAt: 2))

        let updated = try await client.updateItem(id: item.id, ItemRequest(name: "Rice", quantity: 1, unit: "bags", lowAt: 2))
        XCTAssertEqual(updated.quantity, 1)
        XCTAssertTrue(updated.isLow, "1 <= lowAt 2 should be flagged low")

        let all = try await client.fetchInventory()
        let fetched = all.first { $0.id == area.id }?.items.first { $0.id == item.id }
        XCTAssertEqual(fetched?.quantity, 1)
    }

    func test_createLevelItem_roundTripsPercentageAndLowFlag() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Cleaning", icon: "drop", tint: "blue"))

        let item = try await client.createItem(areaID: area.id,
            ItemRequest(name: "Bleach", trackingMode: .level, quantity: 0, level: 15, unit: "", lowAt: 20))
        XCTAssertEqual(item.trackingMode, .level)
        XCTAssertEqual(item.level, 15)
        XCTAssertTrue(item.isLow, "15 <= lowAt 20 should be flagged low")

        let all = try await client.fetchInventory()
        let fetched = all.first { $0.id == area.id }?.items.first { $0.id == item.id }
        XCTAssertEqual(fetched?.level, 15)
        XCTAssertEqual(fetched?.trackingMode, .level)
    }

    func test_deleteArea_cascadesItems() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Shed", icon: "box", tint: "green"))
        let item = try await client.createItem(areaID: area.id, ItemRequest(name: "Nails", quantity: 100, unit: "pcs", lowAt: 50))

        try await client.deleteArea(id: area.id)

        let all = try await client.fetchInventory()
        XCTAssertFalse(all.contains { $0.id == area.id })
        XCTAssertFalse(all.flatMap(\.items).contains { $0.id == item.id }, "Items must be removed with their area")
    }

    func test_deleteItem_removesItFromFetch() async throws {
        let client = makeClient()
        let area = try await client.createArea(AreaRequest(name: "Bathroom", icon: "pills", tint: "teal"))
        let item = try await client.createItem(areaID: area.id, ItemRequest(name: "Soap", quantity: 3, unit: "bars", lowAt: 1))

        try await client.deleteItem(id: item.id)

        let all = try await client.fetchInventory()
        XCTAssertFalse(all.flatMap(\.items).contains { $0.id == item.id })
    }

    // MARK: - User roles

    func test_promoteThenDemote_returnsUpdatedRole() async throws {
        let client = makeClient()
        let users = try await client.fetchUsers()
        let user = try XCTUnwrap(users.first { $0.role == "member" })

        let promoted = try await client.promoteUser(id: user.id)
        XCTAssertEqual(promoted.role, "admin")
        let promotedUsers = try await client.fetchUsers()
        XCTAssertEqual(promotedUsers.first { $0.id == user.id }?.role, "admin")

        let demoted = try await client.demoteUser(id: user.id)
        XCTAssertEqual(demoted.role, "member")
        let demotedUsers = try await client.fetchUsers()
        XCTAssertEqual(demotedUsers.first { $0.id == user.id }?.role, "member")
    }

    // MARK: - Fixtures

    private func choreRequest(name: String) -> ChoreRequest {
        ChoreRequest(name: name, description: "", assignees: [])
    }

    private func recipeRequest(title: String) -> RecipeRequest {
        RecipeRequest(
            title: title,
            steps: ["Step one"],
            ingredients: [IngredientGroup(name: "Main", items: ["Item"])],
            mealType: "dinner",
            servings: 2,
            prepTime: "5 min",
            cookTime: "10 min",
            sourceURL: nil,
            imageData: nil
        )
    }

    private func assertThrows(
        _ operation: () async throws -> Void,
        file: StaticString = #filePath,
        line: UInt = #line
    ) async {
        do {
            try await operation()
            XCTFail("Expected an error to be thrown", file: file, line: line)
        } catch {
            return
        }
    }
}
