import assert from "node:assert/strict";
import { test } from "node:test";
import { useState } from "react";
import { act, fireEvent, render, screen, waitFor } from "@/test/browser";
import { ShoppingApp } from "@/features/display/apps/shopping-app";
import type { DisplayShoppingItem } from "@/features/display/model/display-types";

function setupShopping() {
  const items: DisplayShoppingItem[] = [
    { id: "apples", name: "Apples", purchased: false, version: 1 },
    { id: "oats", name: "Oats", purchased: false, version: 3 },
  ];
  const requests: {
    id: string;
    purchased: boolean;
    version: number;
    finish: (ok?: boolean) => void;
  }[] = [];
  const adds: { name: string; finish: () => void }[] = [];
  globalThis.fetch = async (input, init) => {
    const path = String(input);
    if (init?.method === "POST") {
      const { name } = JSON.parse(String(init.body)) as { name: string };
      return new Promise<Response>((resolve) =>
        adds.push({
          name,
          finish: () => {
            items.push({ id: "new-item", name, purchased: false, version: 1 });
            resolve(Response.json(items.at(-1), { status: 201 }));
          },
        }),
      );
    }
    const id = path.split("/").at(-1)!;
    const { purchased, version } = JSON.parse(String(init?.body)) as {
      purchased: boolean;
      version: number;
    };
    return new Promise<Response>((resolve) =>
      requests.push({
        id,
        purchased,
        version,
        finish: (ok = true) => {
          const item = items.find((value) => value.id === id)!;
          if (!ok || version !== item.version) {
            resolve(Response.json({ error: "Conflict" }, { status: 409 }));
            return;
          }
          Object.assign(item, { purchased, version: version + 1 });
          resolve(Response.json(item));
        },
      }),
    );
  };
  function Probe() {
    const [snapshot, setSnapshot] = useState(
      items.map((item) => ({ ...item })),
    );
    return (
      <ShoppingApp
        token="display-token"
        items={snapshot}
        error=""
        reload={async () => setSnapshot(items.map((item) => ({ ...item })))}
      />
    );
  }
  render(<Probe />);
  return { requests, adds };
}

test("rapid purchases save independently and every checked item can be undone", async () => {
  const { requests } = setupShopping();
  const apples = screen.getByRole("button", {
    name: "Mark purchased: Apples",
  }) as HTMLButtonElement;
  const oats = screen.getByRole("button", {
    name: "Mark purchased: Oats",
  }) as HTMLButtonElement;
  fireEvent.click(apples);
  fireEvent.click(apples);
  fireEvent.click(oats);
  assert.equal(requests.length, 2);
  assert.ok(apples.disabled && oats.disabled);
  await act(async () => requests[1].finish());
  assert.ok(apples.disabled);
  assert.equal(
    (
      screen.getByRole("button", {
        name: "Undo purchased: Oats",
      }) as HTMLButtonElement
    ).disabled,
    false,
  );
  await act(async () => requests[0].finish());
  assert.equal(screen.getAllByText("Undo").length, 2);
  fireEvent.click(
    screen.getByRole("button", { name: "Undo purchased: Apples" }),
  );
  assert.equal(requests[2].version, 2);
  assert.equal(requests[2].purchased, false);
  await act(async () => requests[2].finish());
  assert.ok(screen.getByRole("button", { name: "Mark purchased: Apples" }));
  assert.ok(screen.getByRole("button", { name: "Undo purchased: Oats" }));
  fireEvent.click(screen.getByRole("button", { name: "Undo purchased: Oats" }));
  assert.equal(requests[3].version, 4);
  await act(async () => requests[3].finish());
  assert.equal(screen.queryByText("Undo"), null);
});

test("a failed purchase does not remove another item's undo window", async () => {
  const { requests } = setupShopping();
  fireEvent.click(
    screen.getByRole("button", { name: "Mark purchased: Apples" }),
  );
  await act(async () => requests[0].finish());
  fireEvent.click(screen.getByRole("button", { name: "Mark purchased: Oats" }));
  await act(async () => requests[1].finish(false));
  assert.ok(screen.getByRole("alert"));
  assert.ok(screen.getByRole("button", { name: "Undo purchased: Apples" }));
  assert.ok(screen.getByRole("button", { name: "Mark purchased: Oats" }));
});

test("adding a shopping item preserves the next typed item while the save finishes", async () => {
  const { adds } = setupShopping();
  const input = screen.getByRole("textbox", {
    name: "Shopping item",
  }) as HTMLInputElement;
  fireEvent.change(input, { target: { value: "Bread" } });
  fireEvent.click(screen.getByRole("button", { name: "Add item" }));
  assert.equal(adds[0].name, "Bread");
  fireEvent.change(input, { target: { value: "Cheese" } });
  await act(async () => adds[0].finish());
  await waitFor(() => assert.equal(input.value, "Cheese"));
  assert.ok(screen.getByRole("button", { name: "Mark purchased: Bread" }));
});
