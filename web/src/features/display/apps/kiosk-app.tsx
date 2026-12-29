"use client";

import dynamic from "next/dynamic";
import { Typography } from "@/components/typography";
import { KioskScratchpad } from "@/components/kiosk-scratchpad";
import type { RecipeShoppingProps } from "@/features/display/apps/recipe-ingredients";
import type {
  DisplayShoppingItem,
  MealEditTarget,
} from "@/features/display/model/display-types";

type SharedAppProps = { token: string };
type ShoppingItem = {
  id: string;
  name: string;
  purchased: boolean;
  version: number;
};
type ShoppingAppProps = SharedAppProps & {
  items: ShoppingItem[] | null;
  error: string;
  reload: () => Promise<void>;
};
type CalendarAppProps = SharedAppProps & { timezone: string; clock: Date };
type WeatherAppProps = CalendarAppProps;
type MealPlanAppProps = WeatherAppProps & {
  initialMeal: MealEditTarget | null;
  onMealChanged: () => void;
  onDialogTitleChange?: (title: string | null) => void;
};

const Shopping = dynamic<ShoppingAppProps>(
  () =>
    import("@/features/display/apps/shopping-app").then(
      (module) => module.ShoppingApp,
    ),
  { loading: LoadingApp },
);
const Calendar = dynamic<CalendarAppProps>(
  () =>
    import("@/features/display/apps/calendar-app").then(
      (module) => module.CalendarApp,
    ),
  { loading: LoadingApp },
);
const Recipes = dynamic<RecipeShoppingProps>(
  () =>
    import("@/features/display/apps/recipes-app").then(
      (module) => module.RecipesApp,
    ),
  { loading: LoadingApp },
);
const MealPlan = dynamic<MealPlanAppProps>(
  () =>
    import("@/features/display/apps/meal-plan-app").then(
      (module) => module.MealPlanApp,
    ),
  { loading: LoadingApp },
);
type InventoryAppProps = SharedAppProps & {
  onInventoryChanged: () => Promise<void>;
  initialLowOnly: boolean;
  shoppingItems: DisplayShoppingItem[] | null;
  shoppingError: string;
  onShoppingChanged: () => Promise<void>;
};

const Inventory = dynamic<InventoryAppProps>(
  () =>
    import("@/features/display/apps/inventory-app").then(
      (module) => module.InventoryApp,
    ),
  { loading: LoadingApp },
);
const Weather = dynamic<WeatherAppProps>(
  () =>
    import("@/features/display/apps/weather-app").then(
      (module) => module.WeatherApp,
    ),
  { loading: LoadingApp },
);

type KioskAppProps =
  | ({
      app: "Notes";
      onScratchpadSaveReady: (save: (() => Promise<void>) | null) => void;
    } & SharedAppProps)
  | ({
      app: "Shopping";
      items: ShoppingItem[] | null;
      error: string;
      reload: () => Promise<void>;
    } & SharedAppProps)
  | ({ app: "Inventory" } & InventoryAppProps)
  | ({ app: "Calendar" } & CalendarAppProps)
  | ({ app: "Recipes" } & RecipeShoppingProps)
  | ({ app: "Meal plan" } & MealPlanAppProps)
  | ({ app: "Weather" } & WeatherAppProps);

export function KioskApp(props: KioskAppProps) {
  if (props.app === "Notes")
    return (
      <KioskScratchpad
        token={props.token}
        onSaveReady={props.onScratchpadSaveReady}
      />
    );
  if (props.app === "Shopping")
    return (
      <Shopping
        token={props.token}
        items={props.items}
        error={props.error}
        reload={props.reload}
      />
    );
  if (props.app === "Calendar")
    return (
      <Calendar
        token={props.token}
        timezone={props.timezone}
        clock={props.clock}
      />
    );
  if (props.app === "Recipes")
    return (
      <Recipes
        token={props.token}
        shoppingItems={props.shoppingItems}
        shoppingError={props.shoppingError}
        onShoppingChanged={props.onShoppingChanged}
      />
    );
  if (props.app === "Meal plan")
    return (
      <MealPlan
        token={props.token}
        timezone={props.timezone}
        clock={props.clock}
        initialMeal={props.initialMeal}
        onMealChanged={props.onMealChanged}
        onDialogTitleChange={props.onDialogTitleChange}
      />
    );
  if (props.app === "Inventory")
    return (
      <Inventory
        token={props.token}
        onInventoryChanged={props.onInventoryChanged}
        initialLowOnly={props.initialLowOnly}
        shoppingItems={props.shoppingItems}
        shoppingError={props.shoppingError}
        onShoppingChanged={props.onShoppingChanged}
      />
    );
  return (
    <Weather
      token={props.token}
      timezone={props.timezone}
      clock={props.clock}
    />
  );
}

function LoadingApp() {
  return (
    <Typography as="p" variant="body" className="display-loading" role="status">
      Loading app…
    </Typography>
  );
}
