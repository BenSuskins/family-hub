import { Typography } from "@/components/typography";
import type { EventDetails } from "@/features/display/model/display-types";
import { eventDays } from "@/features/display/model/calendar-events";
import { clockTime } from "@/features/display/model/display-formatters";
import { dayKeyAt } from "@/lib/display-logic";

const longDate = new Intl.DateTimeFormat("en-GB", {
  weekday: "long",
  day: "numeric",
  month: "long",
  timeZone: "UTC",
});

function eventDateLabel(event: EventDetails, timezone: string) {
  const { first, last } = eventDays(
    {
      StartTime: event.startTime,
      EndTime: event.endTime,
      AllDay: event.allDay,
    },
    timezone,
  );
  const label = (day: string) => longDate.format(new Date(`${day}T12:00:00Z`));
  const finalDate =
    !event.allDay &&
    event.endTime &&
    Date.parse(event.endTime) > Date.parse(event.startTime)
      ? dayKeyAt(new Date(event.endTime), timezone)
      : last;
  return first === finalDate
    ? label(first)
    : `${label(first)} – ${label(finalDate)}`;
}

function eventTimeLabel(event: EventDetails, timezone: string) {
  if (event.allDay) return "All day";
  const start = clockTime(event.startTime, timezone);
  return event.endTime
    ? `${start}–${clockTime(event.endTime, timezone)}`
    : start;
}

export function FamilyEventDetails({
  event,
  timezone,
}: {
  event: EventDetails;
  timezone: string;
}) {
  const leaveAt = event.leaveAt ? new Date(event.leaveAt) : null;

  return (
    <div className="event-detail">
      <Typography as="p" variant="dialogLabel">
        {eventDateLabel(event, timezone)}
      </Typography>
      <Typography as="h3" variant="detailTitle">
        {event.title}
      </Typography>
      <Typography as="p" variant="detailBody">
        {eventTimeLabel(event, timezone)}
      </Typography>
      {event.location && (
        <Typography as="p" variant="detailBody">
          {event.location}
        </Typography>
      )}
      {leaveAt && (
        <Typography as="p" variant="detailBody" className="event-travel">
          Leave at{" "}
          {leaveAt.toLocaleTimeString("en-GB", {
            hour: "2-digit",
            minute: "2-digit",
            timeZone: timezone,
          })}
          {event.drivingSeconds
            ? ` · ${Math.round(event.drivingSeconds / 60)} min drive`
            : ""}
        </Typography>
      )}
    </div>
  );
}
