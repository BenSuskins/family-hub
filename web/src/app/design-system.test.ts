import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

// Keeps globals.css on the scale in docs/DESIGN.md. Add a token there before a new value here.
const css = readFileSync(new URL("./globals.css", import.meta.url), "utf8");
const spacingSteps = new Set([0, 1, 2, 4, 8, 12, 16, 20, 24, 32, 40, 48, 56]);

function declarations(properties: string) {
  const pattern = new RegExp(`[;{\\s](?:${properties}):\\s*([^;}]+)`, "g");
  return [...css.matchAll(pattern)].map(([, value]) => value.trim());
}

test("spacing stays on the scale", () => {
  const values = declarations(
    "(?:padding|margin)(?:-(?:top|right|bottom|left|inline|block))?|(?:row-|column-)?gap",
  );
  const offScale = values.filter((value) =>
    [...value.matchAll(/(\d*\.?\d+)px/g)].some(
      ([, pixels]) => !spacingSteps.has(Number(pixels)),
    ),
  );
  assert.ok(values.length > 100);
  assert.deepEqual(offScale, []);
});

test("corners use a radius token", () => {
  const offToken = declarations("border-radius").filter(
    (value) => !/^(?:0|var\(--radius-[a-z]+\))$/.test(value),
  );
  assert.deepEqual(offToken, []);
});

test("dividers and outlines use a border token", () => {
  const offToken = declarations("border(?:-(?:top|right|bottom|left))?").filter(
    (value) => /var\(--(?:control-)?border\)|#/.test(value),
  );
  assert.deepEqual(offToken, []);
});

test("text uses a size token", () => {
  const offToken = declarations("font-size").filter(
    (value) => !/^(?:inherit|var\(--text-[a-z]+\))$/.test(value),
  );
  assert.deepEqual(offToken, []);
});

test("each selector is styled in one place", () => {
  const topLevel = css.replace(
    /@media[^{]*\{(?:[^{}]*\{[^{}]*\})*[^{}]*\}/g,
    "",
  );
  const selectors = [...topLevel.matchAll(/^([^\s@/*][^{\n]*) \{/gm)].map(
    ([, selector]) => selector,
  );
  const repeated = selectors.filter(
    (selector, index) => selectors.indexOf(selector) !== index,
  );
  assert.deepEqual(repeated, []);
});
