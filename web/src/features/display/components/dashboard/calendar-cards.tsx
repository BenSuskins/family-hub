import type { CSSProperties, MouseEvent, ReactNode } from "react";
import { Typography } from "@/components/typography";
import {
  Card,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import {
  eventDays,
  eventTimeOnDay,
} from "@/features/display/model/calendar-events";
import { shortDate } from "@/features/display/model/display-formatters";
import type {
  DisplayDeparture,
  DisplayEvent,
  EventDetails,
} from "@/features/display/model/display-types";
import { calendarEventColor } from "@/lib/calendar-color";

type OpenEvent = (
  details: EventDetails,
  event?: MouseEvent<HTMLElement>,
) => void;

type CalendarCardProps = CardProps & {
  events: DisplayEvent[];
  today: string;
  timezone: string;
  onOpenEvent: OpenEvent;
};

export function TodayCalendarCard({
  rank,
  events,
  departures,
  today,
  timezone,
  onOpenEvent,
}: CalendarCardProps & { departures: DisplayDeparture[] }) {
  // All-day events do not use up the space for the next timed events.
  const shown = [
    ...events.filter((event) => event.AllDay),
    ...events.filter((event) => !event.AllDay).slice(0, 3),
  ];
  return (
    <Card
      rank={rank}
      className="calendar-card"
      aria-label="Today’s calendar events"
      tabIndex={0}
    >
      <CardHeading
        icon="calendar"
        title="Coming up"
        hint={eventCount(events)}
      />
      {shown.map((event) => {
        const departure = departures.find((item) => item.eventID === event.ID);
        return (
          <EventButton
            key={event.ID}
            event={event}
            className="display-event"
            meta={[departure?.subtitle, event.Location]
              .filter(Boolean)
              .join(" · ")}
            onOpenEvent={onOpenEvent}
          >
            <Typography as="span" variant="displayEventTime">
              {eventTimeOnDay(event, today, timezone)}
            </Typography>
          </EventButton>
        );
      })}
      <div className="calendar-card-footer">Shared family calendar</div>
    </Card>
  );
}

export function WeekCalendarCard({
  rank,
  events,
  today,
  timezone,
  onOpenEvent,
}: CalendarCardProps) {
  return (
    <Card
      rank={rank}
      className="calendar-card week-calendar-card"
      aria-label="Calendar for the next seven days"
      tabIndex={0}
    >
      <CardHeading
        icon="calendar"
        title="Next seven days"
        hint={eventCount(events)}
      />
      {events.map((event) => {
        // An event that has already started is listed under today.
        const { first } = eventDays(event, timezone);
        const day = first < today ? today : first;
        return (
          <EventButton
            key={event.ID}
            event={event}
            className="display-event display-week-event"
            meta={event.Location}
            onOpenEvent={onOpenEvent}
          >
            <Typography as="span" variant="displayEventDate">
              {shortDate(day)}
            </Typography>
            <Typography as="small" variant="displayEventTime">
              {eventTimeOnDay(event, day, timezone)}
            </Typography>
          </EventButton>
        );
      })}
      <div className="calendar-card-footer">Shared family calendar</div>
    </Card>
  );
}

type EventButtonProps = {
  event: DisplayEvent;
  className: string;
  meta?: string;
  onOpenEvent: OpenEvent;
  children: ReactNode;
};

function EventButton({
  event,
  className,
  meta,
  onOpenEvent,
  children,
}: EventButtonProps) {
  const color = {
    "--event-color": calendarEventColor(event.Color),
  } as CSSProperties;
  return (
    <button
      className={className}
      onClick={(click) =>
        onOpenEvent(
          {
            title: event.Title,
            startTime: event.StartTime,
            endTime: event.EndTime,
            allDay: event.AllDay,
            location: event.Location,
          },
          click,
        )
      }
    >
      <time>{children}</time>
      <span className="event-line" style={color} aria-hidden="true" />
      <span>
        <Typography as="strong" variant="displayEventTitle">
          {event.Title}
        </Typography>
        {meta && (
          <Typography as="small" variant="displayEventMeta">
            {meta}
          </Typography>
        )}
      </span>
    </button>
  );
}

function eventCount(events: DisplayEvent[]) {
  return `${events.length} ${events.length === 1 ? "event" : "events"}`;
}
