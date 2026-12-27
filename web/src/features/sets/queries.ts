import {
  keepPreviousData,
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";

import { toast } from "@components/ui/toast";
import { chatKeys, chatsQuery } from "@features/chat/queries";
import type { Brief, Draft, ListPeopleData, Membership, SetDetails } from "@lib/api";
import {
  createAssistant,
  createSet,
  draftAssistant,
  getSet,
  getSource,
  listPeople,
  listReusableAssistants,
  listSets,
  removeAssistant,
  removeMember,
  reuseAssistant,
  setMembership,
  unwrap,
  updateAssistant,
  updateSet,
} from "@lib/api";
import { baseListParams } from "@lib/pagination";

export const setKeys = {
  all: ["sets"] as const,
  list: ["sets", "list"] as const,
  library: (id: number) => ["sets", "library", id] as const,
  people: (id: number) => ["sets", "people", id] as const,
  reusable: (id: number) => ["sets", "reusable", id] as const,
  source: (id: number) => ["sets", "source", id] as const,
};

export const workspaceQuery = queryOptions({
  queryKey: setKeys.list,
  queryFn: ({ signal }) => unwrap(listSets({ signal })),
});

export function libraryQuery(setId: number) {
  return queryOptions({
    queryKey: setKeys.library(setId),
    queryFn: ({ signal }) => unwrap(getSet({ path: { set_id: setId }, signal })),
    enabled: !!setId,
  });
}

export function sourceQuery(id: number) {
  return queryOptions({
    queryKey: setKeys.source(id),
    queryFn: ({ signal }) => unwrap(getSource({ path: { id }, signal })),
    enabled: !!id,
    staleTime: 0,
    gcTime: 0,
  });
}

export function reusableQuery(setId: number) {
  return queryOptions({
    queryKey: setKeys.reusable(setId),
    queryFn: ({ signal }) => unwrap(listReusableAssistants({ path: { set_id: setId }, signal })),
    staleTime: 0,
  });
}

export function useSaveSet(id?: number) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: SetDetails) =>
      id ? unwrap(updateSet({ path: { set_id: id }, body })) : unwrap(createSet({ body })),
    meta: { inlineError: true },
    onSuccess: () => queryClient.invalidateQueries(workspaceQuery),
  });
}

export function usePeople(setId: number, params: NonNullable<ListPeopleData["query"]>) {
  const query = { ...baseListParams(params), available: params.available };
  return useQuery({
    queryKey: [...setKeys.people(setId), query],
    queryFn: ({ signal }) => unwrap(listPeople({ path: { set_id: setId }, query, signal })),
    placeholderData: keepPreviousData,
    gcTime: 0,
    staleTime: 0,
  });
}

export function useChangeMembership(
  setId: number,
  userId: number,
  leave: (removed: boolean) => void,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ id, role }: { id: number; role: Membership | null }) => {
      const path = { set_id: setId, id };
      if (role) await unwrap(setMembership({ path, body: role }));
      else await unwrap(removeMember({ path }));
    },
    meta: { inlineError: true },
    onSuccess: async (_, { id, role }) => {
      if (id === userId && !role?.manager) {
        // Refresh navigation before resolving a new chat. The last chat
        // may belong to a set we can no longer open.
        await Promise.all([
          queryClient.invalidateQueries(workspaceQuery),
          queryClient.invalidateQueries(chatsQuery),
        ]);
        queryClient.removeQueries({ queryKey: setKeys.people(setId) });
        queryClient.removeQueries({ queryKey: setKeys.reusable(setId) });
        queryClient.removeQueries({ queryKey: setKeys.library(setId) });
        leave(!role);
        await queryClient.invalidateQueries({ queryKey: chatKeys.details });
      } else {
        await queryClient.invalidateQueries({ queryKey: setKeys.people(setId) });
      }
    },
  });
}

export function useDraftAssistant(setId: number, signal: AbortSignal) {
  return useMutation({
    mutationFn: (body: Brief) => unwrap(draftAssistant({ path: { set_id: setId }, body, signal })),
    meta: { inlineError: true },
    retry: false,
  });
}

type AssistantSave =
  | { action: "create"; body: Draft }
  | { action: "update"; id: number; body: Draft; copy: boolean }
  | { action: "reuse"; id: number; body: Draft };

function useRefreshAssistants() {
  const queryClient = useQueryClient();
  const router = useRouter();
  const onMutate = () => router.state.location;
  async function refresh(from: ReturnType<typeof onMutate>) {
    // The same assistant may be assigned to several sets.
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: setKeys.all }),
      queryClient.invalidateQueries({ queryKey: chatKeys.details }),
    ]);
    // A completed write must not redirect someone who has left the editor.
    return router.state.location === from;
  }
  return { onMutate, refresh };
}

export function useSaveAssistant(setId: number, onSaved: (id: number) => void) {
  const { onMutate, refresh } = useRefreshAssistants();
  return useMutation({
    onMutate,
    mutationFn: (change: AssistantSave) => {
      const { body } = change;
      if (change.action === "create") {
        return unwrap(createAssistant({ path: { set_id: setId }, body }));
      }
      const path = { set_id: setId, id: change.id };
      if (change.action === "reuse") {
        const { provider, resource_ids, show_sources } = body;
        return unwrap(reuseAssistant({ path, body: { provider, resource_ids, show_sources } }));
      }
      return unwrap(updateAssistant({ path, query: { copy: change.copy }, body }));
    },
    onSuccess: async (saved, _, from) => {
      toast.add({ title: "Assistant Saved", type: "success" });
      if (await refresh(from)) onSaved(saved.id);
    },
  });
}

export function useRemoveAssistant(setId: number, onRemoved: () => void) {
  const { onMutate, refresh } = useRefreshAssistants();
  return useMutation({
    onMutate,
    mutationFn: (id: number) => unwrap(removeAssistant({ path: { set_id: setId, id } })),
    onSuccess: async (_, _id, from) => {
      if (await refresh(from)) onRemoved();
    },
  });
}
