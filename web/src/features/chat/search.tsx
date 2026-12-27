import { Search } from "lucide-react";
import { useState } from "react";

import { Failure } from "@components/common";
import { RelativeTime } from "@components/relative-time";
import { Combobox, ComboboxInput, ComboboxItem, ComboboxList } from "@components/ui/combobox";
import { Dialog, DialogContent, DialogTitle } from "@components/ui/dialog";
import { InputGroupAddon } from "@components/ui/input-group";
import { Skeleton } from "@components/ui/skeleton";
import { Excerpt } from "@features/chat/excerpt";
import { useChatSearch } from "@features/chat/queries";
import { SetIcon } from "@features/sets/set-icon";
import { useWorkspace } from "@features/workspace/state";
import { useDebouncedCallback } from "@hooks/use-debounced-callback";
import { useOverlay } from "@hooks/use-overlay";
import type { SearchResult } from "@lib/api";

export function ChatSearch() {
  const { close, go, recent, workspace } = useWorkspace();
  const dialog = useOverlay(close);
  const [value, setValue] = useState("");
  const [query, setQuery] = useState("");
  const debounce = useDebouncedCallback(setQuery, 180);
  const text = value.trim();
  const matches = useChatSearch(query, text === query);
  const waiting = text && (text !== query || matches.isPending);
  const results: SearchResult[] = text
    ? waiting
      ? []
      : (matches.data ?? [])
    : recent.slice(0, 10).map((c) => ({ chat_id: c.id }));
  const chats = new Map(recent.map((c) => [c.id, c]));
  const items = results.flatMap((hit) => {
    const chat = chats.get(hit.chat_id);
    return chat ? [{ ...hit, chat }] : [];
  });

  return (
    <Dialog {...dialog}>
      <DialogContent
        className="top-[clamp(1rem,14dvh,8rem)] translate-y-0 gap-3 p-3 sm:max-w-xl"
        showCloseButton={false}
      >
        <DialogTitle className="sr-only">Search Chats</DialogTitle>
        <Combobox<(typeof items)[number]>
          inline
          autoHighlight
          filter={null}
          items={items}
          itemToStringLabel={(item) => item.chat.title}
          itemToStringValue={(item) => item.chat.id}
          onInputValueChange={(next) => {
            setValue(next);
            debounce.run(next.trim());
          }}
          onValueChange={(hit) => {
            if (hit) go({ set: hit.chat.set_id, chat: hit.chat.id, turn: hit.turn_id });
          }}
        >
          <ComboboxInput
            aria-label="Search Chats"
            placeholder="Search chats…"
            showTrigger={false}
            maxLength={150}
            autoComplete="off"
            showClear
            className="h-11"
          >
            <InputGroupAddon>
              <Search />
            </InputGroupAddon>
          </ComboboxInput>
          <div className="min-w-0">
            {waiting ? (
              <output aria-label="Searching" className="grid gap-4 p-3">
                {[0, 1, 2].map((n) => (
                  <div key={n} className="grid gap-2">
                    <Skeleton className="h-4 w-2/3" />
                    <Skeleton className="h-3 w-1/3" />
                  </div>
                ))}
              </output>
            ) : matches.error && text ? (
              <Failure error={matches.error} />
            ) : !items.length ? (
              <output className="block py-10 text-center text-muted-foreground">
                {text ? "No chats found" : "No recent chats"}
              </output>
            ) : (
              !text && (
                <p className="px-2 pb-1 text-xs font-medium text-muted-foreground">Recents</p>
              )
            )}
            <ComboboxList className="max-h-[min(55dvh,28rem)] p-0">
              {(item: (typeof items)[number]) => {
                const set = workspace.sets.find((s) => s.id === item.chat.set_id);
                return (
                  <ComboboxItem value={item} key={item.chat.id} className="items-start gap-3 p-2.5">
                    <SetIcon icon={set?.icon} className="mt-0.5 text-muted-foreground" />
                    <div className="grid min-w-0 flex-1 gap-0.5">
                      <div className="flex min-w-0 items-center gap-2">
                        <span className="min-w-0 flex-1 truncate font-medium">
                          {item.chat.title}
                        </span>
                        <RelativeTime
                          className="hidden shrink-0 text-xs text-muted-foreground sm:block"
                          value={item.chat.updated_at}
                        />
                      </div>
                      <span className="truncate text-xs text-muted-foreground">
                        {set?.name} · {item.chat.assistant_name}
                      </span>
                      {item.excerpt && (
                        <span className="mt-1 line-clamp-2 text-[13px]/5 wrap-anywhere text-muted-foreground">
                          <Excerpt text={item.excerpt.replace(/^…\S{1,18}\s+/, "…")} query={text} />
                        </span>
                      )}
                    </div>
                  </ComboboxItem>
                );
              }}
            </ComboboxList>
          </div>
        </Combobox>
      </DialogContent>
    </Dialog>
  );
}
