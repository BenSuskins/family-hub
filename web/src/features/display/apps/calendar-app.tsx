"use client";

import { Fragment, useState, type CSSProperties } from "react";
import { Typography } from "@/components/typography";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { eventDateKey } from "@/features/display/model/dashboard-view";
import { calendarEventColor } from "@/lib/calendar-color";
import {
  clockTime,
  hourAt,
  weekStartAt,
} from "@/features/display/model/display-formatters";
import type { DisplayChore } from "@/features/display/model/display-types";
import type { DisplayEvent } from "@/lib/display-logic";

type CalendarData = { events: DisplayEvent[]; chores: DisplayChore[] };
const dayMilliseconds = 86_400_000;
const timeSlots = [8, 10, 12, 14, 16, 18];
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
  const { data: calendar, error } = useKioskResource<CalendarData>(
    `/api/display/calendar?view=week&date=${week}`,
    token,
  );
  if (!calendar) return <ResourceStatus error={error} />;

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
      {calendar.events.length === 0 && (
        <Typography as="p" variant="body" className="calendar-empty">
          No events this week.
        </Typography>
      )}
      <div className="week-scroll">
        <div className="week-grid" aria-label={`Family calendar, ${weekLabel}`}>
          <WeekGrid
            dates={dates}
            events={calendar.events}
            timezone={timezone}
          />
        </div>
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
      {timeSlots.map((hour) => (
        <Fragment key={hour}>
          <Typography as="div" variant="calendarHour" className="week-hour">
            {String(hour).padStart(2, "0")}:00
          </Typography>
          {dates.map((date) => (
            <div className="week-cell" key={`${dateKey(date)}-${hour}`}>
              {events
                .filter((event) => isInSlot(event, date, hour, timezone))
                .map((event) => (
                  <WeekEvent key={event.ID} event={event} timezone={timezone} />
                ))}
            </div>
          ))}
        </Fragment>
      ))}
    </>
  );
}

function WeekEvent({
  event,
  timezone,
}: {
  event: DisplayEvent;
  timezone: string;
}) {
  const color = {
    "--event-color": calendarEventColor(event.Color),
  } as CSSProperties;
  return (
    <div className="week-event" style={color}>
      <Typography as="small" variant="calendarEventTime">
        {event.AllDay ? "All day" : clockTime(event.StartTime, timezone)}
      </Typography>
      <Typography as="span" variant="calendarEvent">
        {event.Title}
      </Typography>
    </div>
  );
}

function isInSlot(
  event: DisplayEvent,
  date: Date,
  slotHour: number,
  timezone: string,
) {
  if (eventDateKey(event, timezone) !== dateKey(date)) return false;
  if (event.AllDay) return slotHour === timeSlots[0];
  const eventHour = hourAt(event.StartTime, timezone);
  return eventHour >= slotHour && eventHour < slotHour + 2;
}

function dateInWeek(week: string, dayOffset: number) {
  return new Date(
    Date.parse(`${week}T12:00:00Z`) + dayOffset * dayMilliseconds,
  );
}

function dateKey(date: Date) {
  return date.toISOString().slice(0, 10);
}
