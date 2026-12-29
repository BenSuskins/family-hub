"use client";

import { useState } from "react";
import { Typography } from "@/components/typography";
import type { DisplayMeal } from "@/features/display/model/display-types";

import styles from "./meal-plan-app.module.css";

export type RecipeChoice = {
  ID: string;
  Title: string;
  MealType?: string | null;
};

const recipeMealTypes = [
  { value: "", label: "All" },
  { value: "breakfast", label: "Breakfast" },
  { value: "lunch", label: "Lunch" },
  { value: "dinner", label: "Dinner" },
  { value: "side", label: "Side" },
  { value: "dessert", label: "Dessert" },
];

type MealEditorProps = {
  dayLabel: string;
  currentMeal?: DisplayMeal;
  recipes: RecipeChoice[];
  recentMeals?: DisplayMeal[];
  recipesError: string;
  error: string;
  /** The recipe being saved, or "custom". Empty when nothing is saving. */
  busy: string;
  onRetryRecipes: () => void;
  onKeepCurrent: () => void;
  onSave: (name: string, recipeID?: string) => void;
};

export function MealEditor(props: MealEditorProps) {
  const { currentMeal, recipes, recipesError, error, busy, onSave } = props;
  const [customName, setCustomName] = useState<string | null>(null);
  // Empty shows every recipe.
  const [mealType, setMealType] = useState("");
  const visibleRecipes = mealType
    ? recipes.filter((recipe) => recipe.MealType === mealType)
    : recipes;
  const currentIsRecipe = recipes.some(
    (recipe) => recipe.ID === currentMeal?.RecipeID,
  );
  const recentChoices = mealType ? [] : (props.recentMeals ?? []);
  const recentRecipeIDs = new Set(recentChoices.map((meal) => meal.RecipeID));
  const remainingRecipes = visibleRecipes.filter(
    (recipe) => !recentRecipeIDs.has(recipe.ID),
  );
  return (
    <div className="meal-edit-view">
      <button
        className={`text-action ${styles.back}`}
        onClick={props.onKeepCurrent}
        disabled={Boolean(busy)}
      >
        Back to meal plan
      </button>
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Choose a meal for {props.dayLabel}.
      </Typography>
      {recipesError && (
        <RecipeLoadError
          message={recipesError}
          onRetry={props.onRetryRecipes}
        />
      )}
      {error && (
        <Typography as="p" variant="body" role="alert">
          {error}
        </Typography>
      )}
      {recipes.length > 0 && (
        <MealTypeFilter selected={mealType} onSelect={setMealType} />
      )}
      <div className="meal-choice-list">
        {currentMeal && !currentIsRecipe && (
          <MealChoice
            name={currentMeal.Name}
            planned
            disabled={Boolean(busy)}
            onChoose={props.onKeepCurrent}
          />
        )}
        {mealType && visibleRecipes.length === 0 && (
          <Typography
            as="p"
            variant="mealChoiceHint"
            className="meal-filter-empty"
            role="status"
          >
            No {mealType} recipes yet.
          </Typography>
        )}
        <RecentChoices
          choices={recentChoices}
          busy={busy}
          hasMoreRecipes={remainingRecipes.length > 0}
          onSave={onSave}
        />
        {remainingRecipes.map((recipe) => (
          <MealChoice
            key={recipe.ID}
            name={recipe.Title}
            planned={recipe.ID === currentMeal?.RecipeID}
            saving={busy === recipe.ID}
            disabled={Boolean(busy)}
            onChoose={() => onSave(recipe.Title, recipe.ID)}
          />
        ))}
        <button
          className="meal-choice custom-meal-choice"
          onClick={() => setCustomName("")}
          disabled={Boolean(busy)}
        >
          <Typography as="span" variant="customMealChoice">
            Something else
          </Typography>
          <Typography as="span" variant="mealChoiceHint" className="muted">
            Type a meal
          </Typography>
        </button>
      </div>
      {customName !== null && (
        <CustomMealForm
          name={customName}
          busy={Boolean(busy)}
          onNameChange={setCustomName}
          onSave={() => onSave(customName)}
        />
      )}
    </div>
  );
}

function RecipeLoadError({
  message,
  onRetry,
}: {
  message: string;
  onRetry: () => void;
}) {
  return (
    <Typography as="p" variant="body" role="alert">
      {message}{" "}
      <button className="text-action" onClick={onRetry}>
        <Typography as="span" variant="caption">
          Try again
        </Typography>
      </button>
    </Typography>
  );
}

function RecentChoices({
  choices,
  busy,
  hasMoreRecipes,
  onSave,
}: {
  choices: DisplayMeal[];
  busy: string;
  hasMoreRecipes: boolean;
  onSave: MealEditorProps["onSave"];
}) {
  if (!choices.length) return null;
  return (
    <>
      <Typography as="h3" variant="dialogLabel" className="meal-recent-heading">
        Recently planned
      </Typography>
      {choices.map((meal) => (
        <MealChoice
          key={
            meal.RecipeID ? `recipe:${meal.RecipeID}` : `custom:${meal.Name}`
          }
          name={meal.Name}
          planned={false}
          saving={Boolean(meal.RecipeID) && busy === meal.RecipeID}
          disabled={Boolean(busy)}
          onChoose={() => onSave(meal.Name, meal.RecipeID ?? undefined)}
        />
      ))}
      {hasMoreRecipes && (
        <Typography
          as="h3"
          variant="dialogLabel"
          className="meal-recent-heading"
        >
          More recipes
        </Typography>
      )}
    </>
  );
}

type MealTypeFilterProps = {
  selected: string;
  onSelect: (mealType: string) => void;
};

function MealTypeFilter({ selected, onSelect }: MealTypeFilterProps) {
  return (
    <div
      className="meal-type-filter"
      role="group"
      aria-label="Filter recipes by meal type"
    >
      {recipeMealTypes.map(({ value, label }) => (
        <button
          key={label}
          aria-pressed={selected === value}
          onClick={() => onSelect(value)}
        >
          <Typography as="span" variant="caption">
            {label}
          </Typography>
        </button>
      ))}
    </div>
  );
}

type MealChoiceProps = {
  name: string;
  planned: boolean;
  saving?: boolean;
  disabled: boolean;
  onChoose: () => void;
};

function MealChoice({
  name,
  planned,
  saving,
  disabled,
  onChoose,
}: MealChoiceProps) {
  return (
    <button
      className="meal-choice"
      aria-pressed={planned}
      disabled={disabled}
      onClick={onChoose}
    >
      <Typography as="span" variant="mealChoice">
        {name}
      </Typography>
      {planned ? (
        <Typography as="strong" variant="mealChoiceStatus">
          Planned
        </Typography>
      ) : (
        <Typography as="span" variant="mealChoiceHint" className="muted">
          {saving ? "Saving…" : "Choose"}
        </Typography>
      )}
    </button>
  );
}

type CustomMealFormProps = {
  name: string;
  busy: boolean;
  onNameChange: (name: string) => void;
  onSave: () => void;
};

function CustomMealForm({
  name,
  busy,
  onNameChange,
  onSave,
}: CustomMealFormProps) {
  return (
    <form
      className="meal-custom-form"
      onSubmit={(event) => {
        event.preventDefault();
        if (name.trim()) onSave();
      }}
    >
      <label>
        <Typography as="span" variant="caption">
          Meal idea
        </Typography>
        <input
          aria-label="Meal idea"
          autoFocus
          value={name}
          onChange={(event) => onNameChange(event.target.value)}
          placeholder="Enter a meal"
        />
      </label>
      <button className="action-button" disabled={!name.trim() || busy}>
        <Typography as="span" variant="caption">
          {busy ? "Saving…" : "Save meal"}
        </Typography>
      </button>
    </form>
  );
}
