import { useQuery, useSuspenseQueries } from "@tanstack/react-query";
import { getRouteApi, useMatch, useNavigate } from "@tanstack/react-router";
import { createContext, useContext, useMemo, useState } from "react";

import { createDrafts, type DraftConflict, type DraftTarget } from "@features/chat/drafts";
import { chatsQuery, chatQuery } from "@features/chat/queries";
import { libraryQuery, workspaceQuery } from "@features/sets/queries";
import { createPreferences } from "@features/workspace/preferences";
import type { Summary, Workspace } from "@lib/api";
import { z } from "@lib/zod";

const routeApi = getRouteApi("/_authenticated");

export const chatSearch = z.object({
  set: z.number().int().positive().optional(),
  assistant: z.number().int().positive().optional(),
  reuse: z.number().int().positive().optional(),
  chat: z.string().uuid().optional(),
  turn: z.string().uuid().optional(),
  edit: z.boolean().optional(),
});

export type Destination = z.infer<typeof chatSearch>;

export function initialSet(workspace: Workspace, last?: Summary) {
  const previous = workspace.sets.find((s) => s.id === last?.set_id && s.assistants.length);
  const first = workspace.can_create
    ? workspace.sets[0]
    : workspace.sets.find((s) => s.assistants.length);
  return previous ?? first ?? workspace.sets[0];
}

export type Panel =
  | "discard-draft"
  | "search"
  | "new-set"
  | { action: "new-assistant" | "resources" | "manage"; setId: number }
  | "sources"
  | { action: "rename" | "delete"; chat: Summary };

export function useWorkspaceState() {
  const { currentUser: user } = routeApi.useRouteContext();
  const preferences = useMemo(() => createPreferences(user.id), [user.id]);
  const match = useMatch({ from: "/_authenticated/chat", shouldThrow: false });
  const location: Destination = match?.search ?? {};
  const navigate = useNavigate();
  const [panel, setPanel] = useState<Panel>();
  const [revision, setRevision] = useState(0);
  const [{ data: workspace }, { data: recent }] = useSuspenseQueries({
    queries: [workspaceQuery, chatsQuery],
  });
  const assistantSets = workspace.sets.filter((s) => s.assistants.length > 0);
  const set = location.set
    ? workspace.sets.find((s) => s.id === location.set)
    : initialSet(workspace, recent[0]);
  const setId = set?.id ?? 0;
  const library = useQuery(libraryQuery(setId));
  const selected = useQuery(chatQuery(location.chat ?? ""));
  const chat =
    selected.data?.set_id === setId && !selected.data.preview ? selected.data : undefined;
  const assistants = library.data?.assistants ?? [];
  const resources = library.data?.resources ?? [];
  const active = chat ? chat.assistant_id : location.assistant;
  const defaultAssistant = assistants[0];
  const assistant = active
    ? assistants.find((a) => a.id === active)
    : location.edit || location.chat
      ? undefined
      : defaultAssistant;
  const model = workspace.models.find(
    (m) => m.provider === (chat?.provider ?? assistant?.provider),
  );
  const sources = chat?.sources ?? resources.filter((r) => assistant?.resource_ids.includes(r.id));
  const drafts = useMemo(() => createDrafts(user.id), [user.id]);
  const [discard, setDiscard] = useState<DraftConflict>();
  function close() {
    setPanel(undefined);
  }
  function go(place: Destination, replace = false, ignoreBlocker = false) {
    close();
    if (
      !place.edit &&
      !place.chat &&
      place.set === setId &&
      (place.assistant ?? defaultAssistant?.id) === assistant?.id
    ) {
      setRevision((n) => n + 1);
    }
    void navigate({ to: "/chat", search: place, replace, ignoreBlocker });
  }
  function switchAssistant(target: DraftTarget, confirmed = false) {
    const conflict = drafts.move(target, confirmed);
    if (conflict) setDiscard(conflict);
    else go(target);
  }
  function fresh() {
    if (!set?.assistants.length) {
      go({ set: assistantSets[0]?.id });
      return;
    }
    if (!location.chat && drafts.hasDraft()) {
      setPanel("discard-draft");
      return;
    }
    go({ set: setId, assistant: assistant?.id });
  }

  return {
    user,
    preferences,
    workspace,
    location,
    isChat: !!match,
    set,
    setId,
    assistant,
    assistants,
    assistantSets,
    resources,
    recent,
    chat,
    model,
    sources,
    panel,
    setPanel,
    revision,
    drafts,
    switchAssistant,
    discard,
    setDiscard,
    close,
    go,
    fresh,
    library,
    selected,
  };
}

export const WorkspaceContext = createContext<ReturnType<typeof useWorkspaceState> | null>(null);

export function useWorkspace() {
  const state = useContext(WorkspaceContext);
  if (!state) throw new Error("useWorkspace must be used within a WorkspaceProvider.");
  return state;
}
