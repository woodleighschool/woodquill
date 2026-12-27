import type { QueryClient } from "@tanstack/react-query";
import { redirect } from "@tanstack/react-router";

import { sessionQueryOptions } from "@features/authn/queries";
import type { SessionBody } from "@lib/api";

export type SessionUser = NonNullable<SessionBody["user"]>;

async function loadSession(queryClient: QueryClient): Promise<SessionBody> {
  return queryClient.query(sessionQueryOptions);
}

/** Authenticated route guard. Redirects to login if no user is signed in. */
export async function requireUser(queryClient: QueryClient): Promise<SessionUser> {
  const session = await loadSession(queryClient);
  if (!session.user) throw redirect({ to: "/login" });
  return session.user;
}

/** Root entry point: route to login or the app shell. */
export async function redirectForEntry(queryClient: QueryClient): Promise<void> {
  const session = await loadSession(queryClient);
  if (!session.user) throw redirect({ to: "/login" });
  throw redirect({ to: "/chat" });
}

/** Login page guard: send an already-signed-in user to the app. */
export async function redirectAuthenticatedFromLogin(queryClient: QueryClient): Promise<void> {
  const session = await loadSession(queryClient);
  if (!session.user) return;
  throw redirect({ to: "/chat" });
}
