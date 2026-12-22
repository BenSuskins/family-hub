import { Trash2 } from "lucide-react";
import { Typography } from "@/components/typography";
import {
  Card,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import {
  stationName,
  stationShortName,
  trainStatusLabel,
} from "@/features/display/model/display-formatters";
import type {
  BinCollection,
  CommuteBoard,
} from "@/features/display/model/display-types";

type BinsCardProps = CardProps & {
  collections: BinCollection[];
  dateKey: string;
  timezone: string;
};

export function BinsCard({
  rank,
  collections,
  dateKey,
  timezone,
}: BinsCardProps) {
  return (
    <Card
      rank={rank}
      className="bins-card"
      aria-label="Bin collections"
      tabIndex={0}
    >
      <CardHeading
        icon="bins"
        title={
          collections[0]?.date === dateKey
            ? "Bins collected today"
            : "Bins out tonight"
        }
      />
      {collections.map((bin) => (
        <div className="bin-content" key={`${bin.date}-${bin.type}`}>
          <Trash2 size={45} strokeWidth={1.7} aria-hidden="true" />
          <div>
            <Typography as="strong" variant="cardTitle">
              {bin.name || bin.type}
            </Typography>
            <Typography as="p" variant="body">
              Collection {bin.date === dateKey ? "today" : "tomorrow"}
              <br />
              {new Date(`${bin.date}T12:00:00`).toLocaleDateString("en-GB", {
                weekday: "long",
                day: "numeric",
                month: "long",
                timeZone: timezone,
              })}
            </Typography>
          </div>
        </div>
      ))}
      <Typography as="div" variant="cardHint" className="bin-card-footer">
        Leave them out before bedtime
      </Typography>
    </Card>
  );
}

type TrainsCardProps = CardProps & { board: CommuteBoard; isLive: boolean };

export function TrainsCard({ rank, board, isLive }: TrainsCardProps) {
  return (
    <Card
      rank={rank}
      className="trains-card"
      aria-label="Next trains"
      tabIndex={0}
    >
      <CardHeading icon="trains" title="Next trains" />
      <Typography as="small" variant="cardHint" className="route-caption">
        {stationName(board.origin.code)} → {stationName(board.destination.code)}
      </Typography>
      {board.trains.slice(0, 3).map((train) => (
        <div
          className="train-row"
          key={`${board.origin.code}-${train.serviceId}`}
        >
          <Typography as="time" variant="caption">
            {train.expectedDeparture || train.scheduledDeparture || "—"}
          </Typography>
          <Typography as="strong" variant="caption">
            {stationShortName(board.destination.code)}
          </Typography>
          <Typography as="small" variant="cardHint">
            {trainStatusLabel(train)}
          </Typography>
        </div>
      ))}
      <Typography as="div" variant="cardHint" className="train-card-footer">
        {isLive ? "Updated just now" : "Saved train times"}
      </Typography>
    </Card>
  );
}
