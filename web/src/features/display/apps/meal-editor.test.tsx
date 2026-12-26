import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { Window } from "happy-dom";
import { MealEditor } from "@/features/display/apps/meal-editor";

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

afterEach(cleanup);

function openEditor() {
  return render(
    <MealEditor
      dayLabel="today"
      recipes={[
        { ID: "pancakes", Title: "Pancakes", MealType: "breakfast" },
        { ID: "curry", Title: "Curry", MealType: "dinner" },
        { ID: "toast", Title: "Toast" },
      ]}
      recipesError=""
      error=""
      busy=""
      onRetryRecipes={() => {}}
      onKeepCurrent={() => {}}
      onSave={() => {}}
    />,
  );
}

function filterBy(name: string) {
  fireEvent.click(screen.getByRole("button", { name }));
}

function shownRecipes() {
  return ["Pancakes", "Curry", "Toast"].filter((title) =>
    screen.queryByText(title),
  );
}

test("shows every recipe until a meal type is chosen", () => {
  openEditor();

  assert.deepEqual(shownRecipes(), ["Pancakes", "Curry", "Toast"]);
  assert.equal(
    screen.getByRole("button", { name: "All" }).getAttribute("aria-pressed"),
    "true",
  );
});

test("filters recipes by meal type and restores them with All", () => {
  openEditor();

  filterBy("Dinner");
  assert.deepEqual(shownRecipes(), ["Curry"]);

  filterBy("All");
  assert.deepEqual(shownRecipes(), ["Pancakes", "Curry", "Toast"]);
});

test("keeps the custom meal option when no recipe has the meal type", () => {
  openEditor();

  filterBy("Dessert");

  assert.deepEqual(shownRecipes(), []);
  assert.ok(screen.getByText("No dessert recipes yet."));
  assert.ok(screen.getByText("Something else"));
});
