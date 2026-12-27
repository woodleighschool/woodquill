import { BookOpen, Pencil, SquarePen } from "lucide-react";

import { ChatActions } from "@components/layout/chat-actions";
import { Button } from "@components/ui/button";
import {
  Combobox,
  ComboboxCollection,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxGroup,
  ComboboxInput,
  ComboboxItem,
  ComboboxLabel,
  ComboboxList,
  ComboboxTrigger,
} from "@components/ui/combobox";
import { SetIcon } from "@features/sets/set-icon";
import { useWorkspace } from "@features/workspace/state";
import type { AssistantSummary } from "@lib/api";
import { countLabel } from "@lib/utils";

type Choice = AssistantSummary & { set: number; setName: string };

function AssistantSwitcher() {
  const { set, chat, assistant, assistantSets, switchAssistant } = useWorkspace();
  const title = chat?.assistant_name ?? assistant?.name ?? set?.name ?? "Woodquill";
  const context = set && (assistant || chat) && (
    <span className="block truncate text-xs font-normal text-muted-foreground">{set.name}</span>
  );
  const groups = assistantSets
    .toSorted((a, b) => Number(b.id === set?.id) - Number(a.id === set?.id))
    .map((s) => ({
      id: s.id,
      icon: s.icon,
      label: s.name,
      items: s.assistants.map((a) => ({ ...a, set: s.id, setName: s.name })),
    }));
  const current = groups.find((g) => g.id === set?.id)?.items.find((a) => a.id === assistant?.id);
  if (!groups.length || (groups.length === 1 && groups[0].items.length === 1 && current)) {
    return (
      <h2 className="truncate text-sm font-semibold sm:text-base">
        {title}
        {context}
      </h2>
    );
  }
  return (
    <Combobox
      items={groups}
      itemToStringLabel={(a: Choice) => [a.name, a.description, a.setName].join(" ")}
      value={current ?? null}
      onValueChange={(a) => {
        if (a) switchAssistant({ set: a.set, assistant: a.id });
      }}
      autoHighlight
    >
      <ComboboxTrigger
        render={
          <Button
            variant="ghost"
            className="-ml-1.5 h-11 max-w-full justify-start px-1.5 text-left font-semibold sm:text-base"
            aria-label="Switch Assistant"
          />
        }
      >
        <span className="grid min-w-0 gap-0.5">
          <span className="truncate leading-5">{title}</span>
          {context}
        </span>
      </ComboboxTrigger>
      <ComboboxContent className="w-96 max-w-[calc(100vw-2rem)] min-w-0 p-1.5">
        <ComboboxInput
          showTrigger={false}
          placeholder="Find an assistant…"
          aria-label="Find an assistant"
        />
        <ComboboxEmpty>No matching assistants.</ComboboxEmpty>
        <ComboboxList className="mt-2 max-h-[min(24rem,calc(var(--available-height)-3.75rem))] p-0">
          {(group: (typeof groups)[number]) => (
            <ComboboxGroup key={group.id} items={group.items}>
              {groups.length > 1 && (
                <ComboboxLabel className="flex items-center gap-2">
                  <SetIcon icon={group.icon} className="size-3.5" />
                  {group.label}
                </ComboboxLabel>
              )}
              <ComboboxCollection>
                {(a: Choice) => (
                  <ComboboxItem key={a.id} value={a} className="items-start gap-2.5 py-2 pr-8 pl-2">
                    <span className="grid min-w-0 flex-1 gap-0.5">
                      <span className="truncate font-medium">{a.name}</span>
                      {a.description && (
                        <span className="line-clamp-2 text-xs text-muted-foreground">
                          {a.description}
                        </span>
                      )}
                    </span>
                  </ComboboxItem>
                )}
              </ComboboxCollection>
            </ComboboxGroup>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
}

export function ChatToolbar() {
  const { set, chat, assistant, sources, setPanel, go, fresh } = useWorkspace();
  return (
    <>
      {set && (
        <SetIcon
          icon={set.icon}
          className="mr-1 hidden size-5 shrink-0 text-muted-foreground sm:block"
        />
      )}
      <div className="min-w-0 flex-1">
        <AssistantSwitcher />
      </div>
      {!!sources.length && (
        <Button
          variant="ghost"
          className="gap-2 text-muted-foreground"
          aria-label={countLabel(sources.length, "source")}
          onClick={() => setPanel("sources")}
        >
          <BookOpen />
          <span className="hidden sm:block">{countLabel(sources.length, "source")}</span>
          <span className="sm:hidden">{sources.length}</span>
        </Button>
      )}
      {set?.manager && assistant && (
        <Button
          variant="outline"
          aria-label="Edit Assistant"
          className="gap-2"
          onClick={() => go({ set: set.id, assistant: assistant.id, edit: true })}
        >
          <Pencil />
          <span className="hidden sm:block">Edit</span>
        </Button>
      )}
      {chat && (
        <Button
          size="icon"
          variant="ghost"
          aria-label="New Chat"
          onClick={fresh}
          className="md:hidden"
        >
          <SquarePen />
        </Button>
      )}
      {chat && <ChatActions chat={chat} show={setPanel} />}
    </>
  );
}
