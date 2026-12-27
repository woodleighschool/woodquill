import type { QueryClient } from "@tanstack/react-query";

import { clearDrafts } from "@features/chat/drafts";

let redirecting = false;

export function expireSession(
  queryClient: QueryClient,
  path: string,
  navigateToLogin: () => Promise<void>,
): void {
  if (path === "/login" || redirecting) return;

  redirecting = true;
  clearDrafts();
  queryClient.clear();
  void navigateToLogin().finally(() => {
    redirecting = false;
  });
}
