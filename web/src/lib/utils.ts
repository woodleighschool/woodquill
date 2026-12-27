import { formatDistanceToNow } from "date-fns";
export { cn } from "cn";

// Collapses missing/empty/whitespace-only strings to undefined. Used when shaping
// query params so empty filters don't poison cache keys or hit the API.
export function nonEmpty(value: string | null | undefined): string | undefined {
  if (value === null || value === undefined) return undefined;
  const trimmed = value.trim();
  return trimmed === "" ? undefined : trimmed;
}

export function formatRelative(input: string | number | Date | null | undefined): string {
  if (input === null || input === undefined) return "-";
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return "-";
  return formatDistanceToNow(date, { addSuffix: true });
}

export function formatDateTime(input: string | number | Date | null | undefined): string {
  if (input === null || input === undefined) return "-";
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return "-";
  return date.toLocaleString();
}

export function countLabel(count: number, singular: string, plural = `${singular}s`): string {
  return `${count} ${count === 1 ? singular : plural}`;
}

export function modelName(id: string) {
  const gpt = /^gpt-(6(?:\.\d+)?)-(astra|sol|terra|luna)$/.exec(id);
  if (gpt) return "GPT-" + gpt[1] + " " + gpt[2][0].toUpperCase() + gpt[2].slice(1);
  switch (id) {
    case "claude-sonnet-5-6":
      return "Claude Sonnet 5.6";
    case "gemma4:12b":
      return "Gemma 4 12B";
    case "gpt-5.4-mini-2026-03-17":
    case "gpt-5.4-mini":
      return "GPT-5.4 mini";
    case "claude-haiku-5-5":
      return "Claude Haiku 5.5";
    default:
      return id;
  }
}
