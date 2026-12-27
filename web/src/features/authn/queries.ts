import { queryOptions, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";

import { clearDrafts } from "@features/chat/drafts";
import type { Account, ApiError, SessionBody, SessionCreateInputBody } from "@lib/api";
import { createSession, deleteSession, getSession, unwrap } from "@lib/api";

export const sessionQueryOptions = queryOptions<SessionBody, ApiError>({
  queryKey: ["auth", "session"],
  queryFn: async ({ signal }) => unwrap(getSession({ signal })),
});

export function useSession(): { session: SessionBody | null; isLoading: boolean } {
  const { data, isLoading } = useQuery(sessionQueryOptions);

  return { session: data ?? null, isLoading };
}

export function useLogout() {
  const queryClient = useQueryClient();
  const router = useRouter();
  return useMutation({
    mutationFn: () => unwrap(deleteSession()),
    onSuccess: async () => {
      clearDrafts();
      queryClient.clear();
      await router.navigate({ to: "/login", replace: true, ignoreBlocker: true });
    },
  });
}

export function useLogin() {
  const queryClient = useQueryClient();
  const router = useRouter();
  return useMutation<Account, ApiError, SessionCreateInputBody>({
    mutationFn: (body) => unwrap(createSession({ body })),
    meta: { inlineError: true },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: sessionQueryOptions.queryKey });
      await router.navigate({ to: "/chat" });
    },
  });
}
