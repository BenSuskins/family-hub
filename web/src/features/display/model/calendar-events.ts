import { clockTime } from "@/features/display/model/display-formatters";
import type { DisplayEvent } from "@/features/display/model/display-types";
import { calendarEventColor } from "@/lib/calendar-color";
import { addDaysKey, dayKeyAt } from "@/lib/display-logic";

type EventTimes = Pick<DisplayEvent, "StartTime" | "EndTime" | "AllDay">;

/**
 * The first and last household days an event covers. An end is exclusive, so an
 * event that ends at midnight does not cover the day that starts then.
 */
export function eventDays(event: EventTimes, timezone: string) {
  if (event.AllDay) {
    // All-day events are plain dates. Converting them could change the day.
    const first = event.StartTime.slice(0, 10);
    const end = event.EndTime?.slice(0, 10) ?? first;
    return { first, last: end > first ? addDaysKey(end, -1) : first };
  }
  const start = Date.parse(event.StartTime);
  const end = event.EndTime ? Date.parse(event.EndTime) : start;
  const lastMoment = end > start ? end - 1 : start;
  return {
    first: dayKeyAt(new Date(start), timezone),
    last: dayKeyAt(new Date(lastMoment), timezone),
  };
}

export function eventOverlapsDays(
  event: EventTimes,
  firstDay: string,
  lastDay: string,
  timezone: string,
) {
  const { first, last } = eventDays(event, timezone);
  return first <= lastDay && last >= firstDay;
}

/** The different event colours on each day of a range that has any events. */
export function eventColorsByDay(
  events: DisplayEvent[],
  firstDay: string,
  lastDay: string,
  timezone: string,
) {
  const colorsByDay = new Map<string, string[]>();
  for (const event of events) {
    const color = calendarEventColor(event.Color);
    const { first, last } = eventDays(event, timezone);
    const end = last < lastDay ? last : lastDay;
    let day = first > firstDay ? first : firstDay;
    for (; day <= end; day = addDaysKey(day, 1)) {
      const colors = colorsByDay.get(day) ?? [];
      if (!colors.includes(color)) colorsByDay.set(day, [...colors, color]);
    }
  }
  return colorsByDay;
}

/** Describes an event's time as seen on one of the days it covers. */
export function eventTimeOnDay(
  event: EventTimes,
  day: string,
  timezone: string,
) {
  if (event.AllDay) return "All day";
  const { first, last } = eventDays(event, timezone);
  if (day === first) return clockTime(event.StartTime, timezone);
  if (day === last && event.EndTime)
    return `Until ${clockTime(event.EndTime, timezone)}`;
  return "All day";
}
