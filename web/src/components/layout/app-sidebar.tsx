import {
  ChevronRight,
  Ellipsis,
  ChevronsUpDown,
  FolderOpen,
  Search,
  LogOut,
  MessagesSquare,
  Plus,
  Settings2,
  SquarePen,
  User as UserIcon,
} from "lucide-react";
import { useEffect, useEffectEvent, useState } from "react";

import { SidebarChats } from "@components/layout/sidebar-chats";
import { SidebarPanel, SidebarSection, useDisclosure } from "@components/layout/sidebar-section";
import { Link } from "@components/link";
import { Logo } from "@components/logo";
import { Pending } from "@components/pending";
import { Avatar, AvatarFallback } from "@components/ui/avatar";
import { Collapsible, CollapsibleTrigger } from "@components/ui/collapsible";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@components/ui/dropdown-menu";
import { Kbd, KbdGroup } from "@components/ui/kbd";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroupAction,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubItem,
  SidebarMenuSubButton,
  useSidebar,
} from "@components/ui/sidebar";
import { Spinner } from "@components/ui/spinner";
import { useLogout } from "@features/authn/queries";
import { SetIcon } from "@features/sets/set-icon";
import { useWorkspace, type Destination, type Panel } from "@features/workspace/state";
import type { Set } from "@lib/api";
import { runtime } from "@lib/runtime";

export function AppSidebar() {
  const { workspace, fresh, isChat, user, go, setPanel, assistantSets } = useWorkspace();
  const { setOpenMobile } = useSidebar();
  function open(panel: Panel) {
    setOpenMobile(false);
    setPanel(panel);
  }
  function select(place: Destination) {
    setOpenMobile(false);
    go(place);
  }
  function newChat() {
    setOpenMobile(false);
    fresh();
  }

  const search = useEffectEvent((event: KeyboardEvent) => {
    if (
      event.defaultPrevented ||
      event.isComposing ||
      event.key.toLowerCase() !== "k" ||
      !(event.metaKey || event.ctrlKey) ||
      event.altKey ||
      event.shiftKey
    )
      return;
    event.preventDefault();
    if (!document.querySelector('[role="dialog"],[role="alertdialog"]')) open("search");
  });
  useEffect(() => {
    const keydown = (event: KeyboardEvent) => search(event);
    window.addEventListener("keydown", keydown);
    return () => window.removeEventListener("keydown", keydown);
  }, []);
  const chatActions = { newChat: assistantSets.length > 0 ? newChat : undefined, open, select };
  return (
    <Sidebar variant="floating" collapsible="icon">
      <SidebarHeader>
        <SidebarBrand />
        <SidebarMenu>
          {assistantSets.length > 0 && (
            <SidebarMenuItem>
              <SidebarMenuButton tooltip="New Chat" onClick={newChat}>
                <SquarePen />
                <span>New Chat</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          )}
          <SidebarMenuItem>
            <SidebarMenuButton
              tooltip="Search Chats"
              aria-keyshortcuts="Meta+K Control+K"
              aria-label="Search Chats"
              onClick={() => open("search")}
            >
              <Search />
              <span>Search Chats</span>
              <KbdGroup
                aria-hidden
                className="ml-auto group-data-[collapsible=icon]:hidden max-md:hidden pointer-coarse:hidden"
              >
                <Kbd>{/Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl"}</Kbd>
                <Kbd>K</Kbd>
              </KbdGroup>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent className="scroll-fade-b overscroll-y-contain scroll-fade-b-9 not-supports-[animation-timeline:scroll()]:pb-9">
        <SidebarChats pinned {...chatActions} />
        {(workspace.sets.length > 0 || workspace.can_create) && (
          <SidebarSection
            title="Sets"
            actions={
              workspace.can_create && (
                <SidebarGroupAction
                  aria-label="Create Set"
                  title="Create Set"
                  onClick={() => open("new-set")}
                >
                  <Plus />
                </SidebarGroupAction>
              )
            }
          >
            <SidebarMenu aria-label="Sets" className="gap-0.5">
              {workspace.sets.map((item) => (
                <SidebarSet key={item.id} item={item} open={open} select={select} />
              ))}
            </SidebarMenu>
          </SidebarSection>
        )}
        <SidebarChats {...chatActions} />
      </SidebarContent>
      <SidebarFooter>
        {user.admin && (
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                tooltip="Message Review"
                isActive={!isChat}
                render={<Link to="/admin/messages" />}
                onClick={() => setOpenMobile(false)}
              >
                <MessagesSquare />
                <span>Message Review</span>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        )}
        <SidebarUserMenu />
      </SidebarFooter>
    </Sidebar>
  );
}

function SidebarBrand() {
  const { setOpenMobile } = useSidebar();
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <SidebarMenuButton
          size="lg"
          render={<Link to="/chat" />}
          onClick={() => setOpenMobile(false)}
        >
          <Logo className="size-8" />
          <div className="grid min-w-0 flex-1 gap-0.5 text-left text-sm/tight">
            <span className="truncate font-semibold">{runtime.name}</span>
            <span className="truncate text-xs text-muted-foreground">v{runtime.version}</span>
          </div>
        </SidebarMenuButton>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}

function SidebarSet({
  item,
  open,
  select,
}: {
  item: Set;
  open: (panel: Panel) => void;
  select: (place: Destination) => void;
}) {
  const { set, assistant, chat, isChat, switchAssistant } = useWorkspace();
  const { setOpenMobile } = useSidebar();
  const [initiallyOpen] = useState(item.id === set?.id);
  const disclosure = useDisclosure("set-" + item.id, initiallyOpen);
  const selected = isChat && !chat && item.id === set?.id;
  const name = (
    <>
      <SetIcon icon={item.icon} />
      <span className="truncate">{item.name}</span>
    </>
  );
  return (
    <Collapsible {...disclosure} className="group/set" render={<SidebarMenuItem />}>
      {item.assistants.length > 0 ? (
        <CollapsibleTrigger
          render={<SidebarMenuButton isActive={selected && !disclosure.open} title={item.name} />}
        >
          {name}
          <ChevronRight className="ml-auto transition-transform duration-200 group-data-open/set:rotate-90 motion-reduce:transition-none" />
        </CollapsibleTrigger>
      ) : (
        <SidebarMenuButton isActive={selected} onClick={() => select({ set: item.id })}>
          {name}
        </SidebarMenuButton>
      )}
      {item.manager && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <SidebarMenuAction
                showOnHover
                aria-label={"Options for " + item.name}
                className="pointer-coarse:opacity-100"
              />
            }
          >
            <Ellipsis />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="start" className="w-48">
            <DropdownMenuItem onClick={() => open({ action: "new-assistant", setId: item.id })}>
              <Plus />
              Add Assistant
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => open({ action: "resources", setId: item.id })}>
              <FolderOpen />
              Resources
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => open({ action: "manage", setId: item.id })}>
              <Settings2 />
              Manage Set
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {item.assistants.length > 0 && (
        <SidebarPanel>
          <SidebarMenuSub aria-label={item.name} className="gap-0.5">
            {item.assistants.map((a) => (
              <SidebarMenuSubItem key={a.id}>
                <SidebarMenuSubButton
                  render={<button type="button" aria-label={a.name} />}
                  className="h-8 w-full"
                  isActive={selected && assistant?.id === a.id}
                  title={a.name}
                  onClick={() => {
                    const target = { set: item.id, assistant: a.id };
                    if (chat) select(target);
                    else {
                      setOpenMobile(false);
                      switchAssistant(target);
                    }
                  }}
                >
                  <span>{a.name}</span>
                </SidebarMenuSubButton>
              </SidebarMenuSubItem>
            ))}
          </SidebarMenuSub>
        </SidebarPanel>
      )}
    </Collapsible>
  );
}

function SidebarUserMenu() {
  const { isMobile } = useSidebar();
  const { user, workspace } = useWorkspace();
  const logout = useLogout();
  const role = user.admin ? "Administrator" : workspace.can_create ? "Manager" : "Member";
  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <SidebarMenuButton
                size="lg"
                className="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
              />
            }
          >
            <SidebarUserAvatar />
            <div className="grid flex-1 text-left text-sm/tight">
              <span className="truncate font-medium">{user.name}</span>
              <span className="truncate text-xs text-muted-foreground">{role}</span>
            </div>
            <ChevronsUpDown className="ml-auto" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className="w-(--anchor-width) min-w-56 rounded-lg"
            side={isMobile ? "bottom" : "right"}
            align="end"
            sideOffset={4}
          >
            <DropdownMenuGroup>
              <DropdownMenuLabel className="p-0 font-normal">
                <div className="flex items-center gap-2 px-1 py-1.5 text-left text-sm">
                  <SidebarUserAvatar />
                  <div className="grid flex-1 text-left text-sm/tight">
                    <span className="truncate font-medium">{user.name}</span>
                    <span className="truncate text-xs text-muted-foreground">{role}</span>
                  </div>
                </div>
              </DropdownMenuLabel>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <Pending
                isPending={logout.isPending}
                render={<DropdownMenuItem onClick={() => logout.mutate()} />}
              >
                {logout.isPending ? <Spinner /> : <LogOut />}
                Sign Out
              </Pending>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  );
}
function SidebarUserAvatar() {
  return (
    <Avatar className="rounded-lg">
      <AvatarFallback className="rounded-lg">
        <UserIcon className="size-4" />
      </AvatarFallback>
    </Avatar>
  );
}
