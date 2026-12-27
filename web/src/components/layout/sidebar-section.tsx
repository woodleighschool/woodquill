import { useSelector } from "@tanstack/react-store";
import { ChevronRight } from "lucide-react";
import type { ReactNode } from "react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@components/ui/collapsible";
import { SidebarGroup, SidebarGroupLabel } from "@components/ui/sidebar";
import { useWorkspace } from "@features/workspace/state";
import { cn } from "@lib/utils";

const reveal =
  "opacity-0 group-hover/heading:opacity-100 group-has-focus-visible/heading:opacity-100 max-md:opacity-100 pointer-coarse:opacity-100";

export function useDisclosure(key: string, initial = true) {
  const { preferences } = useWorkspace();
  const open = useSelector(preferences, (p) => p.expanded[key] ?? initial);
  return {
    open,
    onOpenChange: (value: boolean) => {
      preferences.setState((p) => ({ ...p, expanded: { ...p.expanded, [key]: value } }));
    },
  };
}

export function SidebarPanel({ children }: { children: ReactNode }) {
  return (
    <CollapsibleContent className="h-(--collapsible-panel-height) overflow-hidden opacity-100 transition-[height,opacity] duration-200 ease-out data-ending-style:h-0 data-ending-style:opacity-0 data-starting-style:h-0 data-starting-style:opacity-0 motion-reduce:transition-none">
      {children}
    </CollapsibleContent>
  );
}

export function SidebarSection({
  title,
  actions,
  children,
}: {
  title: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const disclosure = useDisclosure(title);
  return (
    <Collapsible
      {...disclosure}
      render={<SidebarGroup className="group-data-[collapsible=icon]:hidden" />}
    >
      <div className="group/heading flex h-8 items-center">
        <SidebarGroupLabel
          className="group/label min-w-0 flex-1 gap-1 hover:text-sidebar-foreground"
          render={<CollapsibleTrigger />}
        >
          {title}
          <ChevronRight
            className={cn(
              "size-3.5! transition-[transform,opacity] group-aria-expanded/label:rotate-90 motion-reduce:transition-none",
              disclosure.open && reveal,
            )}
          />
        </SidebarGroupLabel>
        {actions && (
          <div
            className={cn(
              "flex items-center gap-1 pr-0.5 transition-opacity has-aria-expanded:opacity-100 *:data-[sidebar=group-action]:static *:data-[sidebar=group-action]:size-7 *:data-[sidebar=group-action]:after:hidden motion-reduce:transition-none",
              reveal,
            )}
          >
            {actions}
          </div>
        )}
      </div>
      <SidebarPanel>{children}</SidebarPanel>
    </Collapsible>
  );
}
