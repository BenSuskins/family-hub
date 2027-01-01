"use client";

import {
  Fragment,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type MouseEvent,
} from "react";
import styles from "./calendar-app.module.css";
import { FamilyEventDetails } from "@/features/display/components/family-event-details";
import { Typography } from "@/components/typography";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";
import { YearCalendar } from "@/features/display/apps/year-calendar";
import { ResourceStatus } from "@/features/display/components/resource-status";
import {
  eventDays,
  eventTimeOnDay,
} from "@/features/display/model/calendar-events";
import { calendarEventColor } from "@/lib/calendar-color";
import { hourAt } from "@/features/display/model/display-formatters";
import type { DisplayChore } from "@/features/display/model/display-types";
import {
  addDaysKey,
  dayKeyAt,
  mondayKey,
  type DisplayEvent,
} from "@/lib/display-logic";

type CalendarData = {
  events: DisplayEvent[];
  chores: DisplayChore[];
  availability?: Record<string, string>;
};
const noEvents: DisplayEvent[] = [];
const calendarViews = [
  { name: "week", title: "Week" },
  { name: "year", title: "Year" },
] as const;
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
const dayMonthYear = new Intl.DateTimeFormat("en-GB", {
  day: "numeric",
  month: "long",
  year: "numeric",
  timeZone: "UTC",
});
const weekday = new Intl.DateTimeFormat("en-GB", {
  weekday: "short",
  timeZone: "UTC",
});

/** Any day inside the period on screen, so both views stay on the same dates. */
type CalendarPeriod = { view: "week" | "year"; day: string };

export function CalendarApp({
  token,
  timezone,
  clock,
}: {
  token: string;
  timezone: string;
  clock: Date;
}) {
  const today = dayKeyAt(clock, timezone);
  const [{ view, day }, setPeriod] = useState<CalendarPeriod>({
    view: "week",
    day: today,
  });
  const week = mondayKey(day);
  const year = Number(day.slice(0, 4));
  const resource = useKioskResource<CalendarData>(
    view === "week"
      ? `/api/display/calendar?view=week&date=${week}`
      : `/api/display/calendar?view=year&year=${year}`,
    token,
  );
  const events = resource.data?.events ?? noEvents;
  const dates = Array.from({ length: 7 }, (_, index) =>
    dateInWeek(week, index),
  );
  const weekLabel = formatWeekLabel(dates[0], dates[6], today);

  return (
    <div>
      <CalendarToolbar
        period={{ view, day }}
        label={view === "week" ? weekLabel : String(year)}
        today={today}
        onChange={setPeriod}
      />
      <CalendarStatus resource={resource} view={view} />
      {view === "week" ? (
        <WeekCalendar
          key={week}
          dates={dates}
          events={events}
          weekLabel={weekLabel}
          today={today}
          timezone={timezone}
        />
      ) : (
        <YearCalendar
          year={year}
          today={today}
          events={events}
          timezone={timezone}
          onOpenWeek={(openDay) => setPeriod({ view: "week", day: openDay })}
        />
      )}
    </div>
  );
}

function CalendarToolbar({
  period: { view, day },
  label,
  today,
  onChange,
}: {
  period: CalendarPeriod;
  label: string;
  today: string;
  onChange: (period: CalendarPeriod) => void;
}) {
  const move = (offset: number) =>
    onChange({
      view,
      day:
        view === "week"
          ? addDaysKey(day, offset * 7)
          : `${Number(day.slice(0, 4)) + offset}-01-01`,
    });
  const showsToday =
    view === "week"
      ? mondayKey(day) === mondayKey(today)
      : day.slice(0, 4) === today.slice(0, 4);
  return (
    <div className="calendar-toolbar">
      <button
        className="calendar-nav"
        aria-label={`Previous ${view}`}
        onClick={() => move(-1)}
      >
        ‹
      </button>
      <Typography as="strong" variant="caption">
        {label}
      </Typography>
      <button
        className="calendar-nav"
        aria-label={`Next ${view}`}
        onClick={() => move(1)}
      >
        ›
      </button>
      <button
        className="calendar-today"
        onClick={() => onChange({ view, day: today })}
        disabled={showsToday}
      >
        <Typography as="span" variant="caption">
          Today
        </Typography>
      </button>
      <div className="calendar-views" role="group" aria-label="Calendar view">
        {calendarViews.map(({ name, title }) => (
          <button
            key={name}
            aria-pressed={view === name}
            onClick={() => onChange({ view: name, day })}
          >
            <Typography as="span" variant="caption">
              {title}
            </Typography>
          </button>
        ))}
      </div>
    </div>
  );
}

/** Sits above the calendar, which stays while loading so buttons keep their place. */
function CalendarStatus({
  resource: { data: calendar, error, setError, reload },
  view,
}: {
  resource: ReturnType<typeof useKioskResource<CalendarData>>;
  view: CalendarPeriod["view"];
}) {
  const eventsUnavailable = calendar?.availability?.events === "unavailable";
  const problem =
    error ||
    (eventsUnavailable ? "The family calendar is unavailable right now." : "");
  const retry = () => {
    setError("");
    void reload();
  };
  if (!calendar || problem)
    return (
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
    );
  if (calendar.events.length > 0) return null;
  return (
    <Typography as="p" variant="body" className="calendar-empty">
      No events this {view}.
    </Typography>
  );
}

type WeekCalendarProps = Omit<WeekGridProps, "onOpenEvent"> & {
  weekLabel: string;
};

function WeekCalendar({ weekLabel, ...grid }: WeekCalendarProps) {
  const [selected, setSelected] = useState<DisplayEvent | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const backRef = useRef<HTMLButtonElement>(null);
  const returnTarget = useRef<{
    button: HTMLButtonElement;
    scrollLeft: number;
    dialog: HTMLElement | null;
    scrollTop: number;
  } | null>(null);

  useLayoutEffect(() => {
    if (selected) {
      backRef.current?.focus();
      return;
    }
    const target = returnTarget.current;
    if (!target) return;
    target.button.focus({ preventScroll: true });
    if (scrollRef.current) scrollRef.current.scrollLeft = target.scrollLeft;
    if (target.dialog) target.dialog.scrollTop = target.scrollTop;
    returnTarget.current = null;
  }, [selected]);

  function openEvent(event: DisplayEvent, button: HTMLButtonElement) {
    const dialog = button.closest<HTMLElement>(".display-dialog-content");
    returnTarget.current = {
      button,
      scrollLeft: scrollRef.current?.scrollLeft ?? 0,
      dialog,
      scrollTop: dialog?.scrollTop ?? 0,
    };
    setSelected(event);
  }

  return (
    <>
      <div hidden={selected !== null}>
        {grid.events.length > 0 && (
          <Typography as="p" variant="caption" className={styles.hint}>
            Select an event to see its details.
          </Typography>
        )}
        <div ref={scrollRef} className="week-scroll">
          <div
            className="week-grid"
            aria-label={`Family calendar, ${weekLabel}`}
          >
            <WeekGrid {...grid} onOpenEvent={openEvent} />
          </div>
        </div>
      </div>
      {selected && (
        <div>
          <button
            ref={backRef}
            className="text-action"
            onClick={() => setSelected(null)}
          >
            Back to week
          </button>
          <FamilyEventDetails
            event={{
              title: selected.Title,
              startTime: selected.StartTime,
              endTime: selected.EndTime,
              allDay: selected.AllDay,
              location: selected.Location,
            }}
            timezone={grid.timezone}
          />
        </div>
      )}
    </>
  );
}

type WeekGridProps = {
  dates: Date[];
  events: DisplayEvent[];
  timezone: string;
  today: string;
  onOpenEvent: (event: DisplayEvent, button: HTMLButtonElement) => void;
};

function WeekGrid({
  dates,
  events,
  timezone,
  today,
  onOpenEvent,
}: WeekGridProps) {
  const days = dates.map(dateKey);
  const rows = weekRows(days, events, timezone);
  return (
    <>
      <div className="week-corner" />
      {dates.map((date) => (
        <div
          className={`week-day${dateKey(date) === today ? " is-today" : ""}`}
          key={dateKey(date)}
          aria-current={dateKey(date) === today ? "date" : undefined}
        >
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
                  day={day}
                  onOpen={onOpenEvent}
                />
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
  time,
  day,
  onOpen,
}: {
  event: DisplayEvent;
  time: string;
  day: string;
  onOpen: WeekGridProps["onOpenEvent"];
}) {
  const color = {
    "--event-color": calendarEventColor(event.Color),
  } as CSSProperties;
  return (
    <button
      className={`week-event ${styles.eventButton}`}
      style={color}
      aria-label={`${event.Title}, ${dayAndMonth.format(new Date(`${day}T12:00:00Z`))}, ${time}`}
      onClick={(click: MouseEvent<HTMLButtonElement>) =>
        onOpen(event, click.currentTarget)
      }
    >
      <Typography as="small" variant="calendarEventTime">
        {time}
      </Typography>
      <Typography as="span" variant="calendarEvent">
        {event.Title}
      </Typography>
    </button>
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

function formatWeekLabel(first: Date, last: Date, today: string) {
  if (first.getUTCFullYear() !== last.getUTCFullYear())
    return `${dayMonthYear.format(first)} – ${dayMonthYear.format(last)}`;
  const end =
    first.getUTCFullYear() === Number(today.slice(0, 4))
      ? dayAndMonth.format(last)
      : dayMonthYear.format(last);
  return `${dayAndMonth.format(first)} – ${end}`;
}
