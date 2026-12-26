"use client";

import { useMemo, type CSSProperties } from "react";
import { Typography } from "@/components/typography";
import {
  eventSpans,
  spanBars,
  type EventSpan,
} from "@/features/display/model/calendar-events";
import { calendarEventColor } from "@/lib/calendar-color";
import { addDaysKey, mondayKey, type DisplayEvent } from "@/lib/display-logic";

const monthNumbers = Array.from({ length: 12 }, (_, index) => index + 1);
const dayNumbers = Array.from({ length: 31 }, (_, index) => index + 1);
const laneCount = 2;
const shortMonth = new Intl.DateTimeFormat("en-GB", {
  month: "short",
  timeZone: "UTC",
});
const dayAndMonth = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "long",
  timeZone: "UTC",
});
const weekdayLetter = new Intl.DateTimeFormat("en-GB", {
  weekday: "narrow",
  timeZone: "UTC",
});

type OpenWeek = (day: string) => void;

/** A wall planner: one row for each month and one column for each day. */
export function YearCalendar({
  year,
  today,
  events,
  timezone,
  onOpenWeek,
}: {
  year: number;
  today: string;
  events: DisplayEvent[];
  timezone: string;
  onOpenWeek: OpenWeek;
}) {
  const spans = useMemo(() => eventSpans(events, timezone), [events, timezone]);
  return (
    <div className="year-scroll">
      <div
        className="year-grid"
        role="group"
        aria-label={`Family calendar, ${year}`}
      >
        <div className="year-row year-header" aria-hidden="true">
          {dayNumbers.map((day) => (
            <Typography
              as="span"
              variant="calendarYearDay"
              key={day}
              style={{ gridColumn: day + 1 }}
            >
              {day}
            </Typography>
          ))}
        </div>
        {monthNumbers.map((month) => (
          <MonthRow
            key={month}
            month={`${year}-${String(month).padStart(2, "0")}`}
            today={today}
            spans={spans}
            onOpenWeek={onOpenWeek}
          />
        ))}
      </div>
    </div>
  );
}

function MonthRow({
  month,
  today,
  spans,
  onOpenWeek,
}: {
  month: string;
  today: string;
  spans: EventSpan[];
  onOpenWeek: OpenWeek;
}) {
  const weeks = monthWeeks(month);
  const { bars, hiddenByDay } = useMemo(
    () => spanBars(spans, `${month}-01`, lastDayOf(month), laneCount),
    [spans, month],
  );
  return (
    <div className={`year-row${today.startsWith(month) ? " is-current" : ""}`}>
      <Typography as="strong" variant="calendarMonth">
        {shortMonth.format(noon(month + "-01"))}
      </Typography>
      {weeks.map((days) => (
        <MonthWeek
          key={days[0]}
          days={days}
          today={today}
          eventCount={
            spans.filter(
              ({ first, last }) =>
                first <= days[days.length - 1] && last >= days[0],
            ).length
          }
          hiddenByDay={hiddenByDay}
          onOpenWeek={onOpenWeek}
        />
      ))}
      {bars.map(({ event, first, last, lane }) => (
        <Typography
          as="span"
          variant="calendarYearEvent"
          className="year-event"
          key={event.ID}
          style={
            {
              "--event-color": calendarEventColor(event.Color),
              gridColumn: `${dayColumn(first)} / ${dayColumn(last) + 1}`,
              gridRow: lane + 2,
            } as CSSProperties
          }
        >
          {event.Title}
        </Typography>
      ))}
    </div>
  );
}

/** The part of a week inside one month, as a single target that opens it. */
function MonthWeek({
  days,
  today,
  eventCount,
  hiddenByDay,
  onOpenWeek,
}: {
  days: string[];
  today: string;
  eventCount: number;
  hiddenByDay: Map<string, number>;
  onOpenWeek: OpenWeek;
}) {
  const [first] = days;
  return (
    <button
      className="year-week"
      style={{
        gridColumn: `${dayColumn(first)} / span ${days.length}`,
        gridTemplateColumns: `repeat(${days.length}, minmax(0, 1fr))`,
      }}
      aria-label={`Week of ${dayAndMonth.format(noon(first))}, ${eventCountLabel(eventCount)}`}
      aria-current={days.includes(today) ? "date" : undefined}
      onClick={() => onOpenWeek(first)}
    >
      {days.map((day) => (
        <span className={dayClass(day, today)} key={day}>
          <Typography as="span" variant="calendarYearDay">
            {weekdayLetter.format(noon(day))}
          </Typography>
          {hiddenByDay.has(day) && (
            <Typography
              as="small"
              variant="calendarYearEvent"
              className="year-more"
            >
              +{hiddenByDay.get(day)}
            </Typography>
          )}
        </span>
      ))}
    </button>
  );
}

function dayClass(day: string, today: string) {
  const isWeekend = [0, 6].includes(noon(day).getUTCDay());
  return ["year-day", isWeekend && "is-weekend", day === today && "is-today"]
    .filter(Boolean)
    .join(" ");
}

/** A month's days, split where each new week starts. */
function monthWeeks(month: string) {
  const weeks: string[][] = [];
  let day = `${month}-01`;
  while (day.startsWith(month)) {
    const nextMonday = addDaysKey(mondayKey(day), 7);
    const days: string[] = [];
    for (; day < nextMonday && day.startsWith(month); day = addDaysKey(day, 1))
      days.push(day);
    weeks.push(days);
  }
  return weeks;
}

function lastDayOf(month: string) {
  return addDaysKey(addDaysKey(`${month}-28`, 4).slice(0, 7) + "-01", -1);
}

/** Column 1 holds the month names. */
function dayColumn(day: string) {
  return Number(day.slice(8)) + 1;
}

function noon(day: string) {
  return new Date(`${day}T12:00:00Z`);
}

function eventCountLabel(count: number) {
  if (count === 0) return "no events";
  return `${count} ${count === 1 ? "event" : "events"}`;
}
