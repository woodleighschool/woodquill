import { queryOptions, useQuery } from "@tanstack/react-query";
import {
  BookOpen,
  BriefcaseBusiness,
  Calculator,
  Camera,
  ChartNoAxesCombined,
  CodeXml,
  Compass,
  Cog,
  Drama,
  Dumbbell,
  FlaskConical,
  Globe2,
  Hammer,
  HeartPulse,
  Landmark,
  Languages,
  Layers,
  Leaf,
  Lightbulb,
  Music,
  Palette,
  PenTool,
  Ruler,
  Users,
  type LucideIcon,
} from "lucide-react";
import { createElement, useState } from "react";

import { Tip } from "@components/common";
import { NameDialog } from "@components/name-dialog";
import { FieldLegend, FieldSet } from "@components/ui/field";
import { InputGroup, InputGroupInput, InputGroupAddon } from "@components/ui/input-group";
import { useSaveSet } from "@features/sets/queries";
import type { Set } from "@lib/api";
import { cn } from "@lib/utils";

const icons = new Map<string, LucideIcon>([
  ["layers", Layers],
  ["book", BookOpen],
  ["pen", PenTool],
  ["compass", Compass],
  ["idea", Lightbulb],
  ["people", Users],
  ["code", CodeXml],
  ["calculator", Calculator],
  ["science", FlaskConical],
  ["globe", Globe2],
  ["nature", Leaf],
  ["history", Landmark],
  ["languages", Languages],
  ["art", Palette],
  ["music", Music],
  ["drama", Drama],
  ["photography", Camera],
  ["design", Ruler],
  ["tools", Hammer],
  ["engineering", Cog],
  ["sport", Dumbbell],
  ["health", HeartPulse],
  ["business", BriefcaseBusiness],
  ["chart", ChartNoAxesCombined],
]);

const aliases = new Map(Array.from(icons, ([key, Icon]) => [Icon, key]));
const catalogue = queryOptions({
  queryKey: ["lucide-icons"],
  queryFn: async () => (await import("./icon-library")).library,
  staleTime: Infinity,
});
const emoji = new RegExp("^\\p{RGI_Emoji}$", "v");

type IconProps = { icon?: string; className?: string };

function LibraryIcon({ icon = "", className }: IconProps) {
  const { data } = useQuery(catalogue);
  const Icon = data?.get(icon) ?? Layers;
  return createElement(Icon, { "aria-hidden": true, className });
}

export function SetIcon({ icon = "layers", className }: IconProps) {
  if (emoji.test(icon))
    return (
      <svg aria-hidden className={cn("size-4 shrink-0", className)} viewBox="0 0 24 24">
        <text x="12" y="19" fontSize="20" textAnchor="middle">
          {icon}
        </text>
      </svg>
    );
  const Icon = icons.get(icon || "layers");
  return Icon ? (
    createElement(Icon, { "aria-hidden": true, className })
  ) : (
    <LibraryIcon icon={icon} className={className} />
  );
}

function iconTitle(name: string) {
  return (name[0].toUpperCase() + name.slice(1)).replace(/([a-z0-9])([A-Z])/g, "$1 $2");
}

function IconPicker({ value, choose }: { value: string; choose: (name: string) => void }) {
  const { data, error } = useQuery(catalogue);
  // Keep the selection in the first batch when clearing a search. Moving it
  // on every radio change would reorder the grid under the arrow keys.
  const [pinned, setPinned] = useState(value);
  const [search, setSearch] = useState("");
  const [limit, setLimit] = useState(72);
  const query = search.trim().toLowerCase().replace(/[\s-]/g, "");
  const names = new Set<string>();
  if (!query) {
    if (!icons.has(pinned)) names.add(pinned);
    for (const key of icons.keys()) names.add(key);
  }
  const exact = new Set<string>();
  const prefixes = new Set<string>();
  if (data) {
    for (const [name, Icon] of data) {
      const common = aliases.get(Icon);
      const key = common ?? name;
      const normal = name.toLowerCase();
      if (!query) names.add(key);
      else if (normal === query || common === query) exact.add(key);
      else if (normal.startsWith(query) || common?.startsWith(query)) prefixes.add(key);
      else if (normal.includes(query) || common?.includes(query)) names.add(key);
    }
  }
  const matches = [...exact, ...prefixes, ...names];
  return (
    <FieldSet className="min-w-0 gap-2">
      <FieldLegend variant="label">Icon</FieldLegend>
      <InputGroup>
        <InputGroupAddon>
          <SetIcon icon={value} />
        </InputGroupAddon>
        <InputGroupInput
          aria-label="Find an icon or paste an emoji"
          placeholder="Search icons or paste emoji…"
          value={search}
          autoComplete="off"
          type="search"
          maxLength={64}
          onChange={(e) => {
            const next = e.target.value;
            const pasted = next.trim();
            if (emoji.test(pasted)) {
              setPinned(pasted);
              choose(pasted);
              setSearch("");
            } else {
              setPinned(value);
              setSearch(next);
            }
            setLimit(72);
          }}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.nativeEvent.isComposing) {
              e.preventDefault();
              if (query && matches.length) choose(matches[0]);
            }
          }}
        />
      </InputGroup>
      <div
        key={query}
        className="h-[min(22dvh,10.25rem)] min-h-20 overflow-y-auto overscroll-contain p-1 scroll-fade-4 supports-[animation-timeline:scroll()]:scroll-fade-y"
        onScroll={({ currentTarget: el }) => {
          if (el.scrollHeight - el.scrollTop - el.clientHeight < 100 && matches.length > limit)
            setLimit(limit + 72);
        }}
      >
        {matches.length === 0 && (
          <p className="py-6 text-center text-sm text-muted-foreground">
            {error ? "Couldn’t load icons" : data ? "No icons found" : "Loading icons…"}
          </p>
        )}
        <div className="grid grid-cols-6 gap-1 sm:grid-cols-8">
          {matches.slice(0, limit).map((name) => {
            const Icon = icons.get(name) ?? data?.get(name);
            const title = iconTitle(Icon?.displayName || name);
            return (
              <Tip label={title} key={name}>
                <label className="relative flex h-9 cursor-pointer items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-muted hover:text-foreground has-checked:bg-primary has-checked:text-primary-foreground has-focus-visible:ring-2 has-focus-visible:ring-ring has-focus-visible:ring-offset-2">
                  <input
                    type="radio"
                    name="icon"
                    className="sr-only"
                    aria-label={title}
                    value={name}
                    checked={value === name}
                    onChange={() => choose(name)}
                  />
                  {Icon ? (
                    createElement(Icon, { "aria-hidden": true, className: "size-4" })
                  ) : (
                    <SetIcon icon={name} />
                  )}
                </label>
              </Tip>
            );
          })}
        </div>
      </div>
    </FieldSet>
  );
}

export function SetDialog({
  set,
  close,
  onCreated,
}: {
  set?: Set;
  close: () => void;
  onCreated?: (id: number) => void;
}) {
  const save = useSaveSet(set?.id);
  const [icon, choose] = useState(set?.icon || "layers");
  return (
    <NameDialog
      title={set ? "Edit Set" : "Create Set"}
      label="Name"
      action={set ? "Save" : "Create"}
      initial={set?.name}
      close={close}
      onSave={async (name) => {
        const saved = await save.mutateAsync({ name, icon });
        onCreated?.(saved.id);
      }}
    >
      <IconPicker value={icon} choose={choose} />
    </NameDialog>
  );
}
