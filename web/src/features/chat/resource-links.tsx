import { ArrowUpRight, BookOpen } from "lucide-react";
import { Children, createContext, useContext, useMemo, useState, type ReactNode } from "react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@components/ui/tooltip";
import { Resources, resourceStatus } from "@features/sets/resources";
import type { Resource, Set } from "@lib/api";

function indexLinks(sources: Resource[]) {
  const links = new Map<string, Resource | null>();
  for (const source of sources) {
    if (!source.url) continue;
    const key = source.name.toLowerCase();
    // An ambiguous name needs an explicit reference from the assistant.
    links.set(key, links.has(key) ? null : source);
  }
  const names = [...links.keys()]
    .filter((k) => links.get(k))
    .toSorted((a, b) => b.length - a.length);
  const pattern = names.map((n) => n.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|");
  return {
    byURL: new Map(sources.filter((s) => s.url).map((s) => [s.url, s])),
    references: new Map(sources.map((s) => ["#ref-" + s.version_id, s])),
    links,
    match: pattern
      ? new RegExp("(?<![\\p{L}\\p{N}_])(" + pattern + ")(?![\\p{L}\\p{N}_])", "giu")
      : null,
  };
}

const InsideLink = createContext(false);
const SourceContext = createContext<
  (ReturnType<typeof indexLinks> & { open: (id: number) => void }) | null
>(null);

export function ResourceLinks({
  set,
  sources,
  children,
}: {
  set: Set;
  sources: Resource[];
  children: ReactNode;
}) {
  const [id, open] = useState<number>();
  const context = useMemo(() => ({ ...indexLinks(sources), open }), [sources]);
  const selected = id ? context.references.get("#ref-" + id) : undefined;
  return (
    <SourceContext value={context}>
      {children}
      {selected && (
        <Resources
          sources
          set={set}
          resources={sources}
          initial={selected}
          close={() => open(undefined)}
        />
      )}
    </SourceContext>
  );
}

// Only author-defined destinations in the visible, pinned manifest can turn
// plain prose into a link. Preserve code, existing links and other elements.
export function LinkedText({ children }: { children: ReactNode }) {
  const context = useContext(SourceContext);
  const match = context?.match;
  const insideLink = useContext(InsideLink);
  if (!context || !match || insideLink) return children;
  return Children.map(children, (child) =>
    typeof child !== "string"
      ? child
      : child.split(match).map((part, i) => {
          if (i % 2 === 0) return part;
          const source = context.links.get(part.toLowerCase());
          return source ? (
            <Reference key={i} href={"#ref-" + source.version_id}>
              {part}
            </Reference>
          ) : (
            part
          );
        }),
  );
}

export function Reference({ href, children }: { href?: string; children?: ReactNode }) {
  const context = useContext(SourceContext);
  const named =
    typeof children === "string" ? context?.links.get(children.toLowerCase()) : undefined;
  const source = href?.startsWith("#")
    ? context?.references.get(href)
    : (named ?? (href && context?.byURL.get(href)));
  if (!source) return <InsideLink value>{children}</InsideLink>;
  const url = source.url ? URL.parse(source.url) : undefined;
  if (source.url && !url) return <InsideLink value>{children}</InsideLink>;
  const style =
    "cursor-pointer rounded-xs text-left text-foreground underline decoration-muted-foreground/60 underline-offset-3 transition-colors hover:decoration-foreground focus-visible:ring-2 focus-visible:ring-ring";
  return (
    <Tooltip>
      {url ? (
        <TooltipTrigger
          render={
            <a
              aria-label={source.name}
              className={style}
              href={url.href}
              target="_blank"
              rel="noopener noreferrer"
            />
          }
        >
          {source.name}
          <ArrowUpRight aria-hidden className="ml-0.5 inline size-3.5 align-text-top" />
        </TooltipTrigger>
      ) : (
        <TooltipTrigger
          render={
            <button
              type="button"
              aria-label={source.name}
              className={style}
              onClick={() => context?.open(source.version_id)}
            />
          }
        >
          <BookOpen aria-hidden className="mr-1 inline size-3.5 align-text-top" />
          {source.name}
        </TooltipTrigger>
      )}
      <TooltipContent className="flex max-w-72 flex-col items-start gap-1 wrap-anywhere">
        <span className="font-medium">{source.name}</span>
        <span>{url ? url.host : resourceStatus(source)}</span>
      </TooltipContent>
    </Tooltip>
  );
}
