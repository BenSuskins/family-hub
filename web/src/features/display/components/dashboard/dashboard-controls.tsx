import type { MouseEvent } from "react";
import {
  BookOpen,
  CalendarDays,
  Moon,
  NotebookPen,
  Package,
  ShoppingCart,
  Sun,
  Utensils,
  type LucideIcon,
} from "lucide-react";
import { Typography } from "@/components/typography";
import type {
  DisplayShoppingItem,
  KioskAppName,
} from "@/features/display/model/display-types";

const launcherApps: { name: KioskAppName; icon: LucideIcon }[] = [
  { name: "Shopping", icon: ShoppingCart },
  { name: "Notes", icon: NotebookPen },
  { name: "Calendar", icon: CalendarDays },
  { name: "Recipes", icon: BookOpen },
  { name: "Meal plan", icon: Utensils },
  { name: "Inventory", icon: Package },
];

type DashboardControlsProps = {
  shoppingItems: DisplayShoppingItem[] | null;
  isDark: boolean;
  refreshAgeLabel: string | null;
  onOpenApp: (app: KioskAppName, event: MouseEvent<HTMLElement>) => void;
  onToggleTheme: () => void;
  onRefresh: () => void;
};

export function DashboardControls({
  shoppingItems,
  isDark,
  refreshAgeLabel,
  onOpenApp,
  onToggleTheme,
  onRefresh,
}: DashboardControlsProps) {
  const themeLabel = `Switch to ${isDark ? "light" : "dark"} mode`;
  const refreshHint = refreshAgeLabel
    ? `; last successful refresh ${refreshAgeLabel}`
    : "";
  return (
    <div className="display-controls">
      <nav className="display-launcher" aria-label="Family apps">
        {launcherApps.map(({ name, icon: Icon }) => (
          <button key={name} onClick={(event) => onOpenApp(name, event)}>
            <Icon
              size={21}
              strokeWidth={1.7}
              aria-hidden="true"
              className="display-icon"
            />
            <Typography as="span" variant="caption">
              {name === "Shopping" && shoppingItems
                ? `${name} (${shoppingItems.filter((item) => !item.purchased).length})`
                : name}
            </Typography>
          </button>
        ))}
      </nav>
      <footer className="display-footer">
        <button
          className="display-theme-toggle"
          aria-label={themeLabel}
          title={themeLabel}
          onClick={onToggleTheme}
        >
          {isDark ? (
            <Sun size={20} strokeWidth={1.7} aria-hidden="true" />
          ) : (
            <Moon size={20} strokeWidth={1.7} aria-hidden="true" />
          )}
        </button>
        <button
          aria-label={`Refresh display data${refreshHint}`}
          onClick={onRefresh}
        >
          <Typography as="span" variant="caption">
            Refresh
          </Typography>
          {refreshAgeLabel && (
            <Typography as="small" variant="cardHint">
              {" "}
              ({refreshAgeLabel})
            </Typography>
          )}
        </button>
      </footer>
    </div>
  );
}
