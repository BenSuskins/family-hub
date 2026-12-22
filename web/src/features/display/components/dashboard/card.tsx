import type { HTMLAttributes, MouseEvent, ReactNode } from "react";
import { Typography } from "@/components/typography";
import { SectionIcon } from "@/features/display/components/display-icons";

export type CardProps = { rank: number };

type CardSectionProps = HTMLAttributes<HTMLElement> & CardProps;

/** A dashboard card. Its rank decides both its order and its size. */
export function Card({
  rank,
  className,
  children,
  ...section
}: CardSectionProps) {
  return (
    <section
      {...section}
      style={{ order: rank }}
      className={`display-card ${className} ${rankClass(rank)}`}
    >
      {children}
    </section>
  );
}

function rankClass(rank: number) {
  if (rank === 0) return "primary-first";
  if (rank === 1) return "primary-second";
  return "secondary-card";
}

type CardHeadingProps = {
  icon: string;
  title: ReactNode;
  hint?: ReactNode;
  hintClassName?: string;
};

export function CardHeading({
  icon,
  title,
  hint,
  hintClassName,
}: CardHeadingProps) {
  return (
    <div className="display-card-heading">
      <span>
        <SectionIcon name={icon} />
        <Typography as="span" variant="cardTitle">
          {title}
        </Typography>
      </span>
      {hint && (
        <Typography as="small" variant="cardHint" className={hintClassName}>
          {hint}
        </Typography>
      )}
    </div>
  );
}

export function CardAction({
  label,
  onClick,
}: {
  label: string;
  onClick: (event: MouseEvent<HTMLElement>) => void;
}) {
  return (
    <button className="display-card-cta" onClick={onClick}>
      <Typography as="span" variant="caption">
        {label}
      </Typography>{" "}
      <span aria-hidden="true">→</span>
    </button>
  );
}
