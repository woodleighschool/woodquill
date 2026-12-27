import { createFileRoute, redirect } from "@tanstack/react-router";

import { ChatPage } from "@features/chat/page";
import { chatsQuery } from "@features/chat/queries";
import { workspaceQuery } from "@features/sets/queries";
import { chatSearch, initialSet } from "@features/workspace/state";

export const Route = createFileRoute("/_authenticated/chat")({
  validateSearch: chatSearch,
  beforeLoad: async ({ context, search }) => {
    if (search.chat || search.assistant || search.edit) return;
    // Resolve a new chat once. A recents refresh must never redirect a draft.
    const [workspace, recent] = await Promise.all([
      context.queryClient.query(workspaceQuery),
      context.queryClient.query(chatsQuery),
    ]);
    const last = search.set ? undefined : recent[0];
    const set = search.set
      ? workspace.sets.find((s) => s.id === search.set)
      : initialSet(workspace, last);
    if (!set) return;
    const previous = set.id === last?.set_id ? last.assistant_id : undefined;
    const assistant = set.assistants.find((a) => a.id === previous) ?? set.assistants[0];
    if (search.set && !assistant) return;
    throw redirect({
      to: "/chat",
      search: { set: set.id, assistant: assistant?.id },
      replace: true,
    });
  },
  component: ChatPage,
});
