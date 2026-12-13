import { BookOpen } from "lucide-react";
import { useState } from "react";

/**
 * A book's cover, 64 px wide. Only https covers are loaded, without a referrer, so the cover
 * host never learns what was searched (spec 007 FR-013); anything else shows a placeholder.
 */
export function Cover({ url, title }: { url: string; title: string }) {
  const [failed, setFailed] = useState(false);
  if (!url.startsWith("https://") || failed) {
    return (
      <div
        className="flex h-24 w-16 shrink-0 items-center justify-center rounded-sm bg-muted text-muted-foreground"
        aria-hidden="true"
        data-testid="cover-placeholder"
      >
        <BookOpen className="size-6" />
      </div>
    );
  }
  return (
    <img
      src={url}
      alt={title}
      referrerPolicy="no-referrer"
      loading="lazy"
      onError={() => setFailed(true)}
      className="h-24 w-16 shrink-0 rounded-sm object-cover"
    />
  );
}
