"use client";

import { CloudRain } from "lucide-react";
import { Typography } from "@/components/typography";
import { useKioskResource } from "@/features/display/hooks/use-kiosk-resource";
import type { Weather } from "@/features/display/model/display-types";
import { ResourceStatus } from "@/features/display/components/resource-status";
import { WeatherIcon } from "@/features/display/components/display-icons";
import { dayKeyAt } from "@/lib/display-logic";
import {
  forecastDayKey,
  rainChance,
  upcomingForecastHours,
} from "@/features/display/model/weather-forecast";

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
  if (data.status === "setup_required")
    return (
      <Typography as="p" variant="body" role="status">
        Set your home location in Family Hub on your phone to see the forecast.
      </Typography>
    );
  if (data.status !== "ok" && data.status !== "available")
    return (
      <ResourceStatus
        error="The weather forecast is unavailable right now."
        onRetry={() => void reload()}
      />
    );
  const today = dayKeyAt(clock, timezone);
  const hours = upcomingForecastHours(data.hours ?? [], clock);
  const advice =
    typeof data.advice === "string" ? [data.advice] : (data.advice ?? []);
  return (
    <div className="weather-forecast">
      <Typography as="p" variant="dialogLabel" className="dialog-label">
        Today · {data.location ?? "At home"}
      </Typography>
      <div className="hourly-forecast">
        {hours.map(({ hour, isCurrent }) => (
          <HourCard
            key={hour.time}
            hour={hour}
            label={isCurrent ? "Now" : hourLabel(hour.time, timezone)}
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
        {data.days?.map((day) => {
          const date = forecastDayKey(day.date, timezone);
          return date ? (
            <DayRow key={date} day={day} date={date} isToday={date === today} />
          ) : null;
        })}
      </div>
      {advice.length > 0 && (
        <ul className="forecast-advice" aria-label="Weather advice">
          {advice.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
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

function DayRow({
  day,
  date,
  isToday,
}: {
  day: DayForecast;
  date: string;
  isToday: boolean;
}) {
  return (
    <div className="forecast-row">
      <Typography as="span" variant="forecastLabel">
        {isToday ? "Today" : weekdayLabel(date)}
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
        {rainChance(day.rainProbability)}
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
