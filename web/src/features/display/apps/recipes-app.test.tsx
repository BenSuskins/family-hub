import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { Window } from "happy-dom";
import { RecipesApp } from "@/features/display/apps/recipes-app";

const browser = new Window({ url: "http://localhost:3000" });
Object.assign(globalThis, {
  window: browser,
  document: browser.document,
  navigator: browser.navigator,
  HTMLElement: browser.HTMLElement,
  Element: browser.Element,
  IS_REACT_ACT_ENVIRONMENT: true,
});

const { cleanup, fireEvent, render, screen } =
  await import("@testing-library/react");
const originalFetch = globalThis.fetch;

afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

const recipes = [
  { ID: "crepes", Title: "Crêpes au citron", MealType: "breakfast" },
  { ID: "pasta", Title: "Mushroom pasta", MealType: "dinner" },
  { ID: "cake", Title: "Citron cake", MealType: "dessert" },
];

function serveRecipes(items = recipes) {
  globalThis.fetch = async (input) => {
    const url = String(input);
    return url.endsWith("/api/display/recipes")
      ? Response.json(items)
      : Response.json({
          ID: "crepes",
          Title: "Crêpes au citron",
          Steps: ["Mix batter"],
        });
  };
  return render(<RecipesApp token="test" />);
}

test("search matches name words case and accent insensitively and survives opening a recipe", async () => {
  serveRecipes();
  const search = await screen.findByRole("textbox", { name: "Find a recipe" });
  fireEvent.change(search, { target: { value: " CITRON crepes " } });
  assert.ok(screen.getByText("Crêpes au citron"));
  assert.equal(screen.queryByText("Citron cake"), null);
  assert.equal(screen.queryByText("Mushroom pasta"), null);
  assert.match(screen.getByRole("status").textContent, /1 of 3 recipes/);

  fireEvent.click(screen.getByRole("button", { name: /Crêpes au citron/ }));
  await screen.findByText("Mix batter");
  fireEvent.click(screen.getByRole("button", { name: "Recipe book" }));
  const restored = screen.getByRole("textbox", {
    name: "Find a recipe",
  }) as HTMLInputElement;
  assert.equal(restored.value, " CITRON crepes ");
  assert.equal(screen.queryByText("Citron cake"), null);
});

test("no matches have recovery and clearing restores the full list", async () => {
  serveRecipes();
  const search = await screen.findByRole("textbox", { name: "Find a recipe" });
  fireEvent.change(search, { target: { value: "potatoes" } });
  assert.ok(screen.getByText(/No recipes match your search/));
  assert.match(screen.getByRole("status").textContent, /0 of 3 recipes/);
  fireEvent.click(screen.getByRole("button", { name: "Clear" }));
  assert.ok(screen.getByText("Crêpes au citron"));
  assert.ok(screen.getByText("Citron cake"));
  assert.ok(screen.getByText("Mushroom pasta"));
  assert.equal(document.activeElement, search);
  fireEvent.change(search, { target: { value: "   " } });
  assert.ok(screen.getByText("Mushroom pasta"));
});

test("empty cookbook explains where to add recipes", async () => {
  serveRecipes([]);
  assert.ok(await screen.findByText(/Add recipes in Family Hub on your phone/));
  assert.equal(screen.queryByRole("textbox", { name: "Find a recipe" }), null);
  assert.equal(screen.queryByText(/No recipes match/), null);
});
