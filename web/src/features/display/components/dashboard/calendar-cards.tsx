import type { CSSProperties, MouseEvent, ReactNode } from "react";
import { Typography } from "@/components/typography";
import {
  Card,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import { eventDateKey } from "@/features/display/model/dashboard-view";
import {
  clockTime,
  shortDate,
} from "@/features/display/model/display-formatters";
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
  timezone: string;
  onOpenEvent: OpenEvent;
};

export function TodayCalendarCard({
  rank,
  events,
  departures,
  timezone,
  onOpenEvent,
}: CalendarCardProps & { departures: DisplayDeparture[] }) {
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
      {events.slice(0, 3).map((event) => {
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
              {eventTime(event, timezone)}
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
      {events.map((event) => (
        <EventButton
          key={event.ID}
          event={event}
          className="display-event display-week-event"
          meta={event.Location}
          onOpenEvent={onOpenEvent}
        >
          <Typography as="span" variant="displayEventDate">
            {shortDate(eventDateKey(event, timezone))}
          </Typography>
          <Typography as="small" variant="displayEventTime">
            {eventTime(event, timezone)}
          </Typography>
        </EventButton>
      ))}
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

function eventTime(event: DisplayEvent, timezone: string) {
  return event.AllDay ? "All day" : clockTime(event.StartTime, timezone);
}
