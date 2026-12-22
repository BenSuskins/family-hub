import type { MouseEvent } from "react";
import { Typography } from "@/components/typography";
import { WeatherIcon } from "@/features/display/components/display-icons";
import type { CurrentWeather } from "@/features/display/model/dashboard-view";
import { clockTime } from "@/features/display/model/display-formatters";
import { displayGreeting, weatherLabel } from "@/lib/display-logic";

type OpenWeather = (event: MouseEvent<HTMLElement>) => void;

type DashboardHeaderProps = {
  clock: Date;
  timezone: string;
  localHour: number;
  weather: CurrentWeather | null;
  onOpenWeather: OpenWeather;
};

export function DashboardHeader({
  clock,
  timezone,
  localHour,
  weather,
  onOpenWeather,
}: DashboardHeaderProps) {
  return (
    <header className="display-header">
      <div className="display-brand">
        <div>
          <Typography as="p" variant="date">
            {clock.toLocaleDateString("en-GB", {
              weekday: "long",
              day: "numeric",
              month: "long",
              timeZone: timezone,
            })}
          </Typography>
          <Typography as="h1" variant="greeting">
            {displayGreeting(localHour)}
          </Typography>
        </div>
      </div>
      <div className="display-header-right">
        {weather && <WeatherSummary weather={weather} onOpen={onOpenWeather} />}
        <Typography as="time" variant="clock">
          {clockTime(clock, timezone)}
        </Typography>
      </div>
    </header>
  );
}

function WeatherSummary({
  weather: { current, high, low },
  onOpen,
}: {
  weather: CurrentWeather;
  onOpen: OpenWeather;
}) {
  return (
    <button
      className="weather-summary"
      onClick={onOpen}
      aria-label="Open weather forecast"
    >
      <WeatherIcon code={current.code} size={41} />
      <span>
        <Typography as="strong" variant="cardTitle">
          {Math.round(current.temperature)}°
        </Typography>
        <Typography as="small" variant="cardHint">
          {current.summary ?? weatherLabel(current.code)} · H{" "}
          {Math.round(high ?? current.temperature)}° L{" "}
          {Math.round(low ?? current.temperature)}°
        </Typography>
      </span>
    </button>
  );
}
