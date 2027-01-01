"use client";

import { useEffect, useState } from "react";
import { Typography } from "@/components/typography";
import { QRCodeSVG } from "qrcode.react";
import { Home } from "lucide-react";
import { apiBase } from "@/features/display/api/display-api";
import { usePairing } from "@/features/display/hooks/use-pairing";
import { isNightAt } from "@/features/display/model/display-formatters";
import type { Pairing } from "@/features/display/model/display-types";

export function PairDisplay({
  onClaimed,
}: {
  onClaimed: (token: string) => void;
}) {
  const { pairing, error, renewing, renew } = usePairing(onClaimed);
  const [clock, setClock] = useState(() => new Date());
  useEffect(() => {
    const timer = window.setInterval(() => setClock(new Date()), 30_000);
    return () => window.clearInterval(timer);
  }, []);
  const isDark = isNightAt(clock, "Europe/London");
  return (
    <main className={`pair-screen${isDark ? " is-dark" : ""}`}>
      <section className="wall-pairing" aria-label="Family Hub display pairing">
        <span className="wall-pair-mark" aria-hidden="true">
          <Home size={34} strokeWidth={1.7} />
        </span>
        <Typography as="h1" variant="pageTitle">
          {error.includes("expired")
            ? "Let’s try that again."
            : "Bring your household together."}
        </Typography>
        <Typography as="p" variant="detailBody">
          Open Family Hub on your iPhone.
          <br />
          Go to Settings → Wall displays → Scan a display code.
        </Typography>
        {pairing ? (
          <div className="wall-qr">
            <PairingCode pairing={pairing} />
          </div>
        ) : (
          !error && (
            <Typography
              as="div"
              variant="caption"
              className="wall-qr-empty"
              role="status"
            >
              {renewing
                ? "Preparing a pairing code…"
                : "Pairing code unavailable"}
            </Typography>
          )
        )}
        {error && (
          <Typography
            as="p"
            variant="body"
            className="wall-pair-error"
            role="alert"
          >
            {error}
          </Typography>
        )}
        {pairing && (
          <Typography as="small" variant="caption">
            Single-use code · {expiryLabel(pairing.expiresAt, clock)}
          </Typography>
        )}
        {(!pairing || error) && (
          <button
            className="action-button"
            disabled={renewing}
            onClick={() => void renew()}
          >
            <Typography as="span" variant="caption">
              {pairingActionLabel(renewing, error)}
            </Typography>
          </button>
        )}
        <Typography as="p" variant="body" className="wall-pair-owner">
          A shared household screen. No personal login needed here.
        </Typography>
      </section>
    </main>
  );
}

function PairingCode({ pairing }: { pairing: Pairing }) {
  const value = JSON.stringify({
    apiBaseUrl: apiBase,
    challengeId: pairing.challengeId,
    pairingCode: pairing.pairingCode,
  });
  return <QRCodeSVG value={value} size={180} level="M" includeMargin />;
}

function pairingActionLabel(renewing: boolean, error: string) {
  if (renewing) return "Preparing…";
  if (error.includes("expired")) return "Generate new code";
  if (error) return "Try again";
  return "Create pairing code";
}

function expiryLabel(expiresAt: string, clock: Date) {
  const minutes = Math.ceil((Date.parse(expiresAt) - clock.getTime()) / 60_000);
  if (!Number.isFinite(minutes)) return "Expiry unavailable";
  if (minutes <= 0) return "Code expired";
  return `Expires in ${minutes} ${minutes === 1 ? "minute" : "minutes"}`;
}
