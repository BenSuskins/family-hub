import assert from "node:assert/strict";
import { test } from "node:test";
import { useState } from "react";
import { fireEvent, render, screen, waitFor } from "@/test/browser";
import { RecipeIngredients } from "@/features/display/apps/recipe-ingredients";
import type { DisplayShoppingItem } from "@/features/display/model/display-types";

const ingredient = "2 carrots";
const active = { id: "a", name: " SALT ", purchased: false, version: 1 };
const purchased = { id: "b", name: ingredient, purchased: true, version: 1 };

function setup({ fail = false, stale = false, unavailable = false } = {}) {
  let items: DisplayShoppingItem[] = [active, purchased];
  const posts: unknown[] = [];
  globalThis.fetch = async (input, init) => {
    if (String(input).endsWith("/api/display/shopping") && !init?.method)
      return Response.json(items);
    if (init?.method === "POST") {
      const body = JSON.parse(String(init.body));
      posts.push(body);
      if (fail && posts.length === 1)
        return new Response(null, { status: 500 });
      const item = {
        id: String(posts.length),
        name: body.name,
        purchased: false,
        version: 1,
      };
      items = [...items, item];
      return Response.json(item, { status: 201 });
    }
    throw new Error("Unexpected request");
  };
  const initialItems = stale ? [purchased] : items;
  function Harness() {
    const [list, setList] = useState<DisplayShoppingItem[] | null>(
      unavailable ? null : initialItems,
    );
    return (
      <RecipeIngredients
        token="test"
        ingredients={["Salt", ingredient, "Pepper"]}
        shoppingItems={list}
        shoppingError=""
        onShoppingChanged={async () => setList(items)}
      />
    );
  }
  render(<Harness />);
  fireEvent.click(
    screen.getByRole("button", { name: "Add ingredients to shopping" }),
  );
  return posts;
}

test("only explicitly requested ingredients are added, not active duplicates or purchased history", async () => {
  const posts = setup();
  assert.equal(posts.length, 0);
  assert.ok(screen.getByText("On shopping list"));
  assert.equal(
    screen.queryByRole("button", { name: "Add Salt to shopping list" }),
    null,
  );
  fireEvent.click(
    screen.getByRole("button", { name: "Add 2 carrots to shopping list" }),
  );
  await screen.findByText("2 carrots added to the shopping list.");
  await waitFor(() =>
    assert.equal(
      screen.queryByRole("button", { name: "Add 2 carrots to shopping list" }),
      null,
    ),
  );
  assert.deepEqual(posts, [{ name: ingredient }]);
  assert.equal(screen.getAllByText("On shopping list").length, 2);
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  assert.equal(
    screen.queryByRole("button", { name: "Add Pepper to shopping list" }),
    null,
  );
});

test("fresh shopping data prevents duplicates even when the display list is stale", async () => {
  const posts = setup({ stale: true });
  fireEvent.click(
    screen.getByRole("button", { name: "Add Salt to shopping list" }),
  );
  await screen.findByText("Already on the shopping list.");
  await waitFor(() =>
    assert.equal(
      screen.queryByRole("button", { name: "Add Salt to shopping list" }),
      null,
    ),
  );
  assert.equal(posts.length, 0);
});

test("failed add can be retried and unavailable shopping requires refresh", async () => {
  const posts = setup({ fail: true, unavailable: true });
  const add = () =>
    screen.getByRole("button", {
      name: "Add 2 carrots to shopping list",
    }) as HTMLButtonElement;
  assert.ok(add().disabled);
  fireEvent.click(
    screen.getByRole("button", { name: "Refresh shopping list" }),
  );
  await waitFor(() => assert.equal(add().disabled, false));
  fireEvent.click(add());
  await screen.findByRole("alert");
  await waitFor(() => assert.equal(add().disabled, false));
  fireEvent.click(add());
  await screen.findByText("2 carrots added to the shopping list.");
  await waitFor(() =>
    assert.equal(
      screen.queryByRole("button", { name: "Add 2 carrots to shopping list" }),
      null,
    ),
  );
  assert.deepEqual(posts, [{ name: ingredient }, { name: ingredient }]);
});
