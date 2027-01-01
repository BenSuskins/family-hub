import assert from "node:assert/strict";
import { test } from "node:test";
import { useState } from "react";
import { fireEvent, render, screen } from "@/test/browser";
import { InventoryApp } from "@/features/display/apps/inventory-app";
import { RecipesApp } from "@/features/display/apps/recipes-app";
import { ShoppingApp } from "@/features/display/apps/shopping-app";
import { WeatherApp } from "@/features/display/apps/weather-app";
import type { DisplayShoppingItem } from "@/features/display/model/display-types";

const noop = async () => {};
const now = new Date("2027-01-01T12:00:00Z");
const cases = [
  {
    name: "inventory",
    app: (
      <InventoryApp
        token="test"
        onInventoryChanged={noop}
        initialLowOnly={false}
        shoppingItems={[]}
        shoppingError=""
        onShoppingChanged={noop}
      />
    ),
    data: [],
    expected: /Add inventory items/,
  },
  {
    name: "recipes",
    app: (
      <RecipesApp
        token="test"
        shoppingItems={[]}
        shoppingError=""
        onShoppingChanged={noop}
      />
    ),
    data: [],
    expected: /Add recipes in Family Hub/,
  },
  {
    name: "weather",
    app: <WeatherApp token="test" timezone="Europe/London" clock={now} />,
    data: { status: "ok", location: "Home", hours: [], days: [] },
    expected: /Today · Home/,
  },
];

for (const { name, app, data, expected } of cases) {
  test(`retrying ${name} after its first load fails recovers in place`, async () => {
    let requests = 0;
    globalThis.fetch = async () => {
      requests++;
      return requests === 1
        ? Response.json({}, { status: 503 })
        : Response.json(data);
    };
    render(app);
    assert.ok(await screen.findByRole("alert"));
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    assert.ok(await screen.findByText(expected));
    assert.equal(requests, 2);
    assert.equal(screen.queryByRole("alert"), null);
    assert.equal(screen.queryByRole("button", { name: "Try again" }), null);
  });
}

test("shopping retries its parent-owned resource", async () => {
  function ShoppingProbe() {
    const [items, setItems] = useState<DisplayShoppingItem[] | null>(null);
    return (
      <ShoppingApp
        token="test"
        items={items}
        error={items ? "" : "Unavailable"}
        reload={async () => setItems([])}
      />
    );
  }
  render(<ShoppingProbe />);
  assert.ok(screen.getByRole("alert"));
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  assert.ok(await screen.findByText("Nothing left to pick up."));
});
