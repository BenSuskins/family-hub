import assert from "node:assert/strict";
import { test } from "node:test";
import { fireEvent, render, screen, within } from "@/test/browser";
import { MealPlanApp } from "@/features/display/apps/meal-plan-app";
import type {
  DisplayMeal,
  MealEditTarget,
} from "@/features/display/model/display-types";
import { addDaysKey } from "@/lib/display-logic";

const clock = new Date("2026-12-28T18:00:00Z");
function serveMeals(initial: DisplayMeal[], failWeek?: string) {
  const meals = [...initial];
  const writes: unknown[] = [];
  globalThis.fetch = async (input, init) => {
    const url = new URL(String(input), "http://localhost");
    if (url.pathname.endsWith("/recipes")) return Response.json([]);
    if (init?.method === "POST") {
      const body = JSON.parse(String(init.body));
      writes.push(body);
      const saved: DisplayMeal = {
        Date: body.date,
        MealType: body.mealType,
        Name: body.name,
      };
      meals.push(saved);
      return Response.json(saved);
    }
    const start = url.searchParams.get("week") ?? "";
    if (start === failWeek) return new Response(null, { status: 503 });
    return Response.json(
      meals.filter(
        (meal) => meal.Date >= start && meal.Date < addDaysKey(start, 7),
      ),
    );
  };
  return writes;
}
function openPlan(initialMeal: MealEditTarget | null = null) {
  render(
    <MealPlanApp
      token="test"
      timezone="Europe/London"
      clock={clock}
      initialMeal={initialMeal}
    />,
  );
}
function click(name: string | RegExp) {
  fireEvent.click(screen.getByRole("button", { name }));
}
function dayLabel(date: string) {
  return within(
    screen.getByRole("group", { name: "Choose meal date" }),
  ).getByRole("button", { name: date });
}

test("plan a later day, save the exact date and return to that date", async () => {
  const writes = serveMeals([]);
  openPlan();
  await screen.findByText("Monday 28 December · For everyone");
  fireEvent.click(dayLabel("Friday 1 January"));
  assert.equal(
    dayLabel("Friday 1 January").getAttribute("aria-pressed"),
    "true",
  );
  const row = screen.getByText("Dinner").parentElement as HTMLElement;
  fireEvent.click(within(row).getByRole("button"));
  await screen.findByText("Choose a meal for Friday 1 January.");
  click(/Something else/);
  fireEvent.change(screen.getByRole("textbox", { name: "Meal idea" }), {
    target: { value: "Pasta" },
  });
  click("Save meal");
  await screen.findByText("Pasta");
  assert.deepEqual(writes, [
    { date: "2027-01-01", mealType: "dinner", name: "Pasta" },
  ]);
  assert.equal(
    dayLabel("Friday 1 January").getAttribute("aria-pressed"),
    "true",
  );
  click("Today");
  await screen.findByText("Monday 28 December · For everyone");
  assert.equal(screen.queryByText("Pasta"), null);
});

test("a failed future week is not presented as unplanned", async () => {
  serveMeals(
    [{ Date: "2026-12-28", MealType: "dinner", Name: "Curry" }],
    "2027-01-04",
  );
  openPlan();
  await screen.findByText("Curry");
  click("Next week");
  await screen.findByRole("alert");
  assert.equal(screen.queryByText("Curry"), null);
  assert.equal(screen.queryByText("Choose a meal"), null);
  assert.ok(screen.getByRole("button", { name: "Try again" }));
  click("Previous week");
  await screen.findByText("Curry");
});

test("direct tomorrow editor keeps tomorrow selected on backing out", async () => {
  serveMeals([]);
  openPlan({ date: "2026-12-29", mealType: "breakfast" });
  await screen.findByText("Choose a meal for tomorrow.");
  click("Back to meal plan");
  assert.equal(
    dayLabel("Tuesday 29 December").getAttribute("aria-pressed"),
    "true",
  );
  assert.ok(screen.getByText("Tuesday 29 December · For everyone"));
});
