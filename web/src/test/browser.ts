import { afterEach } from "node:test";
import { Window } from "happy-dom";

export const browser = new Window({ url: "http://localhost:3000" });
Object.assign(globalThis, {
  window: browser,
  document: browser.document,
  navigator: browser.navigator,
  HTMLElement: browser.HTMLElement,
  Element: browser.Element,
  PointerEvent: browser.PointerEvent,
  localStorage: browser.localStorage,
  IS_REACT_ACT_ENVIRONMENT: true,
});

// Testing Library looks for the document when it loads, so it has to come second.
export const { act, cleanup, fireEvent, render, screen, waitFor, within } =
  await import("@testing-library/react");

const originalFetch = globalThis.fetch;

afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});
