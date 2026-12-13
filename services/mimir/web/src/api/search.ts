import type { components } from "./schema";

export type SearchResult = components["schemas"]["SearchResult"];
export type CatalogBook = components["schemas"]["CatalogBook"];

/** How long to wait for mimir before saying it can't be reached (spec 007 SC-007). */
export const TIMEOUT_MS = 5000;

/** The catalog couldn't be read: no answer, a slow answer, or an error answer. */
export class Unreachable extends Error {
  constructor() {
    super("can't reach the catalog");
    this.name = "Unreachable";
  }
}

/**
 * Asks mimir for the books matching q. Rejects with Unreachable on any failure, or with the
 * abort error when signal is aborted because a newer search replaced this one.
 */
export async function search(
  q: string,
  signal: AbortSignal,
): Promise<SearchResult> {
  const ctrl = new AbortController();
  const stop = () => ctrl.abort();
  signal.addEventListener("abort", stop);
  const timer = setTimeout(stop, TIMEOUT_MS);
  try {
    const resp = await fetch(`/search?q=${encodeURIComponent(q)}`, {
      signal: ctrl.signal,
      headers: { Accept: "application/json" },
    });
    if (resp.status !== 200) throw new Unreachable();
    const body: unknown = await resp.json();
    if (!isSearchResult(body)) throw new Unreachable();
    return body;
  } catch (err) {
    if (signal.aborted) throw err;
    throw err instanceof Unreachable ? err : new Unreachable();
  } finally {
    clearTimeout(timer);
    signal.removeEventListener("abort", stop);
  }
}

function isSearchResult(v: unknown): v is SearchResult {
  if (typeof v !== "object" || v === null) return false;
  const r = v as Record<string, unknown>;
  return (
    typeof r.catalog_size === "number" &&
    typeof r.matches === "number" &&
    Array.isArray(r.books) &&
    r.books.every(
      (b: unknown) =>
        typeof b === "object" &&
        b !== null &&
        typeof (b as Record<string, unknown>).isbn13 === "string" &&
        Array.isArray((b as Record<string, unknown>).authors),
    )
  );
}
