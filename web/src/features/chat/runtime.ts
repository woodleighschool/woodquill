import {
  MessageNotSentError,
  useExternalStoreRuntime,
  type AppendMessage,
  type ThreadMessageLike,
} from "@assistant-ui/react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useMemo, useRef } from "react";

import { chatAttachments, documents } from "@components/assistant-ui/elements/attachment.aui";
import { toast } from "@components/ui/toast";
import type { createDrafts } from "@features/chat/drafts";
import { chatQuery, chatsQuery } from "@features/chat/queries";
import { followTurn, useTurn } from "@features/chat/use-turn";
import {
  createChat,
  getChat,
  stopTurn,
  submitTurn,
  unwrap,
  type Conversation,
  type Start,
  type Submission,
  type Turn,
} from "@lib/api";
import { chatImage, isChatImage, maxAttachments, messageTooLong, uploadFile } from "@lib/uploads";

// Keep the last attempt in the transcript when retrying the same input.
// The server retains each attempt for usage and administrator review.
function messagesOf(turn: Turn, index: number, turns: Turn[]): ThreadMessageLike[] {
  const next = turns[index + 1];
  if (next?.retry_of === turn.id) return [];

  return [
    { id: turn.id + "-user", role: "user", content: turn.prompt },
    {
      id: turn.id,
      role: "assistant",
      content: turn.reply,
      status:
        turn.status === "running" ? { type: "running" } : { type: "complete", reason: "stop" },
    },
  ];
}

type NewMessage = { message: AppendMessage; prompt: string } | { retry: string };

export async function sendTurn(setId: number, start: Start, body: Submission, chat?: Conversation) {
  const { id } = chat ?? (await unwrap(createChat({ path: { set_id: setId }, body: start })));
  try {
    return await unwrap(submitTurn({ path: { id }, body }));
  } catch (error) {
    // A lost acknowledgement is ambiguous. Check for the original turn
    // before returning the draft. Never replay a chargeable request.
    const saved = await unwrap(getChat({ path: { id } })).catch(() => null);
    if (saved?.turns.some((t) => t.id === body.id)) return saved;
    throw error;
  }
}

interface Options {
  setId: number;
  start: Start;
  chat?: Conversation;
  vision: boolean;
  drafts?: ReturnType<typeof createDrafts>;
  onOpen: (id: string) => void | Promise<void>;
}

export function useChatRuntime({ setId, chat, start, vision, onOpen, drafts }: Options) {
  const qc = useQueryClient();
  const last = chat?.turns.at(-1);
  const running = last?.status === "running" ? last.id : undefined;
  const progress = useTurn(chat?.id ?? "", running ?? (chat?.title_pending ? last?.id : undefined));
  const accepting = useRef(false);
  const send = useMutation({
    meta: { inlineError: true },
    onMutate: () => qc.getQueryCache().find(chatsQuery),
    mutationFn: async (input: NewMessage) => {
      const body: Submission = { id: crypto.randomUUID() };
      if ("retry" in input) {
        body.retry_of = input.retry;
      } else {
        const attachments = input.message.attachments ?? [];
        body.prompt = input.prompt;
        if (messageTooLong(body.prompt))
          throw new Error("Shorten the message to 8,000 characters or fewer.");
        body.images = [];
        body.files = [];
        for (const { file } of attachments) {
          if (!file) throw new Error("Reattach the file and try again.");
          if (isChatImage(file)) {
            if (!vision) throw new Error("This model cannot read images.");
            body.images.push(await uploadFile(setId, await chatImage(file)));
          } else {
            body.files.push(await uploadFile(setId, file));
          }
        }
      }
      return sendTurn(setId, start, body, chat);
    },
    onSuccess: async (result, _input, owner) => {
      const query = chatQuery(result.id);
      await qc.cancelQueries(query);
      // Logging out clears the original account's query cache.
      if (!owner || qc.getQueryCache().find(chatsQuery) !== owner) return;
      qc.setQueryData(query.queryKey, result);
      if (!result.preview) void qc.invalidateQueries(chatsQuery);
    },
  });
  const stop = useMutation({
    mutationFn: (id: string) => unwrap(stopTurn({ path: { id } })),
    onSuccess: () => qc.invalidateQueries(chatQuery(chat?.id ?? "")),
  });
  const saved = useMemo(() => chat?.turns.flatMap(messagesOf) ?? [], [chat?.turns]);
  const messages = useMemo(() => {
    const lastMessage = saved.at(-1);
    if (!progress.text || !lastMessage || lastMessage.id !== running) return saved;
    return saved.with(saved.length - 1, { ...lastMessage, content: progress.text });
  }, [saved, running, progress.text]);
  // The first turn can be accepted before the router finishes opening its chat.
  const pending = send.isPending || (!chat && send.isSuccess);
  const runtime = useExternalStoreRuntime<ThreadMessageLike>({
    messages,
    convertMessage: (m) => m,
    isRunning: !!running,
    isSendDisabled: !!running || pending,
    adapters: { attachments: vision ? chatAttachments : documents },
    onNew: async (message) => {
      if (
        accepting.current ||
        running ||
        pending ||
        (message.attachments?.length ?? 0) > maxAttachments
      )
        throw new MessageNotSentError();
      accepting.current = true;
      const submission = drafts?.submitting();
      try {
        const prompt = message.content
          .map((part) => (part.type === "text" ? part.text : ""))
          .join("")
          .trim();
        let mounted = false;
        const result = await send.mutateAsync(
          { message, prompt },
          {
            // Per-call callbacks only run while this composer is still mounted.
            onSuccess: (savedChat) => {
              mounted = true;
              if (!chat) void onOpen(savedChat.id);
            },
          },
        );
        submission?.accepted(result.id);
        // Navigating away during an upload can leave the first turn without a subscriber.
        if (
          !mounted &&
          !chat &&
          !result.preview &&
          result.turns[0]?.status === "running" &&
          qc.getQueryData(chatQuery(result.id).queryKey) === result
        ) {
          followTurn(qc, result.id, result.turns[0].id);
        }
      } catch {
        if (submission?.failed()) toast.add({ title: "Message could not be sent.", type: "error" });
        throw new MessageNotSentError();
      } finally {
        accepting.current = false;
      }
    },
    onCancel: async () => {
      if (running) stop.mutate(running);
    },
  });
  return {
    runtime,
    progress,
    running,
    error: send.error,
    pending,
    sending: pending && !running && "message" in send.variables ? send.variables : undefined,
    retry: () => {
      if (last) send.mutate({ retry: last.id });
    },
  };
}
