import {
  keepPreviousData,
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";

import { messageFilters, reviewMessage, searchMessages, unwrap, type Search } from "@lib/api";

const messagesKey = ["admin", "messages"] as const;

export function useMessageFilters() {
  return useQuery({
    queryKey: [...messagesKey, "filters"],
    queryFn: ({ signal }) => unwrap(messageFilters({ signal })),
    staleTime: 0,
    gcTime: 0,
  });
}

export function useMessages(body: Search) {
  return useQuery({
    queryKey: [...messagesKey, "list", body],
    queryFn: ({ signal }) => unwrap(searchMessages({ body, signal })),
    placeholderData: keepPreviousData,
    staleTime: 0,
    gcTime: 0,
  });
}

export function useConversation(chatId: string) {
  const results = useInfiniteQuery({
    queryKey: [...messagesKey, "conversation", chatId],
    initialPageParam: 1,
    queryFn: ({ pageParam, signal }) =>
      unwrap(searchMessages({ body: { chat_id: chatId, page: pageParam }, signal })),
    getNextPageParam: (last, pages, page) =>
      pages.reduce((n, p) => n + p.items.length, 0) < last.count ? page + 1 : undefined,
    staleTime: 0,
    gcTime: 0,
  });
  const messages = results.data?.pages.flatMap((page) => page.items) ?? [];
  return { messages, results };
}

export function useReview() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ seq, reviewed }: { seq: number; reviewed: boolean }) =>
      unwrap(reviewMessage({ path: { seq }, body: { reviewed } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: messagesKey }),
  });
}
