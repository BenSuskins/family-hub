"use client";

import { useEffect, useState } from "react";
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
  const [renewing, setRenewing] = useState(false);

  async function renew() {
    setRenewing(true);
    setError("");
    try {
      setPairing(await requestPairing());
    } catch {
      setError(connectionError);
    } finally {
      setRenewing(false);
    }
  }

  useEffect(() => {
    void requestPairing()
      .then(setPairing)
      .catch(() => setError(connectionError));
  }, []);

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
