import { clockTime } from "@/features/display/model/display-formatters";
import type { DisplayEvent } from "@/features/display/model/display-types";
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

export type EventSpan = { event: DisplayEvent; first: string; last: string };
type EventBar = EventSpan & { lane: number };

/** Events with the days they cover, longest first so long bars stay on top. */
export function eventSpans(
  events: DisplayEvent[],
  timezone: string,
): EventSpan[] {
  const length = ({ first, last }: EventSpan) =>
    Date.parse(last) - Date.parse(first);
  return events
    .map((event) => ({ event, ...eventDays(event, timezone) }))
    .sort(
      (one, other) =>
        length(other) - length(one) ||
        one.event.StartTime.localeCompare(other.event.StartTime),
    );
}

/**
 * Places spans as bars that never overlap in a lane, cut to a range of days.
 * Spans that find no free lane are counted on each day they cover.
 */
export function spanBars(
  spans: EventSpan[],
  firstDay: string,
  lastDay: string,
  laneCount: number,
) {
  const bars: EventBar[] = [];
  const hiddenByDay = new Map<string, number>();
  for (const span of spans) {
    if (span.first > lastDay || span.last < firstDay) continue;
    const first = span.first > firstDay ? span.first : firstDay;
    const last = span.last < lastDay ? span.last : lastDay;
    const isFree = (lane: number) =>
      !bars.some(
        (bar) => bar.lane === lane && bar.first <= last && bar.last >= first,
      );
    const lane = Array.from({ length: laneCount }, (_, index) => index).find(
      isFree,
    );
    if (lane !== undefined) {
      bars.push({ event: span.event, first, last, lane });
      continue;
    }
    for (let day = first; day <= last; day = addDaysKey(day, 1))
      hiddenByDay.set(day, (hiddenByDay.get(day) ?? 0) + 1);
  }
  return { bars, hiddenByDay };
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
