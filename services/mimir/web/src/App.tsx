import { CircleAlert } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { search, type SearchResult } from "@/api/search";
import { BookCard } from "@/components/BookCard";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";

export const DELAY_MS = 300;
export const MAX_QUERY = 200;
const MAX_BOOKS = 100;

/** A request the page has asked for; id grows with every request. */
type Request = { id: number; q: string };

/** What came back for a request. */
type Answer =
  | { id: number; q: string; result: SearchResult }
  | { id: number; unreachable: true };

/** The first n characters (code points, as mimir counts them). */
function firstChars(s: string, n: number) {
  return Array.from(s).slice(0, n).join("");
}

function plural(n: number, one: string, many: string) {
  return `${n} ${n === 1 ? one : many}`;
}

export function App() {
  const [text, setText] = useState("");
  const [request, setRequest] = useState<Request>({ id: 0, q: "" });
  const [answer, setAnswer] = useState<Answer | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);

  const query = firstChars(text, MAX_QUERY);
  const cut = query !== text;

  // One request at a time: a newer request aborts the one in flight, so only the latest
  // answer is ever shown.
  useEffect(() => {
    const ctrl = new AbortController();
    search(request.q, ctrl.signal).then(
      (result) => setAnswer({ id: request.id, q: request.q, result }),
      () => {
        if (!ctrl.signal.aborted)
          setAnswer({ id: request.id, unreachable: true });
      },
    );
    return () => ctrl.abort();
  }, [request]);

  useEffect(() => () => clearTimeout(timer.current), []);

  function ask(q: string) {
    clearTimeout(timer.current);
    setRequest((r) => ({ id: r.id + 1, q }));
  }

  function onChange(value: string) {
    setText(value);
    clearTimeout(timer.current);
    timer.current = setTimeout(
      () => ask(firstChars(value, MAX_QUERY)),
      DELAY_MS,
    );
  }

  const waiting = answer?.id !== request.id;

  return (
    <main className="mx-auto max-w-3xl space-y-4 p-4">
      <h1 className="text-lg font-semibold">mimir catalog</h1>
      <form
        role="search"
        onSubmit={(e) => {
          e.preventDefault();
          ask(query);
        }}
      >
        <Input
          type="search"
          aria-label="Search the catalog"
          placeholder="Title, author, publisher or ISBN"
          autoFocus
          value={text}
          onChange={(e) => onChange(e.target.value)}
        />
        {cut && (
          <p className="mt-1 text-xs text-muted-foreground">
            Only the first {MAX_QUERY} characters are searched
          </p>
        )}
      </form>
      <section aria-live="polite" aria-busy={waiting} className="space-y-3">
        {waiting && answer && <Skeleton className="h-1 w-full" />}
        {!answer ? (
          <Loading />
        ) : "unreachable" in answer ? (
          <Alert variant="destructive">
            <CircleAlert />
            <AlertDescription>
              Can&apos;t reach the catalog right now — try again in a moment
            </AlertDescription>
          </Alert>
        ) : (
          <Results q={answer.q} result={answer.result} />
        )}
      </section>
    </main>
  );
}

function Loading() {
  return (
    <div className="space-y-3" data-testid="loading">
      {[0, 1, 2].map((i) => (
        <Skeleton key={i} className="h-32 w-full rounded-xl" />
      ))}
    </div>
  );
}

function Results({ q, result }: { q: string; result: SearchResult }) {
  if (q.trim() === "") {
    return (
      <p className="text-sm text-muted-foreground">
        {result.catalog_size === 0
          ? "The catalog is empty — scan books with mimir-cli to fill it"
          : `${plural(result.catalog_size, "book", "books")} in the catalog — search by title, author, publisher or ISBN`}
      </p>
    );
  }
  if (result.matches === 0) {
    return (
      <p className="text-sm text-muted-foreground">No book matches “{q}”</p>
    );
  }
  return (
    <>
      <p className="text-sm text-muted-foreground">
        {result.matches > MAX_BOOKS
          ? `Showing the ${MAX_BOOKS} most recently looked up of ${result.matches} — narrow your search`
          : `${plural(result.matches, "book matches", "books match")}`}
      </p>
      <ul className="space-y-3">
        {result.books.map((b) => (
          <li key={b.isbn13}>
            <BookCard book={b} />
          </li>
        ))}
      </ul>
    </>
  );
}
