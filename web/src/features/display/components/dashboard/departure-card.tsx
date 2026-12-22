import type { MouseEvent } from "react";
import { Typography } from "@/components/typography";
import {
  Card,
  CardAction,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import {
  clockTime,
  departureCountdown,
} from "@/features/display/model/display-formatters";
import type {
  DisplayDeparture,
  DisplayEvent,
  EventDetails,
} from "@/features/display/model/display-types";

type DepartureCardProps = CardProps & {
  departure: DisplayDeparture;
  minutesUntilLeaving: number;
  event?: DisplayEvent;
  timezone: string;
  onOpenEvent: (details: EventDetails, event?: MouseEvent<HTMLElement>) => void;
};

export function DepartureCard({
  rank,
  departure,
  minutesUntilLeaving,
  event,
  timezone,
  onOpenEvent,
}: DepartureCardProps) {
  const details = [
    departure.subtitle,
    departure.destination,
    departure.drivingSeconds
      ? `${Math.round(departure.drivingSeconds / 60)} min drive`
      : "",
  ];
  return (
    <Card rank={rank} className="departure-card" aria-label="Time to head out">
      <CardHeading
        icon="departures"
        title="Time to head out"
        hint={departureCountdown(minutesUntilLeaving)}
        hintClassName="leave-pill"
      />
      <Typography as="div" variant="departureTime" className="departure-time">
        {clockTime(departure.leaveAt, timezone)}
      </Typography>
      <Typography as="h2" variant="departureTitle">
        {departure.title}
      </Typography>
      <Typography as="p" variant="subtitle">
        {details.filter(Boolean).join(" · ")}
      </Typography>
      <div className="departure-footer">
        <Typography as="small" variant="caption">
          Starts at {clockTime(departure.startTime, timezone)}
        </Typography>
        <CardAction
          label="Event details"
          onClick={(click) =>
            onOpenEvent(
              {
                title: departure.title,
                startTime: departure.startTime,
                endTime: event?.EndTime,
                location: event?.Location ?? departure.destination,
                leaveAt: departure.leaveAt,
                drivingSeconds: departure.drivingSeconds,
              },
              click,
            )
          }
        />
      </div>
    </Card>
  );
}
