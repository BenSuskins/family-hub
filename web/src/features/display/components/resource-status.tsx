import { Typography } from "@/components/typography";

/** Stands in for an app until its data has loaded. */
export function ResourceStatus({ error }: { error: string }) {
  return (
    <Typography as="p" variant="body" role={error ? "alert" : "status"}>
      {error || "Loading…"}
    </Typography>
  );
}
