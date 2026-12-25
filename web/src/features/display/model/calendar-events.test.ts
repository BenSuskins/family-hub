import assert from "node:assert/strict";
import { test } from "node:test";
import {
  eventDays,
  eventOverlapsDays,
  eventTimeOnDay,
} from "@/features/display/model/calendar-events";

const london = "Europe/London";
const paris = "Europe/Paris";

test("all-day events keep their plain dates and an exclusive end", () => {
  const holiday = {
    StartTime: "2026-01-03T00:00:00Z",
    EndTime: "2026-01-07T00:00:00Z",
    AllDay: true,
  };
  for (const timezone of [london, paris, "America/New_York"]) {
    assert.deepEqual(eventDays(holiday, timezone), {
      first: "2026-01-03",
      last: "2026-01-06",
    });
  }
  assert.equal(
    eventOverlapsDays(holiday, "2026-01-06", "2026-01-06", london),
    true,
  );
  assert.equal(
    eventOverlapsDays(holiday, "2026-01-07", "2026-01-07", london),
    false,
  );
});

test("events without a usable end cover only their first day", () => {
  const start = "2026-12-25T00:00:00Z";
  const oneDay = { first: "2026-12-25", last: "2026-12-25" };
  for (const EndTime of [undefined, null, start]) {
    for (const AllDay of [true, false]) {
      const event = { StartTime: start, EndTime, AllDay };
      assert.deepEqual(eventDays(event, london), oneDay);
    }
  }
});

test("timed events use the household time zone across clock changes", () => {
  const cases = [
    // Ends at midnight in Paris, which is 23:00 in London.
    ["2026-12-25T21:00:00Z", "2026-12-25T23:00:00Z", paris, "25", "25"],
    ["2026-12-25T21:00:00Z", "2026-12-26T00:30:00Z", london, "25", "26"],
    ["2026-12-25T23:30:00Z", "2026-12-25T23:45:00Z", paris, "26", "26"],
    // Clocks go forward on 29 March and back on 25 October.
    ["2026-03-29T22:00:00Z", "2026-03-29T23:00:00Z", london, "29", "29"],
    ["2026-03-28T22:00:00Z", "2026-03-29T00:00:00Z", london, "28", "28"],
    ["2026-10-24T22:00:00Z", "2026-10-24T23:00:00Z", london, "24", "24"],
    ["2026-10-24T22:00:00Z", "2026-10-25T01:30:00Z", london, "24", "25"],
  ] as const;
  for (const [StartTime, EndTime, timezone, first, last] of cases) {
    const month = StartTime.slice(0, 8);
    assert.deepEqual(
      eventDays({ StartTime, EndTime }, timezone),
      { first: month + first, last: month + last },
      `${StartTime} to ${EndTime} in ${timezone}`,
    );
  }
});

test("a continuing event shows its end instead of its original start", () => {
  const event = {
    StartTime: "2026-12-24T21:00:00Z",
    EndTime: "2026-12-26T09:30:00Z",
  };
  assert.equal(eventTimeOnDay(event, "2026-12-24", london), "21:00");
  assert.equal(eventTimeOnDay(event, "2026-12-25", london), "All day");
  assert.equal(eventTimeOnDay(event, "2026-12-26", london), "Until 09:30");
});
