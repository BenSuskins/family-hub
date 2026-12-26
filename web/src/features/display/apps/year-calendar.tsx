"use client";

import { useMemo, type CSSProperties } from "react";
import { Typography } from "@/components/typography";
import { eventColorsByDay } from "@/features/display/model/calendar-events";
import { addDaysKey, mondayKey, type DisplayEvent } from "@/lib/display-logic";

const monthNumbers = Array.from({ length: 12 }, (_, index) => index + 1);
const maximumDots = 3;
const monthName = new Intl.DateTimeFormat("en-GB", {
  month: "long",
  timeZone: "UTC",
});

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
  onOpenWeek: (day: string) => void;
}) {
  const colorsByDay = useMemo(
    () => eventColorsByDay(events, `${year}-01-01`, `${year}-12-31`, timezone),
    [events, year, timezone],
  );
  return (
    <div
      className="year-grid"
      role="group"
      aria-label={`Family calendar, ${year}`}
    >
      {monthNumbers.map((month) => (
        <YearMonth
          key={month}
          month={`${year}-${String(month).padStart(2, "0")}`}
          today={today}
          colorsByDay={colorsByDay}
          onOpenWeek={onOpenWeek}
        />
      ))}
    </div>
  );
}

function YearMonth({
  month,
  today,
  colorsByDay,
  onOpenWeek,
}: {
  month: string;
  today: string;
  colorsByDay: Map<string, string[]>;
  onOpenWeek: (day: string) => void;
}) {
  const firstDay = `${month}-01`;
  const isCurrent = today.startsWith(month);
  const name = monthName.format(new Date(`${firstDay}T12:00:00Z`));
  const days = monthDays(month);
  const busyDays = days.filter((day) => day && colorsByDay.has(day)).length;
  return (
    <button
      className={`year-month${isCurrent ? " is-current" : ""}`}
      aria-label={`${name}, ${busyDaysLabel(busyDays)}`}
      aria-current={isCurrent ? "date" : undefined}
      onClick={() => onOpenWeek(isCurrent ? today : firstDay)}
    >
      <Typography as="strong" variant="calendarMonth">
        {name}
      </Typography>
      <span className="year-days">
        {days.map((day, index) => (
          <span
            className={`year-day${day === today ? " is-today" : ""}`}
            key={day ?? `blank-${index}`}
          >
            {day && <YearDay day={day} colors={colorsByDay.get(day) ?? []} />}
          </span>
        ))}
      </span>
    </button>
  );
}

function YearDay({ day, colors }: { day: string; colors: string[] }) {
  return (
    <>
      <Typography as="span" variant="calendarYearDay">
        {Number(day.slice(8))}
      </Typography>
      <span className="year-dots">
        {colors.slice(0, maximumDots).map((color) => (
          <i key={color} style={{ "--event-color": color } as CSSProperties} />
        ))}
      </span>
    </>
  );
}

/** A month's days, after a blank for each weekday before the 1st. */
function monthDays(month: string) {
  const days: (string | null)[] = [];
  const firstDay = `${month}-01`;
  for (let day = mondayKey(firstDay); day < firstDay; day = addDaysKey(day, 1))
    days.push(null);
  for (let day = firstDay; day.startsWith(month); day = addDaysKey(day, 1))
    days.push(day);
  return days;
}

function busyDaysLabel(count: number) {
  if (count === 0) return "no events";
  return `events on ${count} ${count === 1 ? "day" : "days"}`;
}
