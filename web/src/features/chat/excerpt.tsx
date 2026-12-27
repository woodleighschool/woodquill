// List previews are plain text. The transcript retains the original message.
function previewText(text: string) {
  return text
    .replace(/\[([^\]]+)\]\(#ref-\d+\)/g, "$1")
    .replace(/(\*\*|__|~~)([^\n]+?)\1/g, "$2")
    .replace(/^(?:#{1,6}|[-*+])\s+/gm, "");
}

export function Excerpt({
  text,
  query,
  compact,
}: {
  text: string;
  query?: string;
  compact?: boolean;
}) {
  const plain = previewText(text);
  if (!query) return plain;
  const term = query.toLowerCase();
  if (plain.toLowerCase().includes(term)) text = plain;
  const match = text.toLowerCase().indexOf(term);
  if (match < 0) return plain;
  const start = compact ? Math.max(0, match - 12) : 0;
  const end = match + query.length;
  return (
    <>
      {start > 0 && <span data-omitted>…</span>}
      {text.slice(start, match)}
      <mark className="rounded-sm bg-accent font-semibold text-foreground">
        {text.slice(match, end)}
      </mark>
      {text.slice(end)}
    </>
  );
}
