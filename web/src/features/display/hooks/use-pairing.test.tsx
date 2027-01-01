import assert from "node:assert/strict";
import { test } from "node:test";
import { act, fireEvent, render, screen } from "@/test/browser";
import { usePairing } from "@/features/display/hooks/use-pairing";

function PairingProbe() {
  const { pairing, error, renewing, renew } = usePairing(() => {});
  return (
    <>
      <p>{renewing ? "Preparing" : (pairing?.challengeId ?? "No code")}</p>
      {error && <p role="alert">{error}</p>}
      <button onClick={() => void renew()}>Renew</button>
    </>
  );
}

function holdChallenges() {
  const requests: ((response: Response) => void)[] = [];
  globalThis.fetch = async (input) => {
    if (String(input).endsWith("/claim"))
      return new Response(null, { status: 409 });
    return new Promise((resolve) => requests.push(resolve));
  };
  return requests;
}

function code(id: string) {
  return Response.json({
    challengeId: id,
    pairingCode: "123456",
    expiresAt: new Date(Date.now() + 300_000).toISOString(),
  });
}

async function respond(
  resolve: (response: Response) => void,
  response: Response,
) {
  await act(async () => {
    resolve(response);
    await new Promise((done) => setTimeout(done, 0));
  });
}

test("a late initial response cannot replace a newer pairing code", async () => {
  const requests = holdChallenges();
  render(<PairingProbe />);
  assert.ok(screen.getByText("Preparing"));
  fireEvent.click(screen.getByRole("button", { name: "Renew" }));
  assert.equal(requests.length, 2);
  await respond(requests[1], code("new"));
  assert.ok(screen.getByText("new"));
  await respond(requests[0], code("old"));
  assert.ok(screen.getByText("new"));
  assert.equal(screen.queryByText("old"), null);
});

test("a failed renewal removes the old code and can be retried", async () => {
  const requests = holdChallenges();
  render(<PairingProbe />);
  await respond(requests[0], code("old"));
  assert.ok(screen.getByText("old"));
  fireEvent.click(screen.getByRole("button", { name: "Renew" }));
  assert.equal(screen.queryByText("old"), null);
  await respond(requests[1], new Response(null, { status: 503 }));
  assert.match(screen.getByRole("alert").textContent, /connect/);
  assert.ok(screen.getByText("No code"));
  fireEvent.click(screen.getByRole("button", { name: "Renew" }));
  await respond(requests[2], code("replacement"));
  assert.ok(screen.getByText("replacement"));
  assert.equal(screen.queryByRole("alert"), null);
});
