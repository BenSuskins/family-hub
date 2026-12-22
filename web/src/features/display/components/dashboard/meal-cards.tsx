import type { KeyboardEvent, MouseEvent } from "react";
import { Typography } from "@/components/typography";
import {
  Card,
  CardAction,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import { shortDate } from "@/features/display/model/display-formatters";
import type { DisplayMeal } from "@/features/display/model/display-types";
import type { MealWindow } from "@/lib/display-logic";

const mealTypes = ["breakfast", "lunch", "dinner"] as const;

type MealsCardProps = CardProps & {
  meals: DisplayMeal[];
  mealWindow: MealWindow;
  onOpenMealPlan: (event?: MouseEvent<HTMLElement>) => void;
};

export function MealsCard({
  rank,
  meals,
  mealWindow,
  onOpenMealPlan,
}: MealsCardProps) {
  function openFromCard(event: MouseEvent<HTMLElement>) {
    const isButton =
      event.target instanceof Element && event.target.closest("button");
    if (!isButton) onOpenMealPlan(event);
  }
  function openFromKeyboard(event: KeyboardEvent<HTMLElement>) {
    const opensCard = event.key === "Enter" || event.key === " ";
    if (!opensCard || event.target !== event.currentTarget) return;
    event.preventDefault();
    onOpenMealPlan();
  }
  return (
    <Card
      rank={rank}
      className="meal-card"
      role="group"
      aria-label={`${mealWindow.label}’s meals`}
      tabIndex={0}
      onClick={openFromCard}
      onKeyDown={openFromKeyboard}
    >
      <CardHeading icon="meals" title={`${mealWindow.label}’s meals`} />
      <div className="meal-agenda">
        {mealTypes.map((type) => {
          const meal = meals.find((item) => item.MealType === type);
          return (
            meal && (
              <MealAgendaRow
                key={`${meal.Date}-${meal.MealType}`}
                meal={meal}
                isNext={type === mealWindow.nextMeal}
              />
            )
          );
        })}
      </div>
      <div className="meal-card-footer">
        <CardAction
          label="Edit meals"
          onClick={(event) => {
            event.stopPropagation();
            onOpenMealPlan(event);
          }}
        />
      </div>
    </Card>
  );
}

function MealAgendaRow({
  meal,
  isNext,
}: {
  meal: DisplayMeal;
  isNext: boolean;
}) {
  return (
    <div className={`meal-agenda-row${isNext ? " meal-current" : ""}`}>
      <Typography as="span" variant="caption">
        {meal.MealType}
      </Typography>
      <Typography as="strong" variant="caption">
        {meal.Name}
      </Typography>
      {isNext && (
        <Typography as="small" variant="cardHint">
          Up next
        </Typography>
      )}
    </div>
  );
}

type WeekMealsCardProps = CardProps & {
  meals: DisplayMeal[];
  onOpenMealPlan: () => void;
};

export function WeekMealsCard({
  rank,
  meals,
  onOpenMealPlan,
}: WeekMealsCardProps) {
  return (
    <Card
      rank={rank}
      className="meal-card week-meal-card"
      aria-label="Meals for the next seven days"
    >
      <CardHeading
        icon="meals"
        title="Meals this week"
        hint={`${meals.length} planned`}
      />
      <div className="week-meal-list">
        {meals.map((meal) => (
          <div className="week-meal-row" key={`${meal.Date}-${meal.MealType}`}>
            <Typography as="span" variant="caption">
              {shortDate(meal.Date)}
            </Typography>
            <Typography as="small" variant="cardHint">
              {meal.MealType}
            </Typography>
            <Typography as="strong" variant="caption">
              {meal.Name}
            </Typography>
          </div>
        ))}
      </div>
      <div className="meal-card-footer">
        <CardAction label="Open meal plan" onClick={() => onOpenMealPlan()} />
      </div>
    </Card>
  );
}
