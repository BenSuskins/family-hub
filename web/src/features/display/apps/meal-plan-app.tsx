"use client";

import { useEffect, useState } from "react";
import { Typography } from "@/components/typography";
import { sendDisplayChange } from "@/features/display/api/display-api";
import {
  MealEditor,
  type RecipeChoice,
} from "@/features/display/apps/meal-editor";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";
import type {
  DisplayMeal,
  MealEditTarget,
  MealType,
} from "@/features/display/model/display-types";
import { addDaysKey, dayKeyAt, mealWindowAt } from "@/lib/display-logic";

const mealTypes: MealType[] = ["breakfast", "lunch", "dinner"];
const mealLabels: Record<MealType, string> = {
  breakfast: "Breakfast",
  lunch: "Lunch",
  dinner: "Dinner",
};

type MealPlanAppProps = {
  token: string;
  timezone: string;
  initialMeal: MealEditTarget | null;
  clock: Date;
  onMealChanged?: () => void;
  onDialogTitleChange?: (title: string | null) => void;
};

export function MealPlanApp({
  token,
  timezone,
  initialMeal,
  clock,
  onDialogTitleChange,
  onMealChanged,
}: MealPlanAppProps) {
  // The meal being edited keeps its date, even if the clock moves past it.
  const [editing, setEditing] = useState<MealEditTarget | null>(initialMeal);
  const [busy, setBusy] = useState("");
  const selectedDate = initialMeal?.date ?? mealWindowAt(clock, timezone).date;
  const activeDate = editing?.date ?? selectedDate;
  const editingType = editing?.mealType;
  const {
    data: meals,
    error,
    setError,
    reload,
  } = useKioskResource<DisplayMeal[]>(
    `/api/display/meals?week=${activeDate}`,
    token,
  );
  const recipes = useKioskResource<RecipeChoice[]>(
    "/api/display/recipes",
    token,
  );

  const history = useKioskResource<DisplayMeal[]>(
    `/api/display/meals?week=${addDaysKey(activeDate, -7)}`,
    token,
  );

  useEffect(() => {
    onDialogTitleChange?.(editingType ? `Edit ${editingType}` : null);
    return () => onDialogTitleChange?.(null);
  }, [onDialogTitleChange, editingType]);

  async function save(target: MealEditTarget, name: string, recipeID?: string) {
    setBusy(recipeID ?? "custom");
    setError("");
    try {
      const response = await sendDisplayChange(
        "POST",
        "/api/display/meals",
        token,
        { ...target, name: name.trim(), ...(recipeID ? { recipeID } : {}) },
      );
      if (!response.ok) throw new Error("The meal was not saved.");
      setEditing(null);
      await reload();
      onMealChanged?.();
    } catch {
      setError("We couldn’t save that meal. Please try again.");
    } finally {
      setBusy("");
    }
  }

  if (!meals) return <ResourceStatus error={error} />;

  if (editing)
    return (
      <MealEditor
        dayLabel={
          editing.date === dayKeyAt(clock, timezone) ? "today" : "tomorrow"
        }
        currentMeal={findMeal(meals, editing)}
        recipes={recipes.data ?? []}
        recentMeals={recentMealChoices(
          history.error ? [] : (history.data ?? []),
          recipes.data ?? [],
          editing,
          findMeal(meals, editing),
        )}
        recipesError={recipes.error}
        error={error}
        busy={busy}
        onRetryRecipes={() => void recipes.reload()}
        onKeepCurrent={() => setEditing(null)}
        onSave={(name, recipeID) => void save(editing, name, recipeID)}
      />
    );

  return (
    <MealDay
      date={selectedDate}
      timezone={timezone}
      meals={meals}
      error={error}
      onEdit={(mealType) => {
        setEditing({ date: selectedDate, mealType });
        setError("");
      }}
    />
  );
}

type MealDayProps = {
  date: string;
  timezone: string;
  meals: DisplayMeal[];
  error: string;
  onEdit: (mealType: MealType) => void;
};

function MealDay({ date, timezone, meals, error, onEdit }: MealDayProps) {
  const dateLabel = new Intl.DateTimeFormat("en-GB", {
    weekday: "long",
    day: "numeric",
    month: "long",
    timeZone: timezone,
  }).format(new Date(`${date}T12:00:00Z`));
  return (
    <div className="meal-plan-app">
      <Typography
        as="p"
        variant="dialogLabel"
        className="dialog-label meal-day-label"
      >
        {dateLabel} · For everyone
      </Typography>
      {error && (
        <Typography as="p" variant="body" role="alert">
          {error}
        </Typography>
      )}
      {mealTypes.map((mealType) => (
        <div className="meal-plan-row" key={mealType}>
          <Typography as="span" variant="mealPlanLabel">
            {mealLabels[mealType]}
          </Typography>
          <button
            className="meal-choice-trigger"
            onClick={() => onEdit(mealType)}
          >
            <Typography as="span" variant="mealPlanValue">
              {findMeal(meals, { date, mealType })?.Name ?? "Choose a meal"}
            </Typography>{" "}
            <Typography as="span" variant="caption" className="muted">
              · Edit
            </Typography>
          </button>
        </div>
      ))}
      <Typography
        as="p"
        variant="dialogLabel"
        className="dialog-label meal-edit-hint"
      >
        Choose a meal to edit.
      </Typography>
    </div>
  );
}

function findMeal(meals: DisplayMeal[], { date, mealType }: MealEditTarget) {
  return meals.find((meal) => meal.Date === date && meal.MealType === mealType);
}

export function recentMealChoices(
  history: DisplayMeal[],
  recipes: RecipeChoice[],
  target: MealEditTarget,
  current?: DisplayMeal,
): DisplayMeal[] {
  const recipeNames = new Map(
    recipes.map((recipe) => [recipe.ID, recipe.Title]),
  );
  const identity = (meal: DisplayMeal) =>
    meal.RecipeID
      ? `recipe:${meal.RecipeID}`
      : `custom:${meal.Name.trim().toLowerCase()}`;
  const seen = new Set(current ? [identity(current)] : []);
  const firstDay = addDaysKey(target.date, -7);
  const choices: DisplayMeal[] = [];
  const sorted = [...history].sort((left, right) =>
    right.Date.localeCompare(left.Date),
  );
  for (const meal of sorted) {
    if (
      meal.MealType !== target.mealType ||
      meal.Date < firstDay ||
      meal.Date >= target.date
    )
      continue;
    const name = meal.RecipeID
      ? recipeNames.get(meal.RecipeID)
      : meal.Name.trim();
    if (!name || seen.has(identity(meal))) continue;
    seen.add(identity(meal));
    choices.push({ ...meal, Name: name });
    if (choices.length === 3) break;
  }
  return choices;
}
