import { Outlet, useRouter } from "@tanstack/react-router";
import { useEffect, useRef } from "react";

import { AppTopbar } from "@components/layout/app-topbar";
import { ResizableSidebar } from "@components/layout/resizable-sidebar";
import { SidebarInset } from "@components/ui/sidebar";
import { WorkspaceProvider } from "@features/workspace/provider";

export function AppLayout() {
  const router = useRouter();
  const content = useRef<HTMLDivElement>(null);

  // The router resets window scroll on navigation, but pages scroll in this container.
  useEffect(
    () =>
      router.subscribe("onRendered", ({ pathChanged }) => {
        if (pathChanged) content.current?.scrollTo({ top: 0 });
      }),
    [router],
  );

  return (
    <WorkspaceProvider>
      <ResizableSidebar>
        <SidebarInset className="h-svh min-h-0 w-auto min-w-0 overflow-clip">
          <AppTopbar />
          <div
            ref={content}
            className="min-h-0 min-w-0 flex-1 overflow-y-auto overscroll-y-contain"
          >
            <Outlet />
          </div>
        </SidebarInset>
      </ResizableSidebar>
    </WorkspaceProvider>
  );
}
