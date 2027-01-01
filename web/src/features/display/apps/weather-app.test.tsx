import assert from "node:assert/strict";
import { test } from "node:test";
import { render, screen } from "@/test/browser";
import { WeatherApp } from "@/features/display/apps/weather-app";

const clock = new Date("2027-07-01T00:30:00Z");

function serveWeather(data: unknown) {
  globalThis.fetch = async () => Response.json(data);
  render(<WeatherApp token="test" timezone="Europe/London" clock={clock} />);
}

test("uses local dates, distinguishes unknown rain and separates advice", async () => {
  serveWeather({
    status: "ok",
    hours: [
      {
        time: "2027-06-30T23:00:00Z",
        temperature: 12,
        code: 0,
        rainProbability: 0,
      },
      {
        time: "2027-07-01T00:00:00Z",
        temperature: 14,
        code: 1,
        rainProbability: 10,
      },
      {
        time: "2027-07-01T01:00:00Z",
        temperature: 15,
        code: 1,
        rainProbability: 0,
      },
    ],
    days: [
      { date: "2027-06-30T23:00:00Z", high: 20, low: 12, code: 1 },
      {
        date: "2027-07-01T23:00:00Z",
        high: 21,
        low: 13,
        code: 0,
        rainProbability: 0,
      },
    ],
    advice: ["Take a raincoat.", "Take a warm layer."],
  });
  assert.ok(await screen.findByText("Today", { exact: true }));
  assert.ok(screen.getByText("Fri 2"));
  assert.ok(screen.getByText("Not available"));
  assert.ok(screen.getByText("0%"));
  assert.ok(screen.getByText("Now"));
  assert.ok(screen.getByText("02:00"));
  assert.equal(screen.queryByText("00:00"), null);
  const advice = screen.getByRole("list", { name: "Weather advice" });
  assert.equal(advice.children.length, 2);
  assert.ok(screen.getByText("Take a raincoat."));
  assert.ok(screen.getByText("Take a warm layer."));
});

test("a future forecast is not labelled now when the current hour is missing", async () => {
  serveWeather({
    status: "available",
    hours: [
      {
        time: "2027-07-01T01:00:00Z",
        temperature: 15,
        code: 1,
        rainProbability: 0,
      },
    ],
    advice: "Take water.",
  });
  assert.ok(await screen.findByText("02:00"));
  assert.equal(screen.queryByText("Now"), null);
  assert.ok(screen.getByText("Take water."));
});

test("unconfigured weather explains how to set it up", async () => {
  serveWeather({ status: "setup_required" });
  assert.ok(await screen.findByRole("status"));
  assert.ok(screen.getByText(/Set your home location/));
  assert.equal(screen.queryByText("Next seven days"), null);
});
