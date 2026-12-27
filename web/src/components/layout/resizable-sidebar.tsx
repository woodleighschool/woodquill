import { useSelector } from "@tanstack/react-store";
import { useState, type CSSProperties, type ReactNode } from "react";

import { AppSidebar } from "@components/layout/app-sidebar";
import { Separator } from "@components/ui/separator";
import { SidebarProvider } from "@components/ui/sidebar";
import { sidebarWidth } from "@features/workspace/preferences";
import { useWorkspace } from "@features/workspace/state";

function clamp(px: number) {
  return Math.max(
    sidebarWidth.min,
    Math.min(Math.round(px), sidebarWidth.max, Math.floor(window.innerWidth * 0.48)),
  );
}

export function ResizableSidebar({ children }: { children: ReactNode }) {
  const { preferences } = useWorkspace();
  const open = useSelector(preferences, (p) => p.open);
  const width = useSelector(preferences, (p) => p.width);
  const [drag, setDrag] = useState<{ offset: number; width: number }>();
  function save(px: number) {
    preferences.setState((p) => ({ ...p, width: clamp(px) }));
  }
  const style: CSSProperties & { "--sidebar-width": string } = {
    "--sidebar-width": `min(48vw, ${drag?.width ?? width}px)`,
  };
  return (
    <SidebarProvider
      open={open}
      onOpenChange={(value) => preferences.setState((p) => ({ ...p, open: value }))}
      style={style}
      className={
        drag &&
        "cursor-col-resize select-none **:data-[slot=sidebar-container]:transition-none **:data-[slot=sidebar-gap]:transition-none"
      }
    >
      <AppSidebar />
      <Separator
        orientation="vertical"
        tabIndex={0}
        aria-label="Resize sidebar"
        aria-valuemin={sidebarWidth.min}
        aria-valuemax={sidebarWidth.max}
        aria-valuenow={drag?.width ?? width}
        className="relative z-20 -ml-3 hidden cursor-col-resize touch-none bg-transparent outline-none peer-data-[state=collapsed]:hidden after:absolute after:inset-y-3 after:left-1/2 after:w-0.5 after:rounded-full after:transition-colors hover:after:bg-foreground/25 focus-visible:after:bg-ring md:block data-vertical:w-3"
        onPointerDown={(event) => {
          if (event.button !== 0 || !event.isPrimary) return;
          event.currentTarget.setPointerCapture(event.pointerId);
          const edge = event.currentTarget.getBoundingClientRect().right;
          setDrag({ offset: edge - event.clientX, width: edge });
        }}
        onPointerMove={(event) => {
          if (drag && event.currentTarget.hasPointerCapture(event.pointerId)) {
            setDrag({ ...drag, width: clamp(event.clientX + drag.offset) });
          }
        }}
        onPointerUp={(event) => {
          if (drag && event.currentTarget.hasPointerCapture(event.pointerId))
            save(event.clientX + drag.offset);
        }}
        onLostPointerCapture={() => setDrag(undefined)}
        onDoubleClick={() => save(sidebarWidth.initial)}
        onKeyDown={(event) => {
          if (event.key === "ArrowLeft") save(clamp(width) - 16);
          else if (event.key === "ArrowRight") save(clamp(width) + 16);
          else if (event.key === "Home") save(sidebarWidth.min);
          else if (event.key === "End") save(sidebarWidth.max);
          else if (event.key === "Enter") save(sidebarWidth.initial);
          else if (event.key === "Escape") setDrag(undefined);
          else return;
          event.preventDefault();
        }}
      />
      {children}
    </SidebarProvider>
  );
}
