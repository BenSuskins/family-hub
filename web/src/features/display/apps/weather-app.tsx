"use client";

import { CloudRain } from "lucide-react";
import { Typography } from "@/components/typography";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";
import type { Weather } from "@/features/display/model/display-types";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { WeatherIcon } from "@/features/display/components/display-icons";
import { dayKeyAt } from "@/lib/display-logic";

export function WeatherApp({
  token,
  timezone,
  clock,
}: {
  token: string;
  timezone: string;
  clock: Date;
}) {
  const { data, error, reload } = useKioskResource<Weather>(
    "/api/display/weather",
    token,
  );
  if (!data)
    return <ResourceStatus error={error} onRetry={() => void reload()} />;
  const today = dayKeyAt(clock, timezone);
  return (
    <div className="weather-forecast">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Today · {data.location ?? "At home"}
      </Typography>
      <div className="hourly-forecast">
        {data.hours?.slice(0, 6).map((hour, index) => (
          <HourCard
            key={hour.time}
            hour={hour}
            label={index === 0 ? "Now" : hourLabel(hour.time, timezone)}
          />
        ))}
      </div>
      <Typography
        as="p"
        variant="dialogLabel"
        className="dialog-label forecast-days-label"
      >
        Next seven days
      </Typography>
      <div className="weather-days">
        {data.days?.map((day) => (
          <DayRow
            key={day.date}
            day={day}
            isToday={day.date.slice(0, 10) === today}
          />
        ))}
      </div>
      {data.advice && (
        <Typography as="p" variant="body" className="forecast-advice">
          {data.advice}
        </Typography>
      )}
      <Typography
        as="p"
        variant="dialogLabel"
        className="dialog-label forecast-legend"
      >
        High and low · Rain chance
      </Typography>
    </div>
  );
}

type HourForecast = NonNullable<Weather["hours"]>[number];
type DayForecast = NonNullable<Weather["days"]>[number];

function HourCard({ hour, label }: { hour: HourForecast; label: string }) {
  return (
    <div className="hour-card">
      <Typography as="span" variant="weatherHour">
        {label}
      </Typography>
      <WeatherIcon code={hour.code} />
      <Typography as="strong" variant="weatherTemperature">
        {Math.round(hour.temperature)}°
      </Typography>
      <Typography as="small" variant="weatherHour">
        {hour.rainProbability === 0
          ? "Dry"
          : `${Math.round(hour.rainProbability)}%`}
      </Typography>
    </div>
  );
}

function DayRow({ day, isToday }: { day: DayForecast; isToday: boolean }) {
  return (
    <div className="forecast-row">
      <Typography as="span" variant="forecastLabel">
        {isToday ? "Today" : weekdayLabel(day.date)}
      </Typography>
      <WeatherIcon code={day.code} />
      <Typography as="strong" variant="forecastTemperature">
        {Math.round(day.high)}°{" "}
        <Typography as="span" variant="forecastTemperature" className="muted">
          {Math.round(day.low)}°
        </Typography>
      </Typography>
      <Typography as="span" variant="forecastRain" className="forecast-rain">
        <CloudRain size={15} strokeWidth={1.7} aria-hidden="true" />{" "}
        {Math.round(day.rainProbability ?? 0)}%
      </Typography>
    </div>
  );
}

function hourLabel(time: string, timezone: string) {
  const hour = new Date(time).toLocaleTimeString("en-GB", {
    hour: "2-digit",
    timeZone: timezone,
  });
  return `${hour}:00`;
}

function weekdayLabel(date: string) {
  return new Date(`${date.slice(0, 10)}T12:00:00Z`).toLocaleDateString(
    "en-GB",
    { weekday: "short", day: "numeric", timeZone: "UTC" },
  );
}
