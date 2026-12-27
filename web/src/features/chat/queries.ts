import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { toast } from "@components/ui/toast";
import type { Summary } from "@lib/api";
import {
  deleteChat,
  getChat,
  listChats,
  pinChat,
  renameChat,
  reportTurn,
  searchChats,
  unwrap,
} from "@lib/api";
import { collectAllPages } from "@lib/pagination";
import { invalidateAfterDelete } from "@lib/query-invalidation";

export const chatKeys = {
  all: ["chats"] as const,
  list: ["chats", "list"] as const,
  details: ["chats", "detail"] as const,
  detail: (id: string) => ["chats", "detail", id] as const,
  search: (query: string) => ["chats", "search", query] as const,
};

// Pins, assistant grouping and search share the same lightweight title index.
export const chatsQuery = queryOptions({
  queryKey: chatKeys.list,
  queryFn: ({ signal }) =>
    collectAllPages<Summary>((page, per_page) =>
      unwrap(listChats({ query: { page, per_page }, signal })),
    ),
});

export function chatQuery(id: string) {
  return queryOptions({
    queryKey: chatKeys.detail(id),
    queryFn: ({ signal }) => unwrap(getChat({ path: { id }, signal })),
    enabled: !!id,
  });
}

export function useChatSearch(query: string, enabled: boolean) {
  return useQuery({
    queryKey: chatKeys.search(query),
    queryFn: ({ signal }) => unwrap(searchChats({ body: { query }, signal })),
    enabled: !!query && enabled,
    gcTime: 0,
    retry: false,
  });
}

export function useRenameChat() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, title }: { id: string; title: string }) =>
      unwrap(renameChat({ path: { id }, body: { title } })),
    meta: { inlineError: true },
    onSuccess: async ({ id }) => {
      await Promise.all([
        queryClient.invalidateQueries(chatsQuery),
        queryClient.invalidateQueries(chatQuery(id)),
      ]);
    },
  });
}

export function usePinChat() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, pinned_at }: Summary) =>
      unwrap(pinChat({ path: { id }, body: { pinned: !pinned_at } })),
    onSuccess: async ({ id }) => {
      await Promise.all([
        queryClient.invalidateQueries(chatsQuery),
        queryClient.invalidateQueries(chatQuery(id)),
      ]);
    },
  });
}

export function useDeleteChat() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => unwrap(deleteChat({ path: { id } })),
    onSuccess: (_, id) => invalidateAfterDelete(queryClient, chatKeys.detail(id), [chatKeys.list]),
  });
}

export function useReportTurn(chatId: string) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => unwrap(reportTurn({ path: { id } })),
    onSuccess: async () => {
      toast.add({ title: "Reply Reported", type: "success" });
      await queryClient.invalidateQueries(chatQuery(chatId));
    },
  });
}
