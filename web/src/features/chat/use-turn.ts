import { useQueryClient, type QueryClient } from "@tanstack/react-query";
import { useEffect, useState, type Dispatch, type SetStateAction } from "react";

import { chatQuery, chatsQuery } from "@features/chat/queries";
import { streamTurn, type Progress } from "@lib/api";

type Phase = Progress["phase"] | "interrupted";

type Display = { id: string; phase: Phase; text: string };

// Each connection begins with the prefix generated so far. Keep it out of
// the query cache and use the saved turn once the stream ends.
export function useTurn(chatId: string, turnId?: string) {
  const qc = useQueryClient();
  const [attempt, setAttempt] = useState(0);
  const [progress, setProgress] = useState<Display>();
  useEffect(() => {
    if (!turnId) return undefined;
    return followTurn(qc, chatId, turnId, setProgress, attempt);
  }, [attempt, chatId, qc, turnId]);
  return {
    phase: progress && progress.id === turnId ? progress.phase : "preparing",
    text: progress && progress.id === turnId ? progress.text : "",
    reconnect: () => setAttempt((n) => n + 1),
  };
}

export function followTurn(
  qc: QueryClient,
  chatId: string,
  turnId: string,
  setProgress?: Dispatch<SetStateAction<Display | undefined>>,
  attempt = 0,
) {
  const controller = new AbortController();
  const { signal } = controller;
  const query = chatQuery(chatId);
  let visible = !!setProgress;
  async function listen(id: string) {
    let text = "";
    setProgress?.((current) => ({
      id,
      phase: "preparing",
      text: current?.id === id ? current.text : "",
    }));
    const { stream } = await streamTurn({
      path: { id },
      headers: { Accept: "text/event-stream" },
      signal,
      sseMaxRetryAttempts: attempt === 0 ? 3 : 1,
      sseDefaultRetryDelay: 750,
    });
    for await (const event of stream) {
      if (signal.aborted) return;
      if (event.phase === "done") break;
      if (!visible) continue;
      text = (event.reset ? "" : text) + (event.delta ?? "");
      setProgress?.({ id, phase: event.phase, text });
      if (event.phase === "answered") {
        // The reply is durable and the composer can be used while the title finishes.
        const chat = await qc.fetchQuery({ ...query, staleTime: 0 });
        if (!chat.title_pending) {
          if (!chat.preview) void qc.invalidateQueries(chatsQuery);
          return;
        }
      }
    }
    if (signal.aborted) return;
    if (!visible) {
      void qc.invalidateQueries(query);
      void qc.invalidateQueries(chatsQuery);
      return;
    }
    const chat = await qc.fetchQuery({ ...query, staleTime: 0 });
    if (chat.turns.some((t) => t.id === id && t.status === "running")) {
      if (!signal.aborted) setProgress?.({ id, phase: "interrupted", text });
    } else {
      if (!chat.preview) void qc.invalidateQueries(chatsQuery);
    }
  }
  const listening = listen(turnId).catch(() => {
    if (visible && !signal.aborted)
      setProgress?.((current) => ({
        id: turnId,
        phase: "interrupted",
        text: current?.id === turnId ? current.text : "",
      }));
  });
  function detach() {
    visible = false;
    const cache = qc.getQueryCache();
    const entry = cache.find(query);
    const chat = qc.getQueryData(query.queryKey);
    // Keep the first reply's existing stream until the sidebar title settles.
    // Reopening the chat takes over the subscription. Logout clears the cache.
    if (!entry || !chat || chat.preview || chat.turns[0]?.id !== turnId) {
      controller.abort();
      return;
    }
    const unsubscribe = cache.subscribe((event) => {
      if (event.query === entry && (event.type === "removed" || event.type === "observerAdded"))
        controller.abort();
    });
    void listening.finally(unsubscribe);
  }
  if (!setProgress) detach();
  return detach;
}
