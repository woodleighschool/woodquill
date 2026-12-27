import { useSelector } from "@tanstack/react-store";
import { useVirtualizer } from "@tanstack/react-virtual";
import { Bot, Clock3, List, ListTree, SlidersHorizontal, SquarePen } from "lucide-react";
import {
  type ComponentProps,
  type ReactNode,
  useCallback,
  useLayoutEffect,
  useRef,
  useState,
} from "react";

import { ChatActions } from "@components/layout/chat-actions";
import { SidebarSection } from "@components/layout/sidebar-section";
import { RelativeTime } from "@components/relative-time";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@components/ui/dropdown-menu";
import {
  SidebarGroupAction,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@components/ui/sidebar";
import { Tooltip, TooltipContent, TooltipTrigger } from "@components/ui/tooltip";
import { SetIcon } from "@features/sets/set-icon";
import { useWorkspace, type Destination, type Panel } from "@features/workspace/state";
import type { Set, Summary } from "@lib/api";

function ChatDetails({ chat, set }: { chat: Summary; set: Set }) {
  return (
    <span className="grid min-w-0 gap-1.5 text-left text-xs wrap-anywhere text-muted-foreground">
      <span className="mb-0.5 text-sm font-medium wrap-anywhere text-foreground">{chat.title}</span>
      <span className="flex items-center gap-2">
        <SetIcon icon={set.icon} className="size-3.5 shrink-0" />
        {set.name}
      </span>
      {chat.assistant_id && (
        <span className="flex items-center gap-2">
          <Bot className="size-3.5 shrink-0" />
          {chat.assistant_name}
        </span>
      )}
      <span className="flex items-center gap-2">
        <Clock3 className="size-3.5 shrink-0" />
        <RelativeTime value={chat.updated_at} />
      </span>
    </span>
  );
}

function byAssistant(chats: Summary[]) {
  const groups = new Map<string, Summary[]>();
  for (const chat of chats) {
    const key = chat.set_id + "/" + (chat.assistant_id ?? chat.assistant_name);
    const group = groups.get(key);
    if (group) group.push(chat);
    else groups.set(key, [chat]);
  }
  return Array.from(groups.values());
}

export function SidebarChats({
  pinned = false,
  newChat,
  open,
  select,
}: {
  pinned?: boolean;
  newChat?: () => void;
  open: (panel: Panel) => void;
  select: (place: Destination) => void;
}) {
  const { preferences, recent, workspace, chat: active } = useWorkspace();
  const { isMobile } = useSidebar();
  const byAssistantView = useSelector(preferences, (p) => p.grouped);
  const sets = new Map(workspace.sets.map((set) => [set.id, set]));
  const chats = recent.filter((c) => !!c.pinned_at === pinned && sets.has(c.set_id));
  if (!chats.length) return null;

  function row(chat: Summary, props?: ComponentProps<"li">) {
    const set = sets.get(chat.set_id);
    if (!set) return null;
    const details = <ChatDetails chat={chat} set={set} />;
    return (
      <SidebarMenuItem key={chat.id} {...props}>
        <Tooltip disabled={isMobile}>
          <TooltipTrigger
            delay={350}
            render={
              <SidebarMenuButton
                isActive={active?.id === chat.id}
                onClick={() => select({ set: chat.set_id, chat: chat.id })}
              />
            }
          >
            <span>{chat.title}</span>
          </TooltipTrigger>
          <TooltipContent
            side="right"
            sideOffset={12}
            className="block max-w-72 rounded-xl bg-popover p-3 text-popover-foreground shadow-md ring-1 ring-foreground/10 [&>div:last-child]:hidden [&>svg]:hidden"
          >
            {details}
          </TooltipContent>
        </Tooltip>
        <ChatActions chat={chat} show={open} details={details} />
      </SidebarMenuItem>
    );
  }

  const compose = newChat && (
    <SidebarGroupAction aria-label="New Chat" title="New Chat" onClick={newChat}>
      <SquarePen />
    </SidebarGroupAction>
  );
  if (pinned) {
    chats.sort((a, b) => Date.parse(b.pinned_at!) - Date.parse(a.pinned_at!));
    return (
      <SidebarSection title="Pinned" actions={compose}>
        <ChatList label="Pinned chats" chats={chats} render={row} />
      </SidebarSection>
    );
  }
  const groupedChats = byAssistant(chats);
  const grouped = byAssistantView && groupedChats.length > 1;
  const groups = grouped ? groupedChats : [chats];
  return (
    <SidebarSection
      title="Recents"
      actions={
        <>
          {groupedChats.length > 1 && (
            <DropdownMenu>
              <DropdownMenuTrigger
                render={<SidebarGroupAction aria-label="View Options" title="View Options" />}
              >
                <SlidersHorizontal />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="w-44">
                <DropdownMenuRadioGroup
                  value={grouped ? "assistant" : "recent"}
                  onValueChange={(view) => {
                    preferences.setState((p) => ({ ...p, grouped: view === "assistant" }));
                  }}
                >
                  <DropdownMenuRadioItem closeOnClick value="recent">
                    <List />
                    Most Recent
                  </DropdownMenuRadioItem>
                  <DropdownMenuRadioItem closeOnClick value="assistant">
                    <ListTree />
                    By Assistant
                  </DropdownMenuRadioItem>
                </DropdownMenuRadioGroup>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
          {compose}
        </>
      }
    >
      {groups.map((group) => {
        const first = group[0];
        const title = first.assistant_name;
        const label =
          first.assistant_id &&
          groups.some(([c]) => c.set_id !== first.set_id && c.assistant_name === title)
            ? title + " · " + sets.get(first.set_id)?.name
            : title;
        return (
          <div
            key={
              grouped ? first.set_id + "/" + (first.assistant_id ?? first.assistant_name) : "recent"
            }
          >
            {grouped && (
              <SidebarGroupLabel className="mt-1">
                <span className="truncate">{label}</span>
              </SidebarGroupLabel>
            )}
            <ChatList label={grouped ? label : "Recent chats"} chats={group} render={row} />
          </div>
        );
      })}
    </SidebarSection>
  );
}

interface ChatListProps {
  label: string;
  chats: Summary[];
  render: (chat: Summary, props?: ComponentProps<"li">) => ReactNode;
}

function ChatList(props: ChatListProps) {
  if (props.chats.length > 100) return <VirtualChatList {...props} />;
  return (
    <SidebarMenu aria-label={props.label} className="gap-0.5">
      {props.chats.map((chat) => props.render(chat))}
    </SidebarMenu>
  );
}

function VirtualChatList({ label, chats, render }: ChatListProps) {
  "use no memo";

  const list = useRef<HTMLUListElement>(null);
  const [layout, setLayout] = useState({ margin: 0, height: 32, gap: 2 });
  const getItemKey = useCallback((index: number) => chats[index].id, [chats]);
  // oxlint-disable-next-line react/incompatible-library -- Read this mutable virtualizer only in this unmemoized component.
  const virtual = useVirtualizer({
    count: chats.length,
    getScrollElement: () => list.current?.closest<HTMLElement>('[data-sidebar="content"]') ?? null,
    getItemKey,
    estimateSize: () => layout.height,
    gap: layout.gap,
    scrollMargin: layout.margin,
    overscan: 8,
  });

  // Pinned, Sets and Recents scroll together. Expanding any section above
  // this list changes its offset inside that shared scroll container.
  useLayoutEffect(() => {
    const menu = list.current;
    const scroller = menu?.closest<HTMLElement>('[data-sidebar="content"]');
    if (!menu || !scroller) return undefined;
    const measure = () => {
      const margin =
        menu.getBoundingClientRect().top -
        scroller.getBoundingClientRect().top +
        scroller.scrollTop;
      // Shadcn uses rem units for both the row height and the gap.
      const height = menu.firstElementChild?.getBoundingClientRect().height;
      const gap = Number.parseFloat(getComputedStyle(menu).rowGap);
      setLayout((current) => {
        const rowHeight = height || current.height;
        if (current.margin === margin && current.height === rowHeight && current.gap === gap)
          return current;
        return { margin, height: rowHeight, gap };
      });
    };
    measure();
    const observer = new ResizeObserver(measure);
    for (const section of scroller.children) observer.observe(section);
    return () => observer.disconnect();
  }, [chats]);

  return (
    <SidebarMenu
      ref={list}
      aria-label={label}
      className="relative gap-0.5"
      style={{ height: virtual.getTotalSize() }}
    >
      {virtual.getVirtualItems().map((item) =>
        render(chats[item.index], {
          "aria-setsize": chats.length,
          "aria-posinset": item.index + 1,
          className: "absolute top-0 left-0 w-full",
          style: { transform: `translateY(${item.start - layout.margin}px)` },
        }),
      )}
    </SidebarMenu>
  );
}
