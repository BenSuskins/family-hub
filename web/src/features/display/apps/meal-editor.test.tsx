import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { Window } from "happy-dom";
import { recentMealChoices } from "@/features/display/apps/meal-plan-app";
import type { DisplayMeal } from "@/features/display/model/display-types";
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

test("recent choices use the preceding seven dates and matching slot, preserve links, and deduplicate", () => {
  const history: DisplayMeal[] = [
    { Date: "2026-12-24", MealType: "dinner", Name: "Soup" },
    {
      Date: "2026-12-23",
      MealType: "dinner",
      Name: "Curry",
      RecipeID: "curry",
    },
    { Date: "2026-12-26", MealType: "dinner", Name: "Future meal" },
    { Date: "2026-12-25", MealType: "lunch", Name: "Sandwich" },
    { Date: "2026-12-22", MealType: "dinner", Name: " soup " },
    {
      Date: "2026-12-21",
      MealType: "dinner",
      Name: "Deleted recipe",
      RecipeID: "missing",
    },
    { Date: "2026-12-20", MealType: "dinner", Name: "Pasta" },
    { Date: "2026-12-19", MealType: "dinner", Name: "Pizza" },
    { Date: "2026-12-18", MealType: "dinner", Name: "Out of range" },
  ];
  const recipes = [
    { ID: "curry", Title: "New curry name", MealType: "dinner" },
  ];
  const target = { date: "2026-12-26", mealType: "dinner" as const };
  const choices = recentMealChoices(history, recipes, target);
  assert.deepEqual(
    choices.map((item) => item.Name),
    ["Soup", "New curry name", "Pasta"],
  );
  assert.equal(choices[1].RecipeID, "curry");
  const excludingCurrent = recentMealChoices(history, recipes, target, {
    Date: target.date,
    MealType: target.mealType,
    Name: "Soup",
  });
  assert.deepEqual(
    excludingCurrent.map((item) => item.Name),
    ["New curry name", "Pasta", "Pizza"],
  );
  assert.deepEqual(recentMealChoices([], recipes, target), []);
});

test("recent linked and custom meals can be chosen without duplicating recipes", () => {
  const saved: [string, string | undefined][] = [];
  render(
    <MealEditor
      dayLabel="today"
      recipes={[
        { ID: "curry", Title: "Curry", MealType: "dinner" },
        { ID: "toast", Title: "Toast" },
      ]}
      recentMeals={[
        {
          Date: "2026-12-25",
          MealType: "dinner",
          Name: "Curry",
          RecipeID: "curry",
        },
        { Date: "2026-12-24", MealType: "dinner", Name: "Soup" },
      ]}
      recipesError=""
      error=""
      busy=""
      onRetryRecipes={() => {}}
      onKeepCurrent={() => {}}
      onSave={(name, id) => saved.push([name, id])}
    />,
  );
  assert.ok(screen.getByRole("heading", { name: "Recently planned" }));
  assert.equal(screen.getAllByText("Curry").length, 1);
  fireEvent.click(screen.getByRole("button", { name: "Curry Choose" }));
  fireEvent.click(screen.getByRole("button", { name: "Soup Choose" }));
  assert.deepEqual(saved, [
    ["Curry", "curry"],
    ["Soup", undefined],
  ]);
  filterBy("Dinner");
  assert.equal(screen.queryByText("Recently planned"), null);
  assert.equal(screen.getAllByText("Curry").length, 1);
  assert.equal(screen.queryByText("Soup"), null);
});
