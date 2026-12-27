import { Typography } from "@/components/typography";
import {
  Card,
  CardAction,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import { shortDate } from "@/features/display/model/display-formatters";
import type {
  DisplayMeal,
  MealEditTarget,
  MealType,
} from "@/features/display/model/display-types";
import type { MealWindow } from "@/lib/display-logic";

const mealTypes = ["breakfast", "lunch", "dinner"] as const;

type MealsCardProps = CardProps & {
  meals: DisplayMeal[];
  mealWindow: MealWindow;
  mealsAvailable: boolean;
  onEditMeal: (meal: MealEditTarget) => void;
  onOpenMealPlan: () => void;
};

export function MealsCard({
  rank,
  meals,
  mealWindow,
  mealsAvailable,
  onEditMeal,
  onOpenMealPlan,
}: MealsCardProps) {
  return (
    <Card
      rank={rank}
      className="meal-card"
      role="group"
      aria-label={`${mealWindow.label}’s meals`}
    >
      <CardHeading icon="meals" title={`${mealWindow.label}’s meals`} />
      <div className="meal-agenda">
        {mealTypes.map((type) => {
          const meal = meals.find((item) => item.MealType === type);
          const isNext = type === mealWindow.nextMeal;
          return (
            (meal || (isNext && mealsAvailable)) && (
              <MealAgendaRow
                key={type}
                type={type}
                name={meal?.Name}
                isNext={isNext}
                dayLabel={mealWindow.label}
                onEdit={() =>
                  onEditMeal({ date: mealWindow.date, mealType: type })
                }
              />
            )
          );
        })}
      </div>
      <div className="meal-card-footer">
        <CardAction label="Edit meals" onClick={onOpenMealPlan} />
      </div>
    </Card>
  );
}

function MealAgendaRow({
  type,
  name,
  isNext,
  dayLabel,
  onEdit,
}: {
  type: MealType;
  name?: string;
  isNext: boolean;
  dayLabel: string;
  onEdit: () => void;
}) {
  return (
    <button
      className={`meal-agenda-row${isNext ? " meal-current" : ""}`}
      aria-label={`${name ? "Edit" : "Plan"} ${dayLabel.toLowerCase()}’s ${type}${name ? ": " + name : ""}`}
      onClick={onEdit}
    >
      <Typography as="span" variant="caption">
        {type}
      </Typography>
      <Typography as="strong" variant="caption">
        {name ?? "Choose a meal"}
      </Typography>
      {isNext && (
        <Typography as="small" variant="cardHint">
          Up next
        </Typography>
      )}
    </button>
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
