"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type MutableRefObject,
} from "react";
import {
  displayTokenKey,
  localMocksEnabled,
  readStorage,
  writeStorage,
} from "@/features/display/api/display-api";

type DisplaySession = {
  mockReady: boolean;
  token: string;
  setToken: (token: string) => void;
  clock: Date | null;
  clockRef: MutableRefObject<Date | null>;
  accept: (token: string) => void;
};

const mockClockPath = "/api/local-mocks/clock";

async function readMockClock() {
  const response = await fetch(mockClockPath);
  if (!response.ok) return null;
  return new Date(((await response.json()) as { now: string }).now);
}

async function startMocks() {
  const { startLocalMocks } = await import("@/mocks/browser");
  await startLocalMocks();
  try {
    return await readMockClock();
  } catch {
    // The system clock stands in when the mock clock is unavailable.
    return null;
  }
}

function followSystemClock(onTick: (clock: Date) => void) {
  return window.setInterval(() => onTick(new Date()), 30_000);
}

function followMockClock(initial: Date, onTick: (clock: Date) => void) {
  let lastClock = initial;
  let lastReadAt = Date.now();
  async function tick() {
    const clock = await readMockClock();
    if (!clock) return;
    const expected = lastClock.getTime() + (Date.now() - lastReadAt);
    const jumped = Math.abs(clock.getTime() - expected) > 30_000;
    lastClock = clock;
    lastReadAt = Date.now();
    onTick(clock);
    if (jumped)
      window.dispatchEvent(new Event("family-hub:mock-clock-changed"));
  }
  return window.setInterval(() => void tick().catch(() => undefined), 5_000);
}

export function useDisplaySession(
  onTokenStorageFailure: (message: string) => void,
): DisplaySession {
  const [mockReady, setMockReady] = useState(!localMocksEnabled);
  const [token, setToken] = useState("");
  const [clock, setClock] = useState<Date | null>(null);
  const clockRef = useRef<Date | null>(null);

  const accept = useCallback(
    (value: string) => {
      if (!writeStorage(displayTokenKey, value))
        onTokenStorageFailure(
          "This browser cannot save the pairing. Keep this tab open or enable site storage.",
        );
      setToken(value);
    },
    [onTokenStorageFailure],
  );

  useEffect(() => {
    let stopped = false;
    let timer: number | undefined;
    function updateClock(value: Date) {
      clockRef.current = value;
      setClock(value);
    }
    async function initialise() {
      const mockClock = localMocksEnabled ? await startMocks() : null;
      if (stopped) return;
      const initialClock = mockClock ?? new Date();
      updateClock(initialClock);
      setToken(readStorage(displayTokenKey) ?? "");
      setMockReady(true);
      timer = localMocksEnabled
        ? followMockClock(initialClock, updateClock)
        : followSystemClock(updateClock);
    }
    void initialise();
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, []);

  return { mockReady, token, setToken, clock, clockRef, accept };
}
