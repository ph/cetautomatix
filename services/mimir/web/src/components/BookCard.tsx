import type { CatalogBook } from "@/api/search";
import { Card } from "@/components/ui/card";
import { Cover } from "./Cover";

/** One book. Everything from the catalog is rendered as text (spec 007 FR-010). */
export function BookCard({ book }: { book: CatalogBook }) {
  const title = book.title || "(untitled)";
  const details = [
    book.publisher,
    book.published_date,
    `ISBN ${book.isbn13}`,
    `looked up ${book.lookup_count} ${book.lookup_count === 1 ? "time" : "times"}`,
  ].filter(Boolean);
  return (
    <Card className="flex-row items-start gap-4 p-4">
      <Cover url={book.cover_url} title={title} />
      <div className="min-w-0 space-y-1">
        <h2 className="font-semibold leading-tight break-words">{title}</h2>
        {book.subtitle && (
          <p className="text-sm break-words">{book.subtitle}</p>
        )}
        {book.authors.length > 0 && (
          <p className="text-sm text-muted-foreground break-words">
            {book.authors.join(", ")}
          </p>
        )}
        <p className="text-xs text-muted-foreground break-words">
          {details.join(" · ")}
        </p>
      </div>
    </Card>
  );
}
