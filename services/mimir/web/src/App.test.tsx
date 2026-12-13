import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  vi,
  type Mock,
} from "vitest";
import { TIMEOUT_MS } from "@/api/search";
import { App, DELAY_MS } from "./App";
import { book, json, result } from "./test-helpers";

let fetchMock: Mock<(input: string, init?: RequestInit) => Promise<Response>>;

beforeEach(() => {
  vi.useFakeTimers();
  fetchMock = vi.fn();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** The q of every request sent so far. */
function queries() {
  return fetchMock.mock.calls.map(([url]) =>
    new URL(url, "http://x").searchParams.get("q"),
  );
}

/** Answers every request from a function of its query. */
function answer(fn: (q: string) => Response | Promise<Response>) {
  fetchMock.mockImplementation((url: string, init?: RequestInit) => {
    const q = new URL(url, "http://x").searchParams.get("q") ?? "";
    return new Promise<Response>((resolve, reject) => {
      init?.signal?.addEventListener("abort", () =>
        reject(new DOMException("aborted", "AbortError")),
      );
      void Promise.resolve(fn(q)).then(resolve, reject);
    });
  });
}

async function settle(ms = 0) {
  await act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });
}

/**
 * Drives the page with fireEvent, which is synchronous: user-event waits on timers that
 * Testing Library advances only under Jest's fake clock, not Vitest's.
 */
function setup() {
  render(<App />);
  const box = screen.getByRole("searchbox", { name: "Search the catalog" });
  return {
    box,
    /** Puts text in the box, as typing or pasting does. */
    type: (text: string) => fireEvent.change(box, { target: { value: text } }),
    /** Presses Enter in the box. */
    enter: () => fireEvent.submit(screen.getByRole("search")),
  };
}

describe("App", () => {
  it("opens with the catalog size", async () => {
    answer(() => json(result({ catalog_size: 412 })));
    const { box } = setup();
    expect(screen.getByTestId("loading")).toBeTruthy();
    await settle();
    expect(
      screen.getByText(
        "412 books in the catalog — search by title, author, publisher or ISBN",
      ),
    ).toBeTruthy();
    expect(queries()).toEqual([""]);
    expect(document.activeElement).toBe(box);
  });

  it("says when the catalog is empty", async () => {
    answer(() => json(result({ catalog_size: 0 })));
    setup();
    await settle();
    expect(
      screen.getByText(
        "The catalog is empty — scan books with mimir-cli to fill it",
      ),
    ).toBeTruthy();
  });

  it(`searches ${DELAY_MS} ms after the last keystroke`, async () => {
    answer((q) =>
      json(q === "ide" ? result({ matches: 1, books: [book()] }) : result()),
    );
    const { type } = setup();
    await settle();
    type("ide");
    await settle(DELAY_MS - 1);
    expect(queries()).toEqual([""]);
    await settle(1);
    expect(queries()).toEqual(["", "ide"]);
    expect(screen.getByText("1 book matches")).toBeTruthy();
    expect(
      screen.getByText("Le meilleur d’Asterix et Obelix - Idéfix"),
    ).toBeTruthy();
  });

  it("searches at once on Enter", async () => {
    answer(() => json(result()));
    const { type, enter } = setup();
    await settle();
    type("dune");
    enter();
    await settle();
    expect(queries()).toEqual(["", "dune"]);
    await settle(DELAY_MS);
    expect(queries()).toEqual(["", "dune"]); // the pending delayed search was dropped
  });

  it("never lets a slow older answer replace a newer one", async () => {
    let releaseA: (r: Response) => void = () => {};
    answer((q) =>
      q === "a"
        ? new Promise<Response>((resolve) => (releaseA = resolve))
        : json(result({ matches: 1, books: [book({ title: "From ab" })] })),
    );
    const { type, enter } = setup();
    await settle();
    type("a");
    enter();
    type("b");
    enter();
    await settle();
    expect(screen.getByText("From ab")).toBeTruthy();
    releaseA(json(result({ matches: 1, books: [book({ title: "From a" })] })));
    await settle();
    expect(screen.queryByText("From a")).toBeNull();
    expect(screen.getByText("From ab")).toBeTruthy();
  });

  it("keeps the previous results while waiting", async () => {
    let release: (r: Response) => void = () => {};
    answer((q) =>
      q === "slow"
        ? new Promise<Response>((resolve) => (release = resolve))
        : json(result({ matches: 1, books: [book({ title: "Earlier" })] })),
    );
    const { type, enter } = setup();
    await settle();
    type("x");
    enter();
    await settle();
    type("slow");
    enter();
    await settle();
    expect(screen.getByText("Earlier")).toBeTruthy();
    expect(
      screen.getByRole("search").nextElementSibling?.getAttribute("aria-busy"),
    ).toBe("true");
    release(json(result()));
    await settle();
    expect(screen.getByText("No book matches “slow”")).toBeTruthy();
  });

  it("searches only the first 200 characters", async () => {
    answer(() => json(result()));
    const { type, enter } = setup();
    await settle();
    type("é".repeat(205));
    enter();
    await settle();
    expect(queries()[1]).toBe("é".repeat(200));
    expect(
      screen.getByText("Only the first 200 characters are searched"),
    ).toBeTruthy();
  });

  it("says when there are more than 100 matches", async () => {
    const books = Array.from({ length: 100 }, (_, i) =>
      book({ isbn13: String(9790000000000 + i) }),
    );
    answer((q) => json(q ? result({ matches: 150, books }) : result()));
    const { type, enter } = setup();
    await settle();
    type("asterix");
    enter();
    await settle();
    expect(
      screen.getByText(
        "Showing the 100 most recently looked up of 150 — narrow your search",
      ),
    ).toBeTruthy();
    expect(screen.getAllByRole("listitem")).toHaveLength(100);
  });

  it("says when nothing matches", async () => {
    answer(() => json(result()));
    const { type, enter } = setup();
    await settle();
    type("zzzz");
    enter();
    await settle();
    expect(screen.getByText("No book matches “zzzz”")).toBeTruthy();
  });

  // SC-007: every failure says the catalog can't be reached, never that nothing matches.
  for (const [name, respond] of [
    ["mimir is down", () => Promise.reject(new TypeError("Failed to fetch"))],
    [
      "the catalog can't be read",
      () => json({ error: "temporarily_unavailable" }, 503),
    ],
    ["an unexpected answer", () => json({ nope: true })],
    ["no answer within 5 s", () => new Promise<Response>(() => {})],
  ] as const) {
    it(`says it can't reach the catalog when ${name}`, async () => {
      answer((q) => (q === "" ? json(result()) : respond()));
      const { type, enter } = setup();
      await settle();
      type("dune");
      enter();
      await settle(TIMEOUT_MS);
      expect(
        screen.getByText(/Can't reach the catalog right now/),
      ).toBeTruthy();
      expect(screen.queryByText(/No book matches/)).toBeNull();
    });
  }

  it("waits up to 5 s before giving up", async () => {
    answer((q) =>
      q === "" ? json(result()) : new Promise<Response>(() => {}),
    );
    const { type, enter } = setup();
    await settle();
    type("dune");
    enter();
    await settle(TIMEOUT_MS - 1);
    expect(screen.queryByText(/Can't reach the catalog/)).toBeNull();
    await settle(1);
    expect(screen.getByText(/Can't reach the catalog/)).toBeTruthy();
  });

  it("encodes the query", async () => {
    answer(() => json(result()));
    const { type, enter } = setup();
    await settle();
    type("a&b=c #d");
    enter();
    await settle();
    expect(fetchMock.mock.calls[1]?.[0]).toBe("/search?q=a%26b%3Dc%20%23d");
  });
});
