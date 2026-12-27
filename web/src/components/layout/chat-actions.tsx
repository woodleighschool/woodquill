import { Ellipsis, Pencil, Pin, PinOff, Trash2 } from "lucide-react";

import { Button } from "@components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@components/ui/dropdown-menu";
import { SidebarMenuAction, useSidebar } from "@components/ui/sidebar";
import { usePinChat } from "@features/chat/queries";
import type { Panel } from "@features/workspace/state";
import type { Summary } from "@lib/api";

export function ChatActions({
  chat,
  show,
  details,
}: {
  chat: Summary;
  show: (panel: Panel) => void;
  details?: React.ReactNode;
}) {
  const label = "Options for " + chat.title;
  const { isMobile } = useSidebar();
  const pin = usePinChat();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          details ? (
            <SidebarMenuAction
              showOnHover
              aria-label={label}
              className="pointer-coarse:opacity-100"
            />
          ) : (
            <Button aria-label={label} variant="ghost" size="icon" />
          )
        }
      >
        <Ellipsis />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className={isMobile && details ? "w-64" : "w-40"}>
        {isMobile && details && (
          <>
            <div className="px-2 py-1.5">{details}</div>
            <DropdownMenuSeparator />
          </>
        )}
        <DropdownMenuItem disabled={pin.isPending} onClick={() => pin.mutate(chat)}>
          {chat.pinned_at ? <PinOff /> : <Pin />}
          {chat.pinned_at ? "Unpin" : "Pin"}
        </DropdownMenuItem>
        <DropdownMenuItem onClick={() => show({ action: "rename", chat })}>
          <Pencil />
          Rename
        </DropdownMenuItem>
        <DropdownMenuItem variant="destructive" onClick={() => show({ action: "delete", chat })}>
          <Trash2 />
          Delete
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
