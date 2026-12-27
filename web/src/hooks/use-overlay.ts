import { useEffect, useState } from "react";

// The caller mounts the panel on demand. Give Base UI both open states
// and keep the panel mounted until its closing transition has finished.
export function useOverlay(onClosed: () => void) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const frame = requestAnimationFrame(() => setOpen(true));
    return () => cancelAnimationFrame(frame);
  }, []);
  return {
    open,
    onOpenChange: setOpen,
    onOpenChangeComplete(visible: boolean) {
      if (!visible) onClosed();
    },
  };
}
