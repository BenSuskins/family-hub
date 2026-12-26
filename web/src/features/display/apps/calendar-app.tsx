"use client";

import { Fragment, useState, type CSSProperties } from "react";
import { Typography } from "@/components/typography";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";
import { ResourceStatus } from "@/features/display/components/resource-status";
import {
  eventDays,
  eventTimeOnDay,
} from "@/features/display/model/calendar-events";
import { calendarEventColor } from "@/lib/calendar-color";
import {
  hourAt,
  weekStartAt,
} from "@/features/display/model/display-formatters";
import type { DisplayChore } from "@/features/display/model/display-types";
import type { DisplayEvent } from "@/lib/display-logic";

type CalendarData = {
  events: DisplayEvent[];
  chores: DisplayChore[];
  availability?: Record<string, string>;
};
const dayMilliseconds = 86_400_000;
const timeSlots = [8, 10, 12, 14, 16, 18];
const firstHour = timeSlots[0];
const lastHour = 20;
/** Stands in for the hour of an event that fills or continues into a day. */
const allDay = -1;
const dayAndMonth = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "long",
  timeZone: "UTC",
});
const weekday = new Intl.DateTimeFormat("en-GB", {
  weekday: "short",
  timeZone: "UTC",
});

export function CalendarApp({
  token,
  timezone,
  clock,
}: {
  token: string;
  timezone: string;
  clock: Date;
}) {
  const [week, setWeek] = useState(() => weekStartAt(clock, timezone));
  const resource = useKioskResource<CalendarData>(
    `/api/display/calendar?view=week&date=${week}`,
    token,
  );

  const dates = Array.from({ length: 7 }, (_, index) =>
    dateInWeek(week, index),
  );
  const weekLabel = `${dayAndMonth.format(dates[0])} – ${dayAndMonth.format(dates[6])}`;
  const moveWeek = (offset: number) =>
    setWeek(weekStartAt(dateInWeek(week, offset * 7), "UTC"));
  const currentWeek = weekStartAt(clock, timezone);

  return (
    <div>
      <div className="calendar-toolbar">
        <button
          className="calendar-nav"
          aria-label="Previous week"
          onClick={() => moveWeek(-1)}
        >
          ‹
        </button>
        <Typography as="strong" variant="caption">
          {weekLabel}
        </Typography>
        <button
          className="calendar-nav"
          aria-label="Next week"
          onClick={() => moveWeek(1)}
        >
          ›
        </button>
        <button
          className="calendar-today"
          onClick={() => setWeek(currentWeek)}
          disabled={week === currentWeek}
        >
          <Typography as="span" variant="caption">
            Today
          </Typography>
        </button>
      </div>
      <WeekContent
        resource={resource}
        dates={dates}
        weekLabel={weekLabel}
        timezone={timezone}
      />
    </div>
  );
}

function WeekContent({
  resource: { data: calendar, error, setError, reload },
  dates,
  weekLabel,
  timezone,
}: {
  resource: ReturnType<typeof useKioskResource<CalendarData>>;
  dates: Date[];
  weekLabel: string;
  timezone: string;
}) {
  const eventsUnavailable = calendar?.availability?.events === "unavailable";
  const problem =
    error ||
    (eventsUnavailable ? "The family calendar is unavailable right now." : "");
  const retry = () => {
    setError("");
    void reload();
  };
  // The grid stays while a week loads, so the week buttons keep their place.
  return (
    <>
      {(!calendar || problem) && (
        <div className="calendar-notice">
          <ResourceStatus error={problem} />
          {problem && (
            <button className="calendar-today" onClick={retry}>
              <Typography as="span" variant="caption">
                Try again
              </Typography>
            </button>
          )}
        </div>
      )}
      {calendar?.events.length === 0 && !problem && (
        <Typography as="p" variant="body" className="calendar-empty">
          No events this week.
        </Typography>
      )}
      <WeekCalendar
        dates={dates}
        events={calendar?.events ?? []}
        weekLabel={weekLabel}
        timezone={timezone}
      />
    </>
  );
}

function WeekCalendar({
  weekLabel,
  ...grid
}: WeekGridProps & { weekLabel: string }) {
  return (
    <div className="week-scroll">
      <div className="week-grid" aria-label={`Family calendar, ${weekLabel}`}>
        <WeekGrid {...grid} />
      </div>
    </div>
  );
}

type WeekGridProps = {
  dates: Date[];
  events: DisplayEvent[];
  timezone: string;
};

function WeekGrid({ dates, events, timezone }: WeekGridProps) {
  const days = dates.map(dateKey);
  const rows = weekRows(days, events, timezone);
  return (
    <>
      <div className="week-corner" />
      {dates.map((date) => (
        <div className="week-day" key={dateKey(date)}>
          <Typography as="strong" variant="calendarWeekday">
            {weekday.format(date)}
          </Typography>
          <Typography as="span" variant="calendarDate">
            {date.getUTCDate()}
          </Typography>
        </div>
      ))}
      {rows.map(({ label, isLane, eventsByDay }) => (
        <Fragment key={label}>
          <Typography as="div" variant="calendarHour" className="week-hour">
            {label}
          </Typography>
          {days.map((day, index) => (
            <div className={`week-cell${isLane ? " is-lane" : ""}`} key={day}>
              {eventsByDay[index].map((event) => (
                <WeekEvent
                  key={event.ID}
                  event={event}
                  time={eventTimeOnDay(event, day, timezone)}
                />
              ))}
            </div>
          ))}
        </Fragment>
      ))}
    </>
  );
}

function WeekEvent({ event, time }: { event: DisplayEvent; time: string }) {
  const color = {
    "--event-color": calendarEventColor(event.Color),
  } as CSSProperties;
  return (
    <div className="week-event" style={color}>
      <Typography as="small" variant="calendarEventTime">
        {time}
      </Typography>
      <Typography as="span" variant="calendarEvent">
        {event.Title}
      </Typography>
    </div>
  );
}

/**
 * The daytime slots, plus lanes for all-day, early and late events. A lane only
 * appears in a week that needs it, so quiet weeks stay compact.
 */
function weekRows(days: string[], events: DisplayEvent[], timezone: string) {
  const sorted = [...events].sort(
    (first, second) =>
      Date.parse(first.StartTime) - Date.parse(second.StartTime),
  );
  const row = (
    label: string,
    isLane: boolean,
    belongs: (hour: number) => boolean,
  ) => ({
    label,
    isLane,
    eventsByDay: days.map((day) =>
      sorted.filter((event) => {
        const hour = startHourOnDay(event, day, timezone);
        return hour !== null && belongs(hour);
      }),
    ),
  });
  return [
    row("All day", true, (hour) => hour === allDay),
    row("Early", true, (hour) => hour >= 0 && hour < firstHour),
    ...timeSlots.map((slot) =>
      row(
        `${String(slot).padStart(2, "0")}:00`,
        false,
        (hour) => hour >= slot && hour < slot + 2,
      ),
    ),
    row("Late", true, (hour) => hour >= lastHour),
  ].filter(
    ({ isLane, eventsByDay }) =>
      !isLane || eventsByDay.some((dayEvents) => dayEvents.length > 0),
  );
}

/** The local hour an event starts on a day, or null when it misses that day. */
function startHourOnDay(event: DisplayEvent, day: string, timezone: string) {
  const { first, last } = eventDays(event, timezone);
  if (day < first || day > last) return null;
  if (event.AllDay || day > first) return allDay;
  return hourAt(event.StartTime, timezone);
}

function dateInWeek(week: string, dayOffset: number) {
  return new Date(
    Date.parse(`${week}T12:00:00Z`) + dayOffset * dayMilliseconds,
  );
}

function dateKey(date: Date) {
  return date.toISOString().slice(0, 10);
}
