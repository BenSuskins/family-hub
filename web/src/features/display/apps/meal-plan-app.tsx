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
import {
  addDaysKey,
  dayKeyAt,
  mealWindowAt,
  rollingDateKeys,
} from "@/lib/display-logic";

import styles from "./meal-plan-app.module.css";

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
  const today = dayKeyAt(clock, timezone);
  const picker = useMealDatePicker(
    today,
    initialMeal?.date ?? mealWindowAt(clock, timezone).date,
    () => setEditing(null),
  );
  const { selectedDate, weekStart } = picker;
  const [saveError, setSaveError] = useState("");
  const activeDate = editing?.date ?? selectedDate;
  const editingType = editing?.mealType;
  const {
    data: meals,
    error,
    reload,
  } = useKioskResource<DisplayMeal[]>(
    `/api/display/meals?week=${weekStart}`,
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
    onDialogTitleChange?.(editingType ? `Edit ${editingType}` : "Meal plan");
    return () => onDialogTitleChange?.(null);
  }, [onDialogTitleChange, editingType]);

  async function save(target: MealEditTarget, name: string, recipeID?: string) {
    setBusy(recipeID ?? "custom");
    setSaveError("");
    try {
      const response = await sendDisplayChange(
        "POST",
        "/api/display/meals",
        token,
        { ...target, name: name.trim(), ...(recipeID ? { recipeID } : {}) },
      );
      if (!response.ok) throw new Error("The meal was not saved.");
      await reload();
      setEditing(null);
      onMealChanged?.();
    } catch {
      setSaveError("We couldn’t save that meal. Please try again.");
    } finally {
      setBusy("");
    }
  }

  if (editing && meals && !error)
    return (
      <MealEditor
        dayLabel={mealDateLabel(editing.date, today)}
        currentMeal={findMeal(meals, editing)}
        recipes={recipes.data ?? []}
        recentMeals={recentMealChoices(
          history.error ? [] : (history.data ?? []),
          recipes.data ?? [],
          editing,
          findMeal(meals, editing),
        )}
        recipesError={recipes.error}
        error={saveError}
        busy={busy}
        onRetryRecipes={() => void recipes.reload()}
        onKeepCurrent={() => {
          setSaveError("");
          setEditing(null);
        }}
        onSave={(name, recipeID) => void save(editing, name, recipeID)}
      />
    );

  return (
    <MealWeek
      picker={picker}
      resource={{ meals, error, reload }}
      onEdit={(mealType) => {
        setEditing({ date: selectedDate, mealType });
        setSaveError("");
      }}
    />
  );
}

function MealWeek({
  picker,
  resource: { meals, error, reload },
  onEdit,
}: {
  picker: MealDatePickerProps;
  resource: {
    meals: DisplayMeal[] | null;
    error: string;
    reload: () => Promise<void>;
  };
  onEdit: (mealType: MealType) => void;
}) {
  return (
    <div className="meal-plan-app">
      <MealDatePicker {...picker} />
      {meals && !error ? (
        <MealDay date={picker.selectedDate} meals={meals} onEdit={onEdit} />
      ) : (
        <div className={styles.weekStatus}>
          <ResourceStatus error={error} />
          {error && (
            <button className="calendar-today" onClick={() => void reload()}>
              Try again
            </button>
          )}
        </div>
      )}
    </div>
  );
}

const fullDate = new Intl.DateTimeFormat("en-GB", {
  weekday: "long",
  day: "numeric",
  month: "long",
  timeZone: "UTC",
});

function mealDateLabel(date: string, today: string) {
  if (date === today) return "today";
  if (date === addDaysKey(today, 1)) return "tomorrow";
  return fullDate.format(new Date(`${date}T12:00:00Z`));
}

type MealDatePickerProps = {
  weekStart: string;
  selectedDate: string;
  today: string;
  onSelect: (date: string) => void;
  onMove: (weeks: number) => void;
  onToday: () => void;
};

function useMealDatePicker(
  today: string,
  initialDate: string,
  closeEditor: () => void,
): MealDatePickerProps {
  const [selectedDate, setSelectedDate] = useState(initialDate);
  const [weekStart, setWeekStart] = useState(today);
  return {
    weekStart,
    selectedDate,
    today,
    onSelect: (date) => {
      closeEditor();
      setSelectedDate(date);
    },
    onMove: (offset) => {
      closeEditor();
      setWeekStart(addDaysKey(weekStart, offset * 7));
      setSelectedDate(addDaysKey(selectedDate, offset * 7));
    },
    onToday: () => {
      closeEditor();
      setWeekStart(today);
      setSelectedDate(today);
    },
  };
}

function MealDatePicker({
  weekStart,
  selectedDate,
  today,
  onSelect,
  onMove,
  onToday,
}: MealDatePickerProps) {
  const shortDay = new Intl.DateTimeFormat("en-GB", {
    weekday: "short",
    day: "numeric",
    month: "short",
    timeZone: "UTC",
  });
  return (
    <div className={styles.datePicker}>
      <div className={styles.weekToolbar}>
        <button className="calendar-today" onClick={() => onMove(-1)}>
          Previous week
        </button>
        <button
          className="calendar-today"
          onClick={onToday}
          disabled={selectedDate === today && weekStart === today}
        >
          Today
        </button>
        <button className="calendar-today" onClick={() => onMove(1)}>
          Next week
        </button>
      </div>
      <div
        className={styles.weekDays}
        role="group"
        aria-label="Choose meal date"
      >
        {rollingDateKeys(weekStart, 7).map((date) => (
          <button
            key={date}
            aria-pressed={date === selectedDate}
            aria-label={fullDate.format(new Date(`${date}T12:00:00Z`))}
            onClick={() => onSelect(date)}
          >
            {shortDay.format(new Date(`${date}T12:00:00Z`))}
          </button>
        ))}
      </div>
    </div>
  );
}

type MealDayProps = {
  date: string;
  meals: DisplayMeal[];
  onEdit: (mealType: MealType) => void;
};

function MealDay({ date, meals, onEdit }: MealDayProps) {
  const dateLabel = fullDate.format(new Date(`${date}T12:00:00Z`));
  return (
    <div className="meal-plan-app">
      <Typography
        as="p"
        variant="dialogLabel"
        className="dialog-label meal-day-label"
      >
        {dateLabel} · For everyone
      </Typography>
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
