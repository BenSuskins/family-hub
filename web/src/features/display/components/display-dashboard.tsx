"use client";

import { useState, type MouseEvent, type ReactNode } from "react";
import { Typography } from "@/components/typography";
import {
  BinsCard,
  TrainsCard,
} from "@/features/display/components/dashboard/bins-and-trains-cards";
import {
  TodayCalendarCard,
  WeekCalendarCard,
} from "@/features/display/components/dashboard/calendar-cards";
import { DashboardControls } from "@/features/display/components/dashboard/dashboard-controls";
import { DashboardHeader } from "@/features/display/components/dashboard/dashboard-header";
import { DepartureCard } from "@/features/display/components/dashboard/departure-card";
import {
  ChoresCard,
  InventoryCard,
  ShoppingCard,
} from "@/features/display/components/dashboard/list-cards";
import {
  MealsCard,
  WeekMealsCard,
} from "@/features/display/components/dashboard/meal-cards";
import {
  dashboardView,
  type DashboardView,
} from "@/features/display/model/dashboard-view";
import {
  isNightAt,
  refreshAge,
} from "@/features/display/model/display-formatters";
import type {
  DisplayChore,
  DisplayInventoryArea,
  DisplayShoppingItem,
  EventDetails,
  KioskAppName,
  MealEditTarget,
  Snapshot,
} from "@/features/display/model/display-types";
import type { DisplayCardKey } from "@/lib/display-logic";

export type DisplayDashboardProps = {
  snapshot: Snapshot | null;
  shoppingItems: DisplayShoppingItem[] | null;
  inventoryAreas: DisplayInventoryArea[] | null;
  clock: Date;
  loading: boolean;
  failures: string[];
  pendingChoreId: string;
  onOpenApp: (
    app: KioskAppName | "launcher",
    event?: MouseEvent<HTMLElement>,
  ) => void;
  onEditMeal: (meal: MealEditTarget) => void;
  onOpenEvent: (details: EventDetails, event?: MouseEvent<HTMLElement>) => void;
  onSelectChore: (chore: DisplayChore, event: MouseEvent<HTMLElement>) => void;
  onCompleteAssignedChore: (chore: DisplayChore) => void;
  onToggleShopping: (item: DisplayShoppingItem) => void;
  pendingShoppingId: string;
  onRefresh: () => void;
};

export function DisplayDashboard(props: DisplayDashboardProps) {
  const { snapshot, clock, failures, loading } = props;
  const view = dashboardView(props);
  const [manualDarkMode, setManualDarkMode] = useState<boolean | null>(null);
  const isDark = manualDarkMode ?? isNightAt(clock, view.timezone);

  return (
    <main className={`wall-display-shell${isDark ? " is-dark" : ""}`}>
      <section
        className={`wall-display${isDark ? " is-dark" : ""}`}
        aria-label="Family Hub wall display"
      >
        <DashboardHeader
          clock={clock}
          timezone={view.timezone}
          localHour={view.localHour}
          weather={view.weather}
          onOpenWeather={(event) => props.onOpenApp("Weather", event)}
        />
        {failures.length > 0 && (
          <Typography
            as="div"
            variant="body"
            className="display-status"
            role="status"
          >
            {failures.join(" and ")}{" "}
            {snapshot
              ? "could not be updated. Showing saved information where available."
              : "are unavailable. The display will keep trying."}
          </Typography>
        )}
        {loading && !snapshot && (
          <Typography
            as="p"
            variant="body"
            className="display-loading"
            role="status"
          >
            Loading household information…
          </Typography>
        )}
        <div className="display-grid" data-card-count={view.cards.length}>
          {view.cards.length === 0 && <EmptyWall />}
          {cardReadingOrder
            .filter((key) => view.cards.includes(key))
            .map((key) => (
              <DashboardCard
                key={key}
                name={key}
                rank={view.cards.indexOf(key)}
                view={view}
                dashboard={props}
              />
            ))}
        </div>
        <DashboardControls
          shoppingItems={props.shoppingItems}
          isDark={isDark}
          refreshAgeLabel={
            snapshot ? refreshAge(snapshot.resourceUpdatedAt, clock) : null
          }
          onOpenApp={props.onOpenApp}
          onToggleTheme={() => setManualDarkMode(!isDark)}
          onRefresh={props.onRefresh}
        />
      </section>
    </main>
  );
}

function EmptyWall() {
  return (
    <section className="display-card empty-wall" aria-live="polite">
      <div>
        <Typography as="h2" variant="cardTitle">
          A quiet moment at home.
        </Typography>
        <Typography as="p" variant="body">
          Enabled sections appear when there is something useful to show.
        </Typography>
      </div>
    </section>
  );
}

// Focus moves through the cards in this order. Rank only changes where they sit.
const cardReadingOrder: DisplayCardKey[] = [
  "departures",
  "meals",
  "calendar",
  "week-calendar",
  "week-meals",
  "shopping",
  "inventory",
  "chores",
  "bins",
  "trains",
];

type DashboardCardProps = {
  name: DisplayCardKey;
  rank: number;
  view: DashboardView;
  dashboard: DisplayDashboardProps;
};

type CardRenderer = (props: Omit<DashboardCardProps, "name">) => ReactNode;

const cardRenderers: Record<DisplayCardKey, CardRenderer> = {
  departures: ({ rank, view, dashboard }) => {
    const departure = view.departures[0];
    return (
      <DepartureCard
        rank={rank}
        departure={departure}
        minutesUntilLeaving={view.departureMinutes}
        event={dashboard.snapshot?.events.find(
          (event) => event.ID === departure.eventID,
        )}
        timezone={view.timezone}
        onOpenEvent={dashboard.onOpenEvent}
      />
    );
  },
  meals: ({ rank, view, dashboard }) => (
    <MealsCard
      rank={rank}
      meals={view.meals}
      mealWindow={view.mealWindow}
      mealsAvailable={view.mealsAvailable}
      onEditMeal={dashboard.onEditMeal}
      onOpenMealPlan={() => dashboard.onOpenApp("Meal plan")}
    />
  ),
  calendar: ({ rank, view, dashboard }) => (
    <TodayCalendarCard
      rank={rank}
      events={view.events}
      departures={view.departures}
      today={view.dateKey}
      timezone={view.timezone}
      onOpenEvent={dashboard.onOpenEvent}
    />
  ),
  "week-calendar": ({ rank, view, dashboard }) => (
    <WeekCalendarCard
      rank={rank}
      events={view.weekEvents}
      today={view.dateKey}
      timezone={view.timezone}
      onOpenEvent={dashboard.onOpenEvent}
    />
  ),
  "week-meals": ({ rank, view, dashboard }) => (
    <WeekMealsCard
      rank={rank}
      meals={view.weekMeals}
      onOpenMealPlan={() => dashboard.onOpenApp("Meal plan")}
    />
  ),
  shopping: ({ rank, view, dashboard }) => (
    <ShoppingCard
      rank={rank}
      items={view.openShoppingItems}
      pendingId={dashboard.pendingShoppingId}
      onToggle={dashboard.onToggleShopping}
      onOpen={() => dashboard.onOpenApp("Shopping")}
    />
  ),
  inventory: ({ rank, view, dashboard }) => (
    <InventoryCard
      rank={rank}
      items={view.lowInventoryItems}
      onOpen={() => dashboard.onOpenApp("Inventory")}
    />
  ),
  chores: ({ rank, view, dashboard }) => (
    <ChoresCard
      rank={rank}
      chores={view.chores}
      people={dashboard.snapshot?.people ?? []}
      pendingId={dashboard.pendingChoreId}
      onComplete={dashboard.onCompleteAssignedChore}
      onSelect={dashboard.onSelectChore}
    />
  ),
  bins: ({ rank, view }) => (
    <BinsCard
      rank={rank}
      collections={view.collections}
      dateKey={view.dateKey}
      timezone={view.timezone}
    />
  ),
  trains: ({ rank, view, dashboard }) =>
    view.trainBoard && (
      <TrainsCard
        rank={rank}
        board={view.trainBoard}
        isLive={dashboard.snapshot?.availability.trains === "available"}
      />
    ),
};

function DashboardCard({ name, ...props }: DashboardCardProps) {
  return cardRenderers[name](props);
}
