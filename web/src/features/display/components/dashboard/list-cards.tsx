import type { MouseEvent } from "react";
import { Typography } from "@/components/typography";
import {
  Card,
  CardAction,
  CardHeading,
  type CardProps,
} from "@/features/display/components/dashboard/card";
import type { LowInventoryItem } from "@/features/display/model/dashboard-view";
import type {
  DisplayChore,
  DisplayPerson,
  DisplayShoppingItem,
} from "@/features/display/model/display-types";

type ShoppingCardProps = CardProps & {
  items: DisplayShoppingItem[];
  pendingId: string;
  onToggle: (item: DisplayShoppingItem) => void;
  onOpen: () => void;
};

export function ShoppingCard({
  rank,
  items,
  pendingId,
  onToggle,
  onOpen,
}: ShoppingCardProps) {
  return (
    <Card rank={rank} className="shopping-card" aria-label="Shopping list">
      <CardHeading
        icon="shopping"
        title="Shopping list"
        hint={`${items.length} to pick up`}
      />
      {items.map((item) => (
        <button
          className="display-shopping-row"
          key={item.id}
          disabled={pendingId === item.id}
          aria-label={`Mark purchased: ${item.name}`}
          onClick={() => onToggle(item)}
        >
          <span className="check-ring" aria-hidden="true" />
          <Typography as="span" variant="caption">
            {item.name}
          </Typography>
          {pendingId === item.id && (
            <Typography as="small" variant="cardHint">
              Saving…
            </Typography>
          )}
        </button>
      ))}
      <div className="meal-card-footer">
        <CardAction label="Open shopping" onClick={onOpen} />
      </div>
    </Card>
  );
}

type InventoryCardProps = CardProps & {
  items: LowInventoryItem[];
  onOpen: () => void;
};

export function InventoryCard({ rank, items, onOpen }: InventoryCardProps) {
  return (
    <Card rank={rank} className="inventory-card" aria-label="Low inventory">
      <CardHeading
        icon="inventory"
        title="Getting low"
        hint={`${items.length} ${items.length === 1 ? "item" : "items"}`}
      />
      {items.map((item) => (
        <button
          className="display-inventory-row"
          key={item.ID}
          onClick={onOpen}
          aria-label={`Review low stock for ${item.Name}`}
        >
          <span>
            <Typography as="strong" variant="caption">
              {item.Name}
            </Typography>
            <Typography as="small" variant="cardHint">
              {item.areaName}
            </Typography>
          </span>
          <Typography as="small" variant="cardHint">
            {item.TrackingMode === "level"
              ? `${item.Level}%`
              : `${item.Quantity} ${item.Unit}`}
          </Typography>
        </button>
      ))}
    </Card>
  );
}

type ChoresCardProps = CardProps & {
  chores: DisplayChore[];
  people: DisplayPerson[];
  pendingId: string;
  onComplete: (chore: DisplayChore) => void;
  onSelect: (chore: DisplayChore, event: MouseEvent<HTMLElement>) => void;
};

export function ChoresCard({
  rank,
  chores,
  people,
  pendingId,
  onComplete,
  onSelect,
}: ChoresCardProps) {
  return (
    <Card
      rank={rank}
      className="chores-card"
      aria-label="Household chores"
      tabIndex={0}
    >
      <CardHeading
        icon="chores"
        title="A few things to do"
        hint={`${chores.length} left`}
      />
      {chores.map((chore) => (
        <ChoreButton
          key={chore.ID}
          chore={chore}
          assignee={people.find((item) => item.id === chore.AssignedToUserID)}
          pending={pendingId === chore.ID}
          onClick={(event) => {
            if (chore.AssignedToUserID) onComplete(chore);
            else onSelect(chore, event);
          }}
        />
      ))}
    </Card>
  );
}

type ChoreButtonProps = {
  chore: DisplayChore;
  assignee?: DisplayPerson;
  pending: boolean;
  onClick: (event: MouseEvent<HTMLElement>) => void;
};

function ChoreButton({ chore, assignee, pending, onClick }: ChoreButtonProps) {
  return (
    <button className="display-chore" disabled={pending} onClick={onClick}>
      <span className="chore-ring" aria-hidden="true" />
      <span>
        <Typography as="strong" variant="caption">
          {chore.Name}
        </Typography>
        <Typography as="small" variant="cardHint">
          {pending ? "Saving…" : (assignee?.name ?? "Anyone")}
        </Typography>
      </span>
      {assignee?.name && (
        <span className="chore-avatar" aria-hidden="true">
          {assignee.name[0]}
        </span>
      )}
    </button>
  );
}
