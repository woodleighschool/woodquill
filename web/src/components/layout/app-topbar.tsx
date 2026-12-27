import type { ReactNode } from "react";

import { AppBreadcrumbs } from "@components/layout/app-breadcrumbs";
import { Separator } from "@components/ui/separator";
import { SidebarTrigger } from "@components/ui/sidebar";
import { useWorkspace } from "@features/workspace/state";

export function AppTopbar() {
  const { isChat } = useWorkspace();
  if (isChat) return null;
  return (
    <Topbar>
      <AppBreadcrumbs />
    </Topbar>
  );
}

export function Topbar({ children }: { children: ReactNode }) {
  return (
    <header className="flex h-16 shrink-0 items-center gap-2 border-b">
      <div className="flex w-full min-w-0 items-center gap-2 px-3 sm:px-4">
        <SidebarTrigger className="-ml-1" />
        <Separator
          orientation="vertical"
          className="sm:mr-2 data-vertical:h-4 data-vertical:self-auto"
        />
        {children}
      </div>
    </header>
  );
}
