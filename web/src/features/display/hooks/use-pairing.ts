"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { apiBase } from "@/features/display/api/display-api";
import type { Pairing } from "@/features/display/model/display-types";

const connectionError =
  "We couldn’t connect to Family Hub. Check the connection, then try again.";
const claimError =
  "The display could not check its pairing. It will keep trying.";

type Claim =
  { status: "claimed"; token: string } | { status: "waiting" | "failed" };

async function requestPairing(): Promise<Pairing> {
  const response = await fetch(apiBase + "/api/display-pairing/challenges", {
    method: "POST",
  });
  if (!response.ok) throw new Error("Pairing is unavailable.");
  return response.json() as Promise<Pairing>;
}

async function requestClaim(pairing: Pairing): Promise<Claim> {
  try {
    const response = await fetch(
      `${apiBase}/api/display-pairing/challenges/${pairing.challengeId}/claim`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ pairingCode: pairing.pairingCode }),
      },
    );
    if (response.status === 409) return { status: "waiting" };
    if (!response.ok) return { status: "failed" };
    const { token } = (await response.json()) as { token: string };
    return { status: "claimed", token };
  } catch {
    return { status: "failed" };
  }
}

function hasExpired(pairing: Pairing) {
  return Date.parse(pairing.expiresAt) <= Date.now();
}

/** Creates a pairing code, then checks every few seconds if it was claimed. */
export function usePairing(onClaimed: (token: string) => void) {
  const [pairing, setPairing] = useState<Pairing | null>(null);
  const [error, setError] = useState("");
  const [renewing, setRenewing] = useState(true);
  const requestVersion = useRef(0);

  const load = useCallback(async (version: number) => {
    try {
      const next = await requestPairing();
      if (version === requestVersion.current) setPairing(next);
    } catch {
      if (version === requestVersion.current) setError(connectionError);
    } finally {
      if (version === requestVersion.current) setRenewing(false);
    }
  }, []);

  const renew = useCallback(async () => {
    const version = ++requestVersion.current;
    setRenewing(true);
    setPairing(null);
    setError("");
    await load(version);
  }, [load]);

  useEffect(() => {
    void load(++requestVersion.current);
    return () => {
      requestVersion.current += 1;
    };
  }, [load]);

  useEffect(() => {
    if (!pairing) return;
    const challenge = pairing;
    let stopped = false;
    let requestInFlight = false;
    async function checkClaim() {
      if (requestInFlight) return;
      requestInFlight = true;
      const claim = await requestClaim(challenge);
      requestInFlight = false;
      if (stopped) return;
      if (claim.status === "failed") setError(claimError);
      else if (hasExpired(challenge)) return;
      else if (claim.status === "claimed") onClaimed(claim.token);
      else setError("");
    }
    void checkClaim();
    const timer = window.setInterval(() => {
      if (hasExpired(challenge)) {
        stopped = true;
        setPairing(null);
        setError("This pairing code expired. Create a new one to continue.");
      } else void checkClaim();
    }, 5_000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [pairing, onClaimed]);

  return { pairing, error, renewing, renew };
}
