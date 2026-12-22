"use client";

import { useState } from "react";
import { Typography } from "@/components/typography";
import type { DisplayMeal } from "@/features/display/model/display-types";

export type RecipeChoice = {
  ID: string;
  Title: string;
  MealType?: string | null;
};

type MealEditorProps = {
  dayLabel: string;
  currentMeal?: DisplayMeal;
  recipes: RecipeChoice[];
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
  const currentIsRecipe = recipes.some(
    (recipe) => recipe.Title === currentMeal?.Name,
  );
  return (
    <div className="meal-edit-view">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Choose a meal for {props.dayLabel}.
      </Typography>
      {recipesError && (
        <Typography as="p" variant="body" role="alert">
          {recipesError}{" "}
          <button className="text-action" onClick={props.onRetryRecipes}>
            <Typography as="span" variant="caption">
              Try again
            </Typography>
          </button>
        </Typography>
      )}
      {error && (
        <Typography as="p" variant="body" role="alert">
          {error}
        </Typography>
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
        {recipes.map((recipe) => (
          <MealChoice
            key={recipe.ID}
            name={recipe.Title}
            planned={recipe.Title === currentMeal?.Name}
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
