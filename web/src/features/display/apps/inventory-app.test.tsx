import assert from "node:assert/strict";
import { test } from "node:test";
import { fireEvent, render, screen, waitFor } from "@/test/browser";
import { InventoryApp } from "@/features/display/apps/inventory-app";
import type {
  DisplayInventoryArea,
  DisplayShoppingItem,
} from "@/features/display/model/display-types";

function fixture(): DisplayInventoryArea[] {
  return [
    {
      ID: "pantry",
      Name: "Pantry",
      Items: [
        {
          ID: "rice",
          Name: "Rice",
          TrackingMode: "count",
          Quantity: 2,
          Level: 0,
          LowAt: 3,
          Unit: "bags",
        },
        {
          ID: "coffee",
          Name: "Coffee",
          TrackingMode: "level",
          Quantity: 0,
          Level: 50,
          LowAt: 50,
          Unit: "",
        },
      ],
    },
    {
      ID: "fridge",
      Name: "Fridge",
      Items: [
        {
          ID: "eggs",
          Name: "Eggs",
          TrackingMode: "count",
          Quantity: 1,
          Level: 0,
          LowAt: 0,
          Unit: "",
        },
      ],
    },
  ];
}

function openInventory(
  areas = fixture(),
  initialLowOnly = false,
  shoppingItems: DisplayShoppingItem[] | null = [],
  shoppingError = "",
) {
  let refreshes = 0;
  const writes: unknown[] = [];
  globalThis.fetch = async (input, init) => {
    if (init?.method === "PUT") {
      const change = JSON.parse(String(init.body)) as {
        quantityDelta?: number;
        level?: number;
      };
      writes.push(change);
      const id = String(input).split("/").at(-2);
      const item = areas
        .flatMap((area) => area.Items)
        .find((item) => item.ID === id);
      assert.ok(item);
      if (change.quantityDelta !== undefined)
        item.Quantity += change.quantityDelta;
      if (change.level !== undefined) item.Level = change.level;
      return Response.json(item);
    }
    return Response.json(areas);
  };
  render(
    <InventoryApp
      token="test"
      initialLowOnly={initialLowOnly}
      shoppingItems={shoppingItems}
      shoppingError={shoppingError}
      onShoppingChanged={async () => {}}
      onInventoryChanged={async () => {
        refreshes++;
      }}
    />,
  );
  return { writes, refreshes: () => refreshes };
}

function rowLabel(name: string) {
  return screen.getByText(name).closest(".inventory-row")?.textContent;
}

test("inventory uses configured count and percentage thresholds and reviews only low stock", async () => {
  openInventory();
  await screen.findByText("Rice");
  assert.match(rowLabel("Rice") ?? "", /Getting low/);
  assert.match(rowLabel("Coffee") ?? "", /Getting low/);
  assert.match(rowLabel("Eggs") ?? "", /In the cupboard/);

  fireEvent.click(screen.getByRole("button", { name: "Low stock (2)" }));
  assert.equal(
    screen
      .getByRole("button", { name: "Low stock (2)" })
      .getAttribute("aria-pressed"),
    "true",
  );
  assert.equal(screen.queryByText("Eggs"), null);
  assert.equal(screen.queryByText("Fridge"), null);
  fireEvent.click(screen.getByRole("button", { name: "All items" }));
  assert.ok(screen.getByText("Eggs"));
});

test("the filtered review updates after restocking and keeps inclusive thresholds", async () => {
  const changes = openInventory();
  await screen.findByText("Rice");
  fireEvent.click(screen.getByRole("button", { name: "Low stock (2)" }));
  fireEvent.click(screen.getByRole("button", { name: "Add one bags of Rice" }));
  await waitFor(() => assert.equal(changes.refreshes(), 1));
  assert.ok(screen.getByText("Rice")); // 3 bags is still at its threshold.
  fireEvent.click(screen.getByRole("button", { name: "Add one bags of Rice" }));
  await screen.findByRole("button", { name: "Low stock (1)" });
  assert.equal(screen.queryByText("Rice"), null);
  fireEvent.click(screen.getByRole("button", { name: "Add one Coffee" }));
  await screen.findByText(
    "No items are at or below their low-stock threshold.",
  );
  assert.deepEqual(changes.writes, [
    { quantityDelta: 1 },
    { quantityDelta: 1 },
    { level: 75 },
  ]);
  fireEvent.click(screen.getByRole("button", { name: "All items" }));
  assert.match(rowLabel("Rice") ?? "", /In the cupboard/);
  assert.ok(screen.getByText("Eggs"));
});

test("empty inventory gives a next step", async () => {
  openInventory([]);
  assert.ok(
    await screen.findByText(/Add inventory items in Family Hub on your phone/),
  );
});

test("low stock review starts filtered and only offers unlisted items", async () => {
  openInventory(fixture(), true, [
    {
      id: "linked",
      name: "Coffee beans",
      inventoryItemID: "coffee",
      purchased: false,
      version: 1,
    },
    {
      id: "old",
      name: "Rice",
      inventoryItemID: "rice",
      purchased: true,
      version: 1,
    },
  ]);
  await screen.findByText("Rice");
  assert.equal(screen.queryByText("Eggs"), null);
  assert.equal(
    screen
      .getByRole("button", { name: "Low stock (2)" })
      .getAttribute("aria-pressed"),
    "true",
  );
  assert.ok(screen.getByRole("button", { name: "Add Rice to shopping list" }));
  assert.equal(
    screen.queryByRole("button", { name: "Add Coffee to shopping list" }),
    null,
  );
  assert.match(rowLabel("Coffee") ?? "", /On shopping list/);
  fireEvent.click(screen.getByRole("button", { name: "All items" }));
  assert.ok(screen.getByText("Eggs"));
  assert.equal(
    screen.queryByRole("button", { name: "Add Rice to shopping list" }),
    null,
  );
});

test("adding a low item uses its inventory ID once, and refreshes shopping rather than stock", async () => {
  const writes: unknown[] = [];
  let refreshes = 0;
  let release!: () => void;
  const pending = new Promise<void>((resolve) => {
    release = resolve;
  });
  globalThis.fetch = async (input, init) => {
    if (init?.method === "POST") {
      assert.match(String(input), /\/api\/display\/shopping\/items$/);
      writes.push(JSON.parse(String(init.body)));
      await pending;
      return Response.json({ id: "shopping-rice" }, { status: 201 });
    }
    assert.equal(init?.method, undefined);
    return Response.json(fixture());
  };
  const props = {
    token: "test",
    initialLowOnly: true,
    shoppingItems: [],
    shoppingError: "",
    onShoppingChanged: async () => {
      refreshes++;
    },
    onInventoryChanged: async () => {
      assert.fail("Stock must not change");
    },
  };
  const view = render(<InventoryApp {...props} />);
  const button = await screen.findByRole("button", {
    name: "Add Rice to shopping list",
  });
  fireEvent.click(button);
  fireEvent.click(button);
  assert.equal((button as HTMLButtonElement).disabled, true);
  assert.equal(
    (
      screen.getByRole("button", {
        name: "Add one Coffee",
      }) as HTMLButtonElement
    ).disabled,
    true,
  );
  release();
  await screen.findByText("Rice added to the shopping list.");
  await waitFor(() => assert.equal(refreshes, 1));
  assert.deepEqual(writes, [{ name: "Rice", inventoryItemID: "rice" }]);
  view.rerender(
    <InventoryApp
      {...props}
      shoppingItems={[
        {
          id: "shopping-rice",
          name: "Rice",
          inventoryItemID: "rice",
          purchased: false,
          version: 1,
        },
      ]}
    />,
  );
  assert.match(rowLabel("Rice") ?? "", /On shopping list/);
  assert.equal(
    screen.queryByRole("button", { name: "Add Rice to shopping list" }),
    null,
  );
});

test("shopping unavailable or already listed by name does not offer duplicate additions", async () => {
  openInventory(
    fixture(),
    true,
    [{ id: "rice-freeform", name: " RICE ", purchased: false, version: 1 }],
    "Network unavailable",
  );
  await screen.findByText("Rice");
  assert.ok(screen.getByText(/Shopping list unavailable/));
  assert.equal(
    screen.queryByRole("button", { name: "Add Rice to shopping list" }),
    null,
  );
  assert.ok(screen.getByRole("button", { name: "Add one bags of Rice" }));
});

test("an unsuccessful shopping write leaves the stock review and add action intact", async () => {
  globalThis.fetch = async (_input, init) =>
    init?.method === "POST"
      ? Response.json({}, { status: 500 })
      : Response.json(fixture());
  render(
    <InventoryApp
      token="test"
      initialLowOnly
      shoppingItems={[]}
      shoppingError=""
      onShoppingChanged={async () => {
        assert.fail("No shopping refresh on rejected change");
      }}
      onInventoryChanged={async () => {
        assert.fail("No stock change");
      }}
    />,
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "Add Rice to shopping list" }),
  );
  await screen.findByRole("alert", { name: "" });
  assert.ok(screen.getByText("Could not add Rice. Please try again."));
  assert.equal(
    (
      screen.getByRole("button", {
        name: "Add Rice to shopping list",
      }) as HTMLButtonElement
    ).disabled,
    false,
  );
});

test("an active unlinked item with the same name is not offered twice", async () => {
  openInventory(fixture(), true, [
    { id: "rice-freeform", name: " RICE ", purchased: false, version: 1 },
  ]);
  await screen.findByText("Rice");
  assert.match(rowLabel("Rice") ?? "", /On shopping list/);
  assert.equal(
    screen.queryByRole("button", { name: "Add Rice to shopping list" }),
    null,
  );
  assert.ok(
    screen.getByRole("button", { name: "Add Coffee to shopping list" }),
  );
});
