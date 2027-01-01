import { dayKeyAt } from "@/lib/display-logic";

const hourMilliseconds = 60 * 60 * 1000;

/** The API can return a civil date or an instant at local midnight. */
export function forecastDayKey(value: string, timezone: string): string | null {
  if (/^\d{4}-\d{2}-\d{2}$/.test(value)) return value;
  const instant = new Date(value);
  return Number.isFinite(instant.getTime())
    ? dayKeyAt(instant, timezone)
    : null;
}

/** Drop cached hours that have already ended; only the current hour is "Now". */
export function upcomingForecastHours<T extends { time: string }>(
  hours: T[],
  clock: Date,
): { hour: T; isCurrent: boolean }[] {
  const now = clock.getTime();
  return hours
    .map((hour) => ({ hour, start: Date.parse(hour.time) }))
    .filter(
      ({ start }) => Number.isFinite(start) && start + hourMilliseconds > now,
    )
    .sort((a, b) => a.start - b.start)
    .slice(0, 6)
    .map(({ hour, start }) => ({ hour, isCurrent: start <= now }));
}

export function rainChance(value: number | null | undefined) {
  return value == null || !Number.isFinite(value)
    ? "Not available"
    : `${Math.round(value)}%`;
}
