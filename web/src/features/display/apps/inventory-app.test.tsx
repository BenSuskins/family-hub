import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { Window } from "happy-dom";
import { InventoryApp } from "@/features/display/apps/inventory-app";
import type { DisplayInventoryArea } from "@/features/display/model/display-types";

const browser = new Window({ url: "http://localhost:3000" });
Object.assign(globalThis, {
  window: browser,
  document: browser.document,
  navigator: browser.navigator,
  HTMLElement: browser.HTMLElement,
  Element: browser.Element,
  IS_REACT_ACT_ENVIRONMENT: true,
});

const { cleanup, fireEvent, render, screen, waitFor } =
  await import("@testing-library/react");
const originalFetch = globalThis.fetch;

afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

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

function openInventory(areas = fixture()) {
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
