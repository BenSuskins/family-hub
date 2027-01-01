import { Typography } from "@/components/typography";

/** Stands in for an app until its data has loaded. */
export function ResourceStatus({
  error,
  onRetry,
}: {
  error: string;
  onRetry?: () => void;
}) {
  return (
    <div className="resource-status">
      <Typography as="p" variant="body" role={error ? "alert" : "status"}>
        {error || "Loading…"}
      </Typography>
      {error && onRetry && (
        <button type="button" className="calendar-today" onClick={onRetry}>
          Try again
        </button>
      )}
    </div>
  );
}
