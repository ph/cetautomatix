import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { book } from "@/test-helpers";
import { BookCard } from "./BookCard";

afterEach(cleanup);

describe("BookCard", () => {
  it("shows every known detail", () => {
    render(<BookCard book={book({ subtitle: "Tome 1" })} />);
    expect(
      screen.getByText("Le meilleur d’Asterix et Obelix - Idéfix"),
    ).toBeTruthy();
    expect(screen.getByText("Tome 1")).toBeTruthy();
    expect(screen.getByText("René Goscinny, Albert Uderzo")).toBeTruthy();
    expect(
      screen.getByText(
        "Editions Albert René · 2015 · ISBN 9782014002003 · looked up 3 times",
      ),
    ).toBeTruthy();
  });

  it("leaves out what is unknown", () => {
    const { container } = render(
      <BookCard
        book={book({
          title: "",
          authors: [],
          publisher: "",
          published_date: "",
          lookup_count: 1,
          cover_url: "",
        })}
      />,
    );
    expect(screen.getByText("(untitled)")).toBeTruthy();
    expect(
      screen.getByText("ISBN 9782014002003 · looked up 1 time"),
    ).toBeTruthy();
    expect(container.querySelectorAll("p")).toHaveLength(1);
  });

  // SC-005: markup in the catalog is shown as text, never interpreted.
  it("renders markup as text", () => {
    const { container } = render(
      <BookCard
        book={book({
          title: "<script>alert(1)</script>",
          authors: ["<b>bold</b>"],
        })}
      />,
    );
    expect(screen.getByText("<script>alert(1)</script>")).toBeTruthy();
    expect(screen.getByText("<b>bold</b>")).toBeTruthy();
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("b")).toBeNull();
  });

  // SC-008 and FR-013: only https covers, with no referrer.
  it("loads https covers without a referrer", () => {
    const { container } = render(<BookCard book={book()} />);
    const img = container.querySelector("img");
    expect(img?.getAttribute("referrerpolicy")).toBe("no-referrer");
    expect(img?.getAttribute("loading")).toBe("lazy");
    expect(img?.getAttribute("alt")).toBe(
      "Le meilleur d’Asterix et Obelix - Idéfix",
    );
    expect(img?.getAttribute("src")).toBe(
      "https://covers.openlibrary.org/b/id/14569827-M.jpg",
    );
  });

  for (const url of [
    "http://example.org/c.jpg",
    "javascript:alert(1)",
    "data:image/png;base64,AA",
    "",
  ]) {
    it(`shows a placeholder for ${url || "no cover"}`, () => {
      const { container } = render(
        <BookCard book={book({ cover_url: url })} />,
      );
      expect(container.querySelector("img")).toBeNull();
      expect(screen.getByTestId("cover-placeholder")).toBeTruthy();
    });
  }

  it("swaps in the placeholder when a cover fails to load", () => {
    const { container } = render(<BookCard book={book()} />);
    fireEvent.error(container.querySelector("img")!);
    expect(container.querySelector("img")).toBeNull();
    expect(screen.getByTestId("cover-placeholder")).toBeTruthy();
  });
});
