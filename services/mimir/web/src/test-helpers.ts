import type { CatalogBook, SearchResult } from "@/api/search";

export function book(over: Partial<CatalogBook> = {}): CatalogBook {
  return {
    isbn13: "9782014002003",
    title: "Le meilleur d’Asterix et Obelix - Idéfix",
    subtitle: "",
    authors: ["René Goscinny", "Albert Uderzo"],
    publisher: "Editions Albert René",
    published_date: "2015",
    cover_url: "https://covers.openlibrary.org/b/id/14569827-M.jpg",
    lookup_count: 3,
    ...over,
  };
}

export function result(over: Partial<SearchResult> = {}): SearchResult {
  return { catalog_size: 412, matches: 0, books: [], ...over };
}

export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
